// Package postgres keeps saved templates in PostgreSQL (ADR 0080). A save appends its audit line in
// the same transaction, so none is committed without it.
package postgres

import (
	"context"
	"errors"
	"net/netip"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/templates"
)

// Store implements templates.Store on a connection pool.
type Store struct{ db *pgxpool.Pool }

var _ templates.Store = (*Store)(nil)

// New returns a store using db. Run database.Migrate first.
func New(db *pgxpool.Pool) *Store { return &Store{db: db} }

func scan(row pgx.CollectableRow) (templates.Template, error) {
	var t templates.Template
	err := row.Scan(&t.ID, &t.Name, &t.Description, &t.Data, &t.CreatedAt)
	return t, err
}

// translate maps what the database says to what the services understand.
func translate(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.As(err, &pg) && pg.Code == "22P02":
		return permission.ErrNotFound
	case errors.As(err, &pg) && pg.Code == "23505":
		return permission.ErrConflict
	}
	return err
}

// Templates implements templates.Store.
func (s *Store) Templates(ctx context.Context, collection string) ([]templates.Template, error) {
	var known bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_definitions WHERE kind = 'collection' AND handle = $1)`, collection).Scan(&known); err != nil {
		return nil, err
	}
	if !known {
		return nil, permission.ErrNotFound
	}
	rows, _ := s.db.Query(ctx, `SELECT t.id::text, t.name, t.description, t.data, t.created_at FROM entry_templates t JOIN schema_definitions c ON c.id = t.collection_id
		WHERE c.handle = $1 ORDER BY lower(t.name), t.id`, collection)
	return pgx.CollectRows(rows, scan)
}

// Save implements templates.Store.
func (s *Store) Save(ctx context.Context, collection, createdBy string, t templates.Template, e audit.Event) (templates.Template, error) {
	var saved templates.Template
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `INSERT INTO entry_templates AS t (collection_id, name, description, data, created_by)
			SELECT c.id, $2, $3, $4, $5::uuid FROM schema_definitions c WHERE c.kind = 'collection' AND c.handle = $1
			RETURNING t.id::text, t.name, t.description, t.data, t.created_at`, collection, t.Name, t.Description, t.Data, createdBy)
		var err error
		if saved, err = pgx.CollectExactlyOneRow(rows, scan); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
	return saved, translate(err)
}

// Delete implements templates.Store.
func (s *Store) Delete(ctx context.Context, id string, e audit.Event) error {
	return translate(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM entry_templates WHERE id = $1::uuid`, id)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, e)
	}))
}

// The starting template of a collection is a row of site_settings, whose key ends with the collection's handle.
// The row also names the collection by its identifier: one created later under the same handle starts from
// nothing.

// Start implements templates.Store.
func (s *Store) Start(ctx context.Context, collection string) (string, error) {
	var id string
	err := s.db.QueryRow(ctx, `SELECT v.value ->> 'template' FROM schema_definitions c
		JOIN site_settings v ON v.key = 'templates.start:' || c.handle AND (v.value ->> 'collection')::bigint = c.id
		WHERE c.kind = 'collection' AND c.handle = $1`, collection).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// SetStart implements templates.Store.
func (s *Store) SetStart(ctx context.Context, collection, template string, e audit.Event) error {
	return translate(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO site_settings (key, value)
			SELECT 'templates.start:' || c.handle, jsonb_build_object('collection', c.id, 'template', $2::text)
			FROM schema_definitions c WHERE c.kind = 'collection' AND c.handle = $1
			ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = now()`, collection, template)
		if err == nil && tag.RowsAffected() == 0 {
			err = pgx.ErrNoRows
		}
		if err != nil {
			return err
		}
		return record(ctx, tx, e)
	}))
}

// Record implements templates.Store.
func (s *Store) Record(ctx context.Context, e audit.Event) error { return record(ctx, s.db, e) }

const insertEvent = `INSERT INTO audit_log (actor_kind, actor_id, action, target, request_id, address, detail)
	VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7::jsonb, '{}'))`

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func record(ctx context.Context, q querier, e audit.Event) error {
	var address *netip.Addr
	if e.Address.IsValid() {
		address = &e.Address
	}
	_, err := q.Exec(ctx, insertEvent, e.Actor.Kind, e.Actor.ID, e.Action, e.Target, e.RequestID, address, e.Detail)
	return err
}
