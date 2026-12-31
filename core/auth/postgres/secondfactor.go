package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/totp"
	"github.com/rubrel/rubrel/core/permission"
)

var _ totp.Store = (*Store)(nil)

const (
	// roleAsks is the one place that says which roles r need a second factor (ADR 0096): the choice made for
	// the role or, without one, whether it manages the schema, the users, the settings or personal
	// data (ADR 0101).
	roleAsks = `coalesce(r.second_factor, r.unrestricted OR EXISTS (SELECT 1 FROM permissions g WHERE g.role_id = r.id
		AND g.permission IN ('schema.manage', 'users.manage', 'settings.manage', 'privacy.manage')))`
	summarizeRoles = `SELECT r.id, count(ur.user_id), r.second_factor, ` + roleAsks + `
		FROM roles r LEFT JOIN user_roles ur ON ur.role_id = r.id GROUP BY r.id ORDER BY r.id`
	// selectFactors are the columns of auth.Factors for the user u.
	selectFactors = `EXISTS (SELECT 1 FROM totp_factors f WHERE f.user_id = u.id AND f.secret IS NOT NULL),
		EXISTS (SELECT 1 FROM passkeys p WHERE p.user_id = u.id),
		EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id AND ` + roleAsks + `)`
	factorsOfUser = `SELECT ` + selectFactors + ` FROM users u WHERE u.id = $1`
	// dropCodes removes the recovery codes of an account that has nothing left they could stand in for.
	dropCodes = `DELETE FROM recovery_codes WHERE user_id = $1
		AND NOT EXISTS (SELECT 1 FROM passkeys WHERE user_id = $1)
		AND NOT EXISTS (SELECT 1 FROM totp_factors WHERE user_id = $1 AND secret IS NOT NULL)`
)

// Factors implements auth.FactorStore and totp.Store.
func (s *Store) Factors(ctx context.Context, userID string) (auth.Factors, error) {
	var f auth.Factors
	err := s.db.QueryRow(ctx, factorsOfUser, userID).
		Scan(&f.TOTP, &f.Passkey, &f.Required)
	return f, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// SaveChallenge implements auth.FactorStore.
func (s *Store) SaveChallenge(ctx context.Context, c auth.Challenge, now time.Time) error {
	_, err := s.db.Exec(ctx, `WITH forgotten AS (DELETE FROM sign_in_challenges WHERE expires_at <= $6)
		INSERT INTO sign_in_challenges (hash, user_id, token_id, password_id, identity_id, expires_at)
		VALUES ($1, $2, nullif($3, '')::uuid, nullif($4, '')::uuid, nullif($5, '')::uuid, $7)`,
		c.Hash, c.UserID, c.TokenID, c.PasswordID, c.IdentityID, now, c.ExpiresAt)
	return err
}

// TryChallenge implements auth.FactorStore: the attempt is counted by the statement that reads it, so
// concurrent guesses cannot slip past.
func (s *Store) TryChallenge(ctx context.Context, hash []byte, limit int, now time.Time) (auth.Challenge, error) {
	c := auth.Challenge{Hash: hash}
	err := s.db.QueryRow(ctx, `UPDATE sign_in_challenges SET attempts = attempts + 1
		WHERE hash = $1 AND attempts < $2 AND expires_at > $3
		RETURNING user_id::text, coalesce(token_id::text, ''), coalesce(password_id::text, ''), coalesce(identity_id::text, ''), expires_at`, hash, limit, now).
		Scan(&c.UserID, &c.TokenID, &c.PasswordID, &c.IdentityID, &c.ExpiresAt)
	return c, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// changed runs a statement and reports whether it changed a row.
func (s *Store) changed(ctx context.Context, query string, args ...any) (bool, error) {
	tag, err := s.db.Exec(ctx, query, args...)
	return tag.RowsAffected() > 0, err
}

// CloseChallenge implements auth.FactorStore.
func (s *Store) CloseChallenge(ctx context.Context, hash []byte) error {
	closed, err := s.changed(ctx, `DELETE FROM sign_in_challenges WHERE hash = $1`, hash)
	if err == nil && !closed {
		return auth.ErrNotFound
	}
	return err
}

// App implements totp.Store.
func (s *Store) App(ctx context.Context, userID string, now time.Time) (totp.App, error) {
	var a totp.App
	err := s.db.QueryRow(ctx, `SELECT u.email, f.secret, CASE WHEN f.pending_until > $2 THEN f.pending END
		FROM users u LEFT JOIN totp_factors f ON f.user_id = u.id WHERE u.id = $1`, userID, now).
		Scan(&a.Email, &a.Secret, &a.Pending)
	return a, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// SavePending implements totp.Store.
func (s *Store) SavePending(ctx context.Context, userID string, sealed []byte, until time.Time) error {
	_, err := s.db.Exec(ctx, `INSERT INTO totp_factors (user_id, pending, pending_until) VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET pending = excluded.pending, pending_until = excluded.pending_until`,
		userID, sealed, until)
	return translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// Confirm implements totp.Store.
func (s *Store) Confirm(ctx context.Context, userID, sessionID string, sealed []byte, step int64, codes [][]byte, e audit.Event) (first bool, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := one(ctx, tx, `UPDATE totp_factors SET secret = pending, confirmed_at = now(), last_step = $3,
				pending = NULL, pending_until = NULL
			WHERE user_id = $1 AND pending = $2`, userID, sealed, step); err != nil {
			return err
		}
		if err := prove(ctx, tx, sessionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND passkey_id IS NULL AND second_factor_at IS NULL`, userID); err != nil {
			return err
		}
		if first, err = firstCodes(ctx, tx, userID, codes); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
	if err != nil {
		return false, translate(err, auth.ErrNotFound, auth.ErrInvalid)
	}
	return first, nil
}

// prove marks a session as having given a second factor.
func prove(ctx context.Context, tx pgx.Tx, sessionID string) error {
	_, err := tx.Exec(ctx, `UPDATE sessions SET second_factor_at = now() WHERE id::text = $1`, sessionID)
	return err
}

// firstCodes stores the recovery codes of an account that has none, which it reports.
func firstCodes(ctx context.Context, tx pgx.Tx, userID string, codes [][]byte) (first bool, err error) {
	err = tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM recovery_codes WHERE user_id = $1)`, userID).Scan(&first)
	if err != nil || !first {
		return first, err
	}
	return true, keepCodes(ctx, tx, userID, codes)
}

func keepCodes(ctx context.Context, tx pgx.Tx, userID string, codes [][]byte) error {
	_, err := tx.Exec(ctx, `INSERT INTO recovery_codes (user_id, hash) SELECT $1, unnest($2::bytea[])`, userID, codes)
	return err
}

// UseStep implements totp.Store.
func (s *Store) UseStep(ctx context.Context, userID string, step int64) (bool, error) {
	return s.changed(ctx, `UPDATE totp_factors SET last_step = $2 WHERE user_id = $1 AND secret IS NOT NULL AND last_step < $2`,
		userID, step)
}

// UseRecoveryCode implements totp.Store.
func (s *Store) UseRecoveryCode(ctx context.Context, userID string, hash []byte) (bool, error) {
	return s.changed(ctx, `DELETE FROM recovery_codes WHERE user_id = $1 AND hash = $2`, userID, hash)
}

// RenewRecoveryCodes implements totp.Store.
func (s *Store) RenewRecoveryCodes(ctx context.Context, userID string, codes [][]byte, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE user_id = $1`, userID); err != nil {
			return err
		}
		return keepCodes(ctx, tx, userID, codes)
	})
}

// SecondFactor implements accounts.Store.
func (s *Store) SecondFactor(ctx context.Context, userID string) (accounts.SecondFactor, error) {
	var f accounts.SecondFactor
	var since *time.Time
	err := s.db.QueryRow(ctx, `SELECT (SELECT confirmed_at FROM totp_factors WHERE user_id = u.id),
		(SELECT count(*) FROM recovery_codes WHERE user_id = u.id) FROM users u WHERE u.id = $1`, userID).
		Scan(&since, &f.RecoveryCodes)
	f.Since = orZero(since)
	return f, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// RemoveSecondFactor implements accounts.Store.
func (s *Store) RemoveSecondFactor(ctx context.Context, userID, keep string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		if err := one(ctx, tx, `DELETE FROM totp_factors WHERE user_id = $1`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, dropCodes, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id::text <> $2`, userID, keep)
		return err
	})
}

// ClearFactors removes the authenticator app, the passkeys, the password, the link to the single sign-on provider and the recovery codes of an account, and ends its
// sessions: `rubrel recover` gives a way in that none of them bars.
func (s *Store) ClearFactors(ctx context.Context, userID string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		for _, forget := range []string{
			`DELETE FROM sessions WHERE user_id = $1`, `DELETE FROM totp_factors WHERE user_id = $1`,
			`DELETE FROM passkeys WHERE user_id = $1`, `DELETE FROM recovery_codes WHERE user_id = $1`,
			`DELETE FROM passwords WHERE user_id = $1`, `DELETE FROM identities WHERE user_id = $1`,
		} {
			if _, err := tx.Exec(ctx, forget, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

// RequireSecondFactor implements accounts.Store.
func (s *Store) RequireSecondFactor(ctx context.Context, roleID int64, required *bool, e audit.Event) error {
	return s.changeOne(ctx, e, `UPDATE roles SET second_factor = $2 WHERE id = $1`, roleID, required)
}
