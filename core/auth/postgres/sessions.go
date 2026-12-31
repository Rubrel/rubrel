package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
)

var _ auth.SessionStore = (*Store)(nil)

// CreateSession implements auth.SessionStore. Expired sessions are forgotten on the way.
func (s *Store) CreateSession(ctx context.Context, n auth.NewSession, e audit.Event) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, n.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sessions
				(hash, user_id, token_id, passkey_id, password_id, identity_id, user_agent, address, created_at, last_seen_at, expires_at, reauthenticated_at, second_factor_at)
			VALUES ($1, $2, nullif($3, '')::uuid, nullif($4, '')::uuid, nullif($5, '')::uuid, nullif($6, '')::uuid,
				$7, $8, $9, $9, $10, coalesce($11::timestamptz, $9), $12)`,
			n.Hash, n.UserID, n.TokenID, n.PasskeyID, n.PasswordID, n.IdentityID, n.UserAgent, address(n.Address), n.CreatedAt, n.ExpiresAt,
			nullTime(n.ProvenAt), nullTime(n.SecondFactorAt)); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
	return translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// Reauthenticated implements auth.SessionStore.
func (s *Store) Reauthenticated(ctx context.Context, sessionID string, at time.Time, e audit.Event) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE sessions SET reauthenticated_at = $2 WHERE id = $1`, sessionID, at); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
}

// A session opened without a token has its owner alone for credential.
const selectSession = `SELECT s.id::text, s.reauthenticated_at, s.last_seen_at, s.expires_at, u.email, u.name,
	u.id::text, u.disabled_at IS NOT NULL, coalesce(t.id::text, ''), coalesce(t.kind, ''),
	coalesce(t.restrictions, '{}'::jsonb), t.expires_at, t.revoked_at,
	num_nonnulls(s.password_id, s.identity_id) > 0, s.second_factor_at IS NOT NULL, ` + selectFactors + `
	FROM sessions s JOIN users u ON u.id = s.user_id LEFT JOIN api_tokens t ON t.id = s.token_id
	WHERE s.hash = $1 AND (s.password_id IS NULL OR ` + signInOn + `)`

// Session implements auth.SessionStore.
func (s *Store) Session(ctx context.Context, hash []byte) (auth.SessionRecord, error) {
	var r auth.SessionRecord
	var expires, revoked *time.Time
	c := &r.Credential
	err := s.db.QueryRow(ctx, selectSession, hash).Scan(&r.ID, &r.ReauthenticatedAt, &r.LastSeenAt, &r.ExpiresAt, &r.Email, &r.Name,
		&c.OwnerID, &c.OwnerDisabled, &c.ID, &c.Kind, &c.Restrictions, &expires, &revoked,
		&r.OneFactor, &r.Proven, &r.Factors.TOTP, &r.Factors.Passkey, &r.Factors.Required)
	c.ExpiresAt, c.RevokedAt = orZero(expires), orZero(revoked)
	return r, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// TouchSession implements auth.SessionStore.
func (s *Store) TouchSession(ctx context.Context, hash []byte, at time.Time) error {
	_, err := s.db.Exec(ctx, `UPDATE sessions SET last_seen_at = $2 WHERE hash = $1`, hash, at)
	return err
}

// DeleteSession implements auth.SessionStore.
func (s *Store) DeleteSession(ctx context.Context, hash []byte, e audit.Event) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE hash = $1`, hash); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
}

// Append implements auth.SessionStore.
func (s *Store) Append(ctx context.Context, e audit.Event) error { return record(ctx, s.db, e) }
