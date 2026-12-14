// Package postgres stores users, roles, API tokens and the audit log in PostgreSQL (ADR 0013). It
// implements permission.Store and auth.TokenStore; every write appends its audit event in the same
// transaction, so no change is committed without its line in the log.
package postgres

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Store implements permission.Store and auth.TokenStore on a connection pool.
type Store struct {
	db *pgxpool.Pool
}

var (
	_ permission.Store = (*Store)(nil)
	_ auth.TokenStore  = (*Store)(nil)
)

// NewStore returns a store using db. Run database.Migrate first.
func NewStore(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

// querier is what a pool and a transaction share.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

const insertEvent = `INSERT INTO audit_log (actor_kind, actor_id, action, target, request_id, address, detail)
	VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7::jsonb, '{}'))`

func record(ctx context.Context, q querier, e audit.Event) error {
	_, err := q.Exec(ctx, insertEvent, e.Actor.Kind, e.Actor.ID, e.Action, e.Target, e.RequestID, address(e.Address), e.Detail)
	return err
}

// address maps the zero address to NULL.
func address(a netip.Addr) *netip.Addr {
	if !a.IsValid() {
		return nil
	}
	return &a
}

// Record appends an event that no other write carries, such as a read by an AI client (ADR 0045). A
// write that changes a row appends its event in the same transaction instead.
func (s *Store) Record(ctx context.Context, e audit.Event) error {
	return record(ctx, s.db, e)
}

// CreateUser adds a user and returns their ID. Sign-in credentials come with the sign-in work.
func (s *Store) CreateUser(ctx context.Context, email, name string) (string, error) {
	var id string
	err := s.db.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ($1, $2) RETURNING id::text`, email, name).Scan(&id)
	return id, err
}

// DisableUser disables a user: their tokens stop working at once.
func (s *Store) DisableUser(ctx context.Context, id string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET disabled_at = now() WHERE id = $1`, id)
	return err
}

// RolesOf implements permission.Store.
func (s *Store) RolesOf(ctx context.Context, userID string) ([]permission.RoleRef, error) {
	rows, _ := s.db.Query(ctx, `SELECT r.id, r.version FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1 ORDER BY r.id`, userID)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[permission.RoleRef])
}

const selectRole = `SELECT id, handle, name, unrestricted, for_agents, version FROM roles`

const (
	selectRoleByID     = selectRole + ` WHERE id = $1`
	selectRoleByHandle = selectRole + ` WHERE handle = $1`
)

// Role implements permission.Store.
func (s *Store) Role(ctx context.Context, id int64) (permission.Role, error) {
	return s.loadRole(ctx, selectRoleByID, id)
}

// RoleByHandle implements permission.Store.
func (s *Store) RoleByHandle(ctx context.Context, handle string) (permission.Role, error) {
	return s.loadRole(ctx, selectRoleByHandle, handle)
}

func (s *Store) loadRole(ctx context.Context, query string, key any) (permission.Role, error) {
	var r permission.Role
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, query, key).Scan(&r.ID, &r.Handle, &r.Name, &r.Unrestricted, &r.ForAgents, &r.Version)
		if err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, `SELECT permission, scope FROM permissions WHERE role_id = $1 ORDER BY permission`, r.ID)
		if r.Grants, err = pgx.CollectRows(rows, scanGrant); err != nil {
			return err
		}
		rows, _ = tx.Query(ctx, `SELECT collection, field, access FROM field_rules WHERE role_id = $1
			ORDER BY collection, field`, r.ID)
		r.FieldRules, err = pgx.CollectRows(rows, pgx.RowToStructByPos[permission.FieldRule])
		return err
	})
	return r, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

func scanGrant(row pgx.CollectableRow) (permission.Grant, error) {
	var text string
	var g permission.Grant
	if err := row.Scan(&text, &g.Scope); err != nil {
		return g, err
	}
	var err error
	g.Permission, err = capability.ParsePermission(text)
	return g, err
}

// CreateRole implements permission.Store.
func (s *Store) CreateRole(ctx context.Context, r permission.Role, e audit.Event) (permission.Role, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO roles (handle, name, unrestricted, for_agents) VALUES ($1, $2, $3, $4)
			RETURNING id, version`, r.Handle, r.Name, r.Unrestricted, r.ForAgents).Scan(&r.ID, &r.Version)
		if err != nil {
			return err
		}
		return writeRoleContent(ctx, tx, r, e)
	})
	return r, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// UpdateRole implements permission.Store.
func (s *Store) UpdateRole(ctx context.Context, r permission.Role, e audit.Event) (permission.Role, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE roles SET name = $2, unrestricted = $3, for_agents = $4,
				version = version + 1, updated_at = now()
			WHERE id = $1 AND version = $5 RETURNING version`,
			r.ID, r.Name, r.Unrestricted, r.ForAgents, r.Version).Scan(&r.Version)
		if errors.Is(err, pgx.ErrNoRows) {
			return permission.ErrConflict
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM permissions WHERE role_id = $1`, r.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM field_rules WHERE role_id = $1`, r.ID); err != nil {
			return err
		}
		return writeRoleContent(ctx, tx, r, e)
	})
	return r, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

func writeRoleContent(ctx context.Context, tx pgx.Tx, r permission.Role, e audit.Event) error {
	for _, g := range r.Grants {
		if _, err := tx.Exec(ctx, `INSERT INTO permissions (role_id, permission, scope) VALUES ($1, $2, $3)`,
			r.ID, g.Permission.String(), g.Scope); err != nil {
			return err
		}
	}
	for _, f := range r.FieldRules {
		if _, err := tx.Exec(ctx, `INSERT INTO field_rules (role_id, collection, field, access) VALUES ($1, $2, $3, $4)`,
			r.ID, f.Collection, f.Field, f.Access); err != nil {
			return err
		}
	}
	return record(ctx, tx, e)
}

// SetUserRoles implements permission.Store.
func (s *Store) SetUserRoles(ctx context.Context, userID string, roleIDs []int64, e audit.Event) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) SELECT $1, unnest($2::bigint[])`,
			userID, roleIDs); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
	return translate(err, permission.ErrNotFound, permission.ErrConflict)
}

const selectIssued = `SELECT t.id::text, t.kind, t.owner_id::text, t.name, t.display_prefix, t.restrictions,
	t.expires_at, t.revoked_at, t.last_used_at, t.created_at, t.hash, u.disabled_at IS NOT NULL
	FROM api_tokens t JOIN users u ON u.id = t.owner_id`

const (
	selectIssuedByHash  = selectIssued + ` WHERE t.hash = $1`
	selectIssuedByID    = selectIssued + ` WHERE t.id = $1`
	selectIssuedByOwner = selectIssued + ` WHERE t.owner_id = $1 ORDER BY t.created_at, t.id`
)

// CreateToken implements auth.TokenStore.
func (s *Store) CreateToken(ctx context.Context, t auth.Token, hash []byte, e audit.Event) (auth.Token, error) {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO api_tokens (kind, owner_id, name, display_prefix, hash, restrictions, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id::text, created_at`,
			t.Kind, t.OwnerID, t.Name, t.DisplayPrefix, hash, t.Restrictions, nullTime(t.ExpiresAt)).Scan(&t.ID, &t.CreatedAt)
		if err != nil {
			return err
		}
		e.Target = t.ID
		return record(ctx, tx, e)
	})
	return t, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// CredentialByHash implements auth.TokenStore.
func (s *Store) CredentialByHash(ctx context.Context, hash []byte) (auth.Credential, error) {
	rows, _ := s.db.Query(ctx, selectIssuedByHash, hash)
	c, err := pgx.CollectExactlyOneRow(rows, scanCredential)
	return c, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// Token implements auth.TokenStore.
func (s *Store) Token(ctx context.Context, id string) (auth.Token, error) {
	rows, _ := s.db.Query(ctx, selectIssuedByID, id)
	c, err := pgx.CollectExactlyOneRow(rows, scanCredential)
	return c.Token, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// Tokens implements auth.TokenStore.
func (s *Store) Tokens(ctx context.Context, ownerID string) ([]auth.Token, error) {
	rows, _ := s.db.Query(ctx, selectIssuedByOwner, ownerID)
	all, err := pgx.CollectRows(rows, scanCredential)
	tokens := make([]auth.Token, len(all))
	for i, c := range all {
		tokens[i] = c.Token
	}
	return tokens, translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

func scanCredential(row pgx.CollectableRow) (auth.Credential, error) {
	var c auth.Credential
	var expires, revoked, used *time.Time
	err := row.Scan(&c.ID, &c.Kind, &c.OwnerID, &c.Name, &c.DisplayPrefix, &c.Restrictions,
		&expires, &revoked, &used, &c.CreatedAt, &c.Hash, &c.OwnerDisabled)
	c.ExpiresAt, c.RevokedAt, c.LastUsedAt = orZero(expires), orZero(revoked), orZero(used)
	return c, err
}

// RevokeToken implements auth.TokenStore. Revoking twice keeps the first date.
func (s *Store) RevokeToken(ctx context.Context, id string, at time.Time, e audit.Event) error {
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE api_tokens SET revoked_at = coalesce(revoked_at, $2) WHERE id = $1`, id, at)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return auth.ErrNotFound
		}
		return record(ctx, tx, e)
	})
	return translate(err, auth.ErrNotFound, auth.ErrInvalid)
}

// UseToken implements auth.TokenStore in one statement: the last use, and the event if the address is
// new for this token.
func (s *Store) UseToken(ctx context.Context, id string, at time.Time, from netip.Addr, e audit.Event) error {
	_, err := s.db.Exec(ctx, `WITH used AS (UPDATE api_tokens SET last_used_at = $2 WHERE id = $1),
		seen AS (INSERT INTO api_token_addresses (token_id, address) SELECT $1, $3 WHERE $3::inet IS NOT NULL
			ON CONFLICT DO NOTHING RETURNING token_id)
		INSERT INTO audit_log (actor_kind, actor_id, action, target, request_id, address)
		SELECT $4, $5, $6, $7, $8, $3 FROM seen`,
		id, at, address(from), e.Actor.Kind, e.Actor.ID, e.Action, e.Target, e.RequestID)
	return err
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func orZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// translate maps missing rows and constraint violations to the domain errors.
func translate(err, notFound, invalid error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return notFound
	case errors.As(err, &pgErr) && pgErr.Code == "23505": // unique_violation
		return invalid
	case errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "22P02"):
		// foreign_key_violation, or invalid_text_representation of an identifier that cannot exist
		return notFound
	}
	return err
}
