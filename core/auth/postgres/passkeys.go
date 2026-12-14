package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/passkeys"
	"github.com/rubrel/rubrel/core/permission"
)

var _ passkeys.Store = (*Store)(nil)

// PasskeyUser implements passkeys.Store.
func (s *Store) PasskeyUser(ctx context.Context, id string) (passkeys.User, error) {
	u := passkeys.User{ID: id}
	err := s.db.QueryRow(ctx, `SELECT email, name, disabled_at IS NOT NULL, agent FROM users WHERE id = $1`, id).
		Scan(&u.Email, &u.Name, &u.Disabled, &u.Agent)
	if err != nil {
		return u, translate(err, permission.ErrNotFound, permission.ErrConflict)
	}
	rows, _ := s.db.Query(ctx, `SELECT id::text, user_id::text, name, credential_id, credential FROM passkeys
		WHERE user_id = $1 ORDER BY created_at, id`, id)
	u.Passkeys, err = pgx.CollectRows(rows, pgx.RowToStructByPos[passkeys.Passkey])
	return u, err
}

// SaveCeremony implements passkeys.Store.
func (s *Store) SaveCeremony(ctx context.Context, c passkeys.Ceremony, now time.Time) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM webauthn_ceremonies WHERE expires_at <= $1`, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO webauthn_ceremonies (hash, user_id, purpose, data, expires_at)
			VALUES ($1, nullif($2, '')::uuid, $3, $4, $5)`, c.Hash, c.UserID, c.Purpose, c.Data, c.ExpiresAt)
		return err
	})
}

// TakeCeremony implements passkeys.Store.
func (s *Store) TakeCeremony(ctx context.Context, hash []byte, purpose string, now time.Time) (passkeys.Ceremony, error) {
	c := passkeys.Ceremony{Hash: hash, Purpose: purpose}
	err := s.db.QueryRow(ctx, `DELETE FROM webauthn_ceremonies WHERE hash = $1 AND purpose = $2 AND expires_at > $3
		RETURNING coalesce(user_id::text, ''), data, expires_at`, hash, purpose, now).Scan(&c.UserID, &c.Data, &c.ExpiresAt)
	return c, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// AddPasskey implements passkeys.Store.
func (s *Store) AddPasskey(ctx context.Context, p passkeys.Passkey, codes [][]byte, e audit.Event) (first bool, err error) {
	err = s.change(ctx, e, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO passkeys (user_id, credential_id, name, credential) VALUES ($1, $2, $3, $4)`,
			p.UserID, p.CredentialID, p.Name, p.Credential); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM recovery_codes WHERE user_id = $1)`, p.UserID).Scan(&first); err != nil || !first {
			return err
		}
		return keepCodes(ctx, tx, p.UserID, codes)
	})
	return first, err
}

func keepCodes(ctx context.Context, tx pgx.Tx, userID string, codes [][]byte) error {
	_, err := tx.Exec(ctx, `INSERT INTO recovery_codes (user_id, hash) SELECT $1, unnest($2::bytea[])`, userID, codes)
	return err
}

// UsePasskey implements passkeys.Store.
func (s *Store) UsePasskey(ctx context.Context, id string, credential []byte, at time.Time) error {
	_, err := s.db.Exec(ctx, `UPDATE passkeys SET credential = $2, last_used_at = $3 WHERE id = $1`, id, credential, at)
	return err
}

// RenewRecoveryCodes implements passkeys.Store.
func (s *Store) RenewRecoveryCodes(ctx context.Context, userID string, codes [][]byte, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, userID); err != nil {
			return err
		}
		return keepCodes(ctx, tx, userID, codes)
	})
}

// Passkeys implements accounts.Store.
func (s *Store) Passkeys(ctx context.Context, userID string) ([]accounts.Passkey, error) {
	rows, _ := s.db.Query(ctx, `SELECT id::text, name, created_at, last_used_at FROM passkeys
		WHERE user_id = $1 ORDER BY created_at, id`, userID)
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (accounts.Passkey, error) {
		var p accounts.Passkey
		var used *time.Time
		err := row.Scan(&p.ID, &p.Name, &p.CreatedAt, &used)
		p.LastUsedAt = orZero(used)
		return p, err
	})
	return all, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// RemovePasskey implements accounts.Store. The sessions it opened end with it, and with the last one of
// an account its recovery codes go too.
func (s *Store) RemovePasskey(ctx context.Context, userID, passkeyID string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		return keepingAnAdministrator(ctx, tx, func() error {
			if err := one(ctx, tx, `DELETE FROM passkeys WHERE user_id = $1 AND id = $2`, userID, passkeyID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1
				AND NOT EXISTS (SELECT 1 FROM passkeys WHERE user_id = $1)`, userID)
			return err
		})
	})
}
