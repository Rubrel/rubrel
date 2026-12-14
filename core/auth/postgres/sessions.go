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
				(hash, user_id, token_id, user_agent, address, created_at, last_seen_at, expires_at, reauthenticated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $6, $7, $6)`,
			n.Hash, n.UserID, n.TokenID, n.UserAgent, address(n.Address), n.CreatedAt, n.ExpiresAt); err != nil {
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

const selectSession = `SELECT s.id::text, s.reauthenticated_at, s.last_seen_at, s.expires_at, u.email, u.name,
	t.id::text, t.kind, t.owner_id::text, t.restrictions, t.expires_at, t.revoked_at, u.disabled_at IS NOT NULL
	FROM sessions s JOIN api_tokens t ON t.id = s.token_id JOIN users u ON u.id = t.owner_id
	WHERE s.hash = $1`

// Session implements auth.SessionStore.
func (s *Store) Session(ctx context.Context, hash []byte) (auth.SessionRecord, error) {
	var r auth.SessionRecord
	var expires, revoked *time.Time
	c := &r.Credential
	err := s.db.QueryRow(ctx, selectSession, hash).Scan(&r.ID, &r.ReauthenticatedAt, &r.LastSeenAt, &r.ExpiresAt, &r.Email, &r.Name,
		&c.ID, &c.Kind, &c.OwnerID, &c.Restrictions, &expires, &revoked, &c.OwnerDisabled)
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
