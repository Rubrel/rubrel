package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/passwords"
	"github.com/rubrel/rubrel/core/permission"
)

var _ passwords.Store = (*Store)(nil)

const (
	// passwordsOn is the setting of the site (ADR 0097): no row is off.
	passwordsOn    = `EXISTS (SELECT 1 FROM site_settings WHERE key = 'sign_in' AND value @> '{"passwords": true}')`
	arePasswordsOn = `SELECT ` + passwordsOn
)

// PasswordsOn implements passwords.Store.
func (s *Store) PasswordsOn(ctx context.Context) (on bool, err error) {
	err = s.db.QueryRow(ctx, arePasswordsOn).Scan(&on)
	return on, err
}

// TurnPasswords implements accounts.Store.
func (s *Store) TurnPasswords(ctx context.Context, on bool, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		return keepingAnAdministrator(ctx, tx, func() error {
			if _, err := tx.Exec(ctx, `INSERT INTO site_settings (key, value) VALUES ('sign_in', jsonb_build_object('passwords', $1::boolean))
				ON CONFLICT (key) DO UPDATE SET value = site_settings.value || excluded.value, updated_at = now()`, on); err != nil || on {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM sessions WHERE password_id IS NOT NULL`)
			return err
		})
	})
}

// PasswordOf implements passwords.Store.
func (s *Store) PasswordOf(ctx context.Context, email string) (passwords.Password, error) {
	return s.password(ctx, `SELECT p.id::text, p.user_id::text, p.hash FROM passwords p JOIN users u ON u.id = p.user_id
		WHERE lower(u.email) = lower(btrim($1)) AND u.disabled_at IS NULL AND NOT u.agent`, email)
}

// PasswordOfUser implements passwords.Store.
func (s *Store) PasswordOfUser(ctx context.Context, userID string) (passwords.Password, error) {
	return s.password(ctx, `SELECT id::text, user_id::text, hash FROM passwords WHERE user_id = $1`, userID)
}

func (s *Store) password(ctx context.Context, query, of string) (p passwords.Password, err error) {
	err = s.db.QueryRow(ctx, query, of).Scan(&p.ID, &p.UserID, &p.Hash)
	return p, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// SetPassword implements passwords.Store.
func (s *Store) SetPassword(ctx context.Context, userID, hash, keep string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		_, err := replacePassword(ctx, tx, userID, hash, keep)
		return err
	})
}

// replacePassword stores a password in place of the one an account has, and ends its sessions but keep.
func replacePassword(ctx context.Context, tx pgx.Tx, userID, hash, keep string) (id string, err error) {
	if err := tx.QueryRow(ctx, `INSERT INTO passwords (user_id, hash) VALUES ($1, $2) RETURNING id::text`, userID, hash).Scan(&id); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE sessions SET password_id = $1 WHERE id::text = $2 AND password_id IS NOT NULL`, id, keep); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND id::text <> $2`, userID, keep); err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `DELETE FROM passwords WHERE user_id = $1 AND id <> $2`, userID, id)
	return id, err
}

// Rehash implements passwords.Store.
func (s *Store) Rehash(ctx context.Context, id, hash string) error {
	_, err := s.db.Exec(ctx, `UPDATE passwords SET hash = $2 WHERE id = $1`, id, hash)
	return err
}

// ResetPassword implements passwords.Store.
func (s *Store) ResetPassword(ctx context.Context, codeHash []byte, now time.Time, hash string, e audit.Event) (passwords.Password, error) {
	p := passwords.Password{Hash: hash}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var recovery bool
		err := tx.QueryRow(ctx, redeemCode, codeHash, now).Scan(&p.UserID, &recovery)
		if err != nil {
			return err
		}
		if p.ID, err = replacePassword(ctx, tx, p.UserID, hash, ""); err != nil {
			return err
		}
		e.Actor.ID, e.Target = p.UserID, p.UserID
		return record(ctx, tx, e)
	})
	return p, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// Password implements accounts.Store.
func (s *Store) Password(ctx context.Context, userID string) (since time.Time, err error) {
	err = s.db.QueryRow(ctx, `SELECT created_at FROM passwords WHERE user_id = $1`, userID).Scan(&since)
	if errors.Is(err, pgx.ErrNoRows) {
		return since, nil
	}
	return since, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// RemovePassword implements accounts.Store. The sessions it opened end with it.
func (s *Store) RemovePassword(ctx context.Context, userID string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		return keepingAnAdministrator(ctx, tx, func() error {
			return one(ctx, tx, `DELETE FROM passwords WHERE user_id = $1`, userID)
		})
	})
}
