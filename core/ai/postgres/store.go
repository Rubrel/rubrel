// Package postgres stores the AI providers, their sealed keys and the consents in PostgreSQL (ADR 0098,
// ADR 0099). Every change appends its audit line in the same transaction, so none is committed without it.
package postgres

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/permission"
)

// Store implements ai.Store on a connection pool.
type Store struct{ db *pgxpool.Pool }

var _ ai.Store = (*Store)(nil)

// New returns a store using db. Run database.Migrate first.
func New(db *pgxpool.Pool) *Store { return &Store{db: db} }

// The statements are whole, constant texts: the values travel as parameters. A consent counts only for
// the kind and address it was given for.
const (
	listProviders = `SELECT p.id::text, p.name, p.kind, p.base_url, p.model, p.api_key, p.key_hint, p.created_at, p.updated_at,
			c.classes, c.given_by, u.name AS given_by_name, c.given_at
		FROM ai_providers p
		LEFT JOIN ai_consents c ON c.provider_id = p.id AND c.revoked_at IS NULL AND c.kind = p.kind AND c.base_url = p.base_url
		LEFT JOIN users u ON u.id::text = c.given_by
		ORDER BY lower(p.name)`
	oneProvider = `SELECT p.id::text, p.name, p.kind, p.base_url, p.model, p.api_key, p.key_hint, p.created_at, p.updated_at,
			c.classes, c.given_by, u.name AS given_by_name, c.given_at
		FROM ai_providers p
		LEFT JOIN ai_consents c ON c.provider_id = p.id AND c.revoked_at IS NULL AND c.kind = p.kind AND c.base_url = p.base_url
		LEFT JOIN users u ON u.id::text = c.given_by
		WHERE p.id = $1`
	insertProvider = `INSERT INTO ai_providers (id, name, kind, base_url, model) VALUES ($1, $2, $3, $4, $5)`
	updateProvider = `UPDATE ai_providers SET name = $2, kind = $3, base_url = $4, model = $5, updated_at = now(),
			api_key = CASE WHEN kind = $3 AND base_url = $4 THEN api_key END,
			key_hint = CASE WHEN kind = $3 AND base_url = $4 THEN key_hint ELSE '' END
		WHERE id = $1`
	// endStrayConsent ends the consent of a provider that no longer is where it was given for.
	endStrayConsent = `UPDATE ai_consents c SET revoked_at = now(), revoked_by = $2 FROM ai_providers p
		WHERE c.provider_id = $1 AND p.id = c.provider_id AND c.revoked_at IS NULL AND (c.kind <> p.kind OR c.base_url <> p.base_url)`
	endConsent     = `UPDATE ai_consents SET revoked_at = now(), revoked_by = $2 WHERE provider_id = $1 AND revoked_at IS NULL`
	deleteProvider = `DELETE FROM ai_providers WHERE id = $1`
	setKey         = `UPDATE ai_providers SET api_key = $4, key_hint = $5, updated_at = now() WHERE id = $1 AND kind = $2 AND base_url = $3`
	// lockProvider makes two administrators who consent at once take turns.
	lockProvider  = `SELECT id FROM ai_providers WHERE id = $1 AND kind = $2 AND base_url = $3 FOR UPDATE`
	insertConsent = `INSERT INTO ai_consents (provider_id, provider_name, kind, base_url, classes, given_by) VALUES ($1, $2, $3, $4, $5, $6)`
	insertEvent   = `INSERT INTO audit_log (actor_kind, actor_id, action, target, request_id, address, detail)
		VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7::jsonb, '{}'))`
)

type stored struct {
	provider ai.Provider
	sealed   []byte
}

func scan(row pgx.CollectableRow) (stored, error) {
	var s stored
	var kind string
	var classes []string
	var by, name *string
	consent := ai.Consent{}
	var given *time.Time
	p := &s.provider
	err := row.Scan(&p.ID, &p.Name, &kind, &p.BaseURL, &p.Model, &s.sealed, &p.KeyHint, &p.CreatedAt, &p.UpdatedAt, &classes, &by, &name, &given)
	p.Kind, p.HasKey = ai.Kind(kind), len(s.sealed) > 0
	if by != nil {
		consent.GivenBy, consent.GivenAt = *by, *given
		for _, class := range classes {
			consent.Classes = append(consent.Classes, ai.Class(class))
		}
		if name != nil {
			consent.GivenByName = *name
		}
		p.Consent = &consent
	}
	return s, err
}

// Providers implements ai.Store.
func (s *Store) Providers(ctx context.Context) ([]ai.Provider, error) {
	rows, _ := s.db.Query(ctx, listProviders)
	found, err := pgx.CollectRows(rows, scan)
	all := make([]ai.Provider, len(found))
	for i, f := range found {
		all[i] = f.provider
	}
	return all, err
}

// Provider implements ai.Store.
func (s *Store) Provider(ctx context.Context, id string) (ai.Provider, []byte, error) {
	rows, _ := s.db.Query(ctx, oneProvider, id)
	found, err := pgx.CollectExactlyOneRow(rows, scan)
	return found.provider, found.sealed, translate(err)
}

// translate maps what the database says to what the service layers understand: no row, or an ID that is
// not one, is a provider that does not exist; a second provider of the same name is a conflict.
func translate(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.As(err, &pg) && pg.Code == "22P02":
		return permission.ErrNotFound
	case errors.As(err, &pg) && pg.Code == "23505":
		return errors.Join(errors.New("another provider has this name"), permission.ErrConflict)
	}
	return err
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func record(ctx context.Context, q execer, e audit.Event) error {
	address := &e.Address
	if !e.Address.IsValid() {
		address = (*netip.Addr)(nil)
	}
	_, err := q.Exec(ctx, insertEvent, e.Actor.Kind, e.Actor.ID, e.Action, e.Target, e.RequestID, address, e.Detail)
	return err
}

// Record implements ai.Store.
func (s *Store) Record(ctx context.Context, e audit.Event) error { return record(ctx, s.db, e) }

// step is a statement of a change. When it must find a row and does not, the change is undone with the error.
type step struct {
	sql     string
	args    []any
	missing error
}

// change runs the steps and appends the audit line, in one transaction.
func (s *Store) change(ctx context.Context, e audit.Event, steps ...step) error {
	return translate(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, st := range steps {
			tag, err := tx.Exec(ctx, st.sql, st.args...)
			if err != nil {
				return err
			}
			if st.missing != nil && tag.RowsAffected() == 0 {
				return st.missing
			}
		}
		return record(ctx, tx, e)
	}))
}

// Create implements ai.Store.
func (s *Store) Create(ctx context.Context, p ai.Provider, e audit.Event) error {
	return s.change(ctx, e, step{sql: insertProvider, args: []any{p.ID, p.Name, p.Kind, p.BaseURL, p.Model}})
}

// Update implements ai.Store.
func (s *Store) Update(ctx context.Context, p ai.Provider, by string, e audit.Event) error {
	return s.change(ctx, e,
		step{sql: updateProvider, args: []any{p.ID, p.Name, p.Kind, p.BaseURL, p.Model}, missing: permission.ErrNotFound},
		step{sql: endStrayConsent, args: []any{p.ID, by}}, step{sql: cancelStray, args: []any{p.ID}})
}

// Delete implements ai.Store.
func (s *Store) Delete(ctx context.Context, id, by string, e audit.Event) error {
	return s.change(ctx, e, step{sql: endConsent, args: []any{id, by}}, step{sql: cancelStray, args: []any{id}},
		step{sql: deleteProvider, args: []any{id}, missing: permission.ErrNotFound})
}

// SetKey implements ai.Store.
func (s *Store) SetKey(ctx context.Context, p ai.Provider, sealed []byte, hint string, e audit.Event) error {
	return s.change(ctx, e, step{sql: setKey, args: []any{p.ID, p.Kind, p.BaseURL, sealed, hint}, missing: permission.ErrConflict})
}

// Consent implements ai.Store.
func (s *Store) Consent(ctx context.Context, p ai.Provider, classes []ai.Class, by string, e audit.Event) error {
	names := make([]string, len(classes))
	for i, class := range classes {
		names[i] = string(class)
	}
	return s.change(ctx, e,
		step{sql: lockProvider, args: []any{p.ID, p.Kind, p.BaseURL}, missing: permission.ErrConflict},
		step{sql: endConsent, args: []any{p.ID, by}},
		step{sql: insertConsent, args: []any{p.ID, p.Name, p.Kind, p.BaseURL, names, by}})
}

// Revoke implements ai.Store.
func (s *Store) Revoke(ctx context.Context, id, by string, e audit.Event) error {
	return s.change(ctx, e, step{sql: endConsent, args: []any{id, by}, missing: permission.ErrNotFound}, step{sql: cancelStray, args: []any{id}})
}
