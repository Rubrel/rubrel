package postgres

import (
	"cmp"
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/sso"
	"github.com/rubrel/rubrel/core/permission"
)

var _ sso.Store = (*Store)(nil)

// SaveSSORequest implements sso.Store.
func (s *Store) SaveSSORequest(ctx context.Context, r sso.Request, now time.Time) error {
	_, err := s.db.Exec(ctx, `WITH forgotten AS (DELETE FROM sso_requests WHERE expires_at <= $6)
		INSERT INTO sso_requests (hash, user_id, nonce, verifier, expires_at) VALUES ($1, nullif($2, '')::uuid, $3, $4, $5)`,
		r.Hash, r.UserID, r.Nonce, r.Verifier, r.ExpiresAt, now)
	return err
}

// TakeSSORequest implements sso.Store.
func (s *Store) TakeSSORequest(ctx context.Context, hash []byte, now time.Time) (sso.Request, error) {
	r := sso.Request{Hash: hash}
	err := s.db.QueryRow(ctx, `DELETE FROM sso_requests WHERE hash = $1 AND expires_at > $2
		RETURNING coalesce(user_id::text, ''), nonce, verifier, expires_at`, hash, now).Scan(&r.UserID, &r.Nonce, &r.Verifier, &r.ExpiresAt)
	return r, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// UseIdentity implements sso.Store.
func (s *Store) UseIdentity(ctx context.Context, issuer, subject, email string, at time.Time) (i sso.Identity, err error) {
	err = s.db.QueryRow(ctx, `UPDATE identities i SET last_used_at = $4, email = $3 FROM users u
		WHERE i.issuer = $1 AND i.subject = $2 AND u.id = i.user_id
		RETURNING i.id::text, i.user_id::text, u.disabled_at IS NOT NULL OR u.agent`, issuer, subject, email, at).Scan(&i.ID, &i.UserID, &i.Disabled)
	return i, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// link stores an identity and records it with the pair that names it at the provider: once it is removed, only
// the log still says whose account this was. The later lines name it by its id.
func link(ctx context.Context, tx pgx.Tx, n sso.NewIdentity, roles []string, e audit.Event) (id string, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO identities (user_id, issuer, subject, email) VALUES ($1, $2, $3, $4) RETURNING id::text`,
		n.UserID, n.Issuer, n.Subject, n.Email).Scan(&id)
	if err != nil {
		return "", err
	}
	e.Detail, _ = json.Marshal(struct {
		Identity string   `json:"identity"`
		Issuer   string   `json:"issuer"`
		Subject  string   `json:"subject"`
		Roles    []string `json:"roles,omitempty"`
	}{id, n.Issuer, n.Subject, roles}) // strings always encode
	return id, record(ctx, tx, e)
}

// LinkIdentity implements sso.Store.
func (s *Store) LinkIdentity(ctx context.Context, n sso.NewIdentity, e audit.Event) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		_, err := link(ctx, tx, n, nil, e)
		return err
	})
	return translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// CreateLinked implements sso.Store.
func (s *Store) CreateLinked(ctx context.Context, n sso.NewIdentity, name string, roles []string, e audit.Event) (i sso.Identity, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ($1, $2) RETURNING id::text`, n.Email, name).Scan(&i.UserID); err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, `WITH given AS (INSERT INTO user_roles (user_id, role_id)
			SELECT $1, id FROM roles WHERE handle = ANY($2) AND NOT for_agents RETURNING role_id)
			SELECT handle FROM roles JOIN given ON role_id = id ORDER BY handle`, i.UserID, roles)
		given, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(given) == 0 {
			return cmp.Or(err, permission.ErrInvalid)
		}
		n.UserID, e.Actor.ID, e.Target = i.UserID, i.UserID, i.UserID
		i.ID, err = link(ctx, tx, n, given, e)
		return err
	})
	return i, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// SetManagedRoles implements sso.Store.
func (s *Store) SetManagedRoles(ctx context.Context, userID string, managed, given []string, e audit.Event) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Most sign-ins change nothing: they do not wait for the lock on the administrators.
		var wrong bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM roles r WHERE r.handle = ANY($2) AND NOT r.for_agents
			AND (r.handle = ANY($3)) <> EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id = $1 AND ur.role_id = r.id))`,
			userID, managed, orEmpty(given)).Scan(&wrong); err != nil || !wrong {
			return err
		}
		return keepingAnAdministrator(ctx, tx, func() error {
			if _, err := tx.Exec(ctx, `WITH gone AS (DELETE FROM user_roles ur USING roles r WHERE ur.user_id = $1 AND r.id = ur.role_id
				AND r.handle = ANY($2) AND r.handle <> ALL($3))
				INSERT INTO user_roles (user_id, role_id)
				SELECT $1, id FROM roles WHERE handle = ANY($3) AND NOT for_agents ON CONFLICT DO NOTHING`, userID, managed, orEmpty(given)); err != nil {
				return err
			}
			return record(ctx, tx, e)
		})
	})
	return translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// orEmpty is a list PostgreSQL compares with: a nil one would be NULL, which nothing equals or differs from.
func orEmpty(list []string) []string { return append([]string{}, list...) }

// Identities implements accounts.Store.
func (s *Store) Identities(ctx context.Context, userID string) ([]accounts.Identity, error) {
	rows, _ := s.db.Query(ctx, `SELECT id::text, issuer, email, created_at, last_used_at FROM identities
		WHERE user_id = $1 ORDER BY created_at, id`, userID)
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (i accounts.Identity, err error) {
		var used *time.Time
		err = row.Scan(&i.ID, &i.Issuer, &i.Email, &i.CreatedAt, &used)
		i.LastUsedAt = orZero(used)
		return i, err
	})
	return all, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// RemoveIdentity implements accounts.Store. The sessions it opened end with it.
func (s *Store) RemoveIdentity(ctx context.Context, userID, identityID string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		return keepingAnAdministrator(ctx, tx, func() error {
			return one(ctx, tx, `DELETE FROM identities WHERE user_id = $1 AND id = $2`, userID, identityID)
		})
	})
}
