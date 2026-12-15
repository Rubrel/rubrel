// Package postgres stores what sites wrote of the help, and the tours people have seen, in PostgreSQL
// (ADR 0079). A change of an override appends its audit line in the same transaction, so none is
// committed without it.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/help"
	"github.com/rubrel/rubrel/core/permission"
)

// Store implements help.Store on a connection pool.
type Store struct{ db *pgxpool.Pool }

var _ help.Store = (*Store)(nil)

// New returns a store using db. Run database.Migrate first.
func New(db *pgxpool.Pool) *Store { return &Store{db: db} }

// translate maps what the database says to what the service layers understand: no row, or a user ID that is not one or not a user, is
// something that does not exist.
func translate(err error) error {
	var pg *pgconn.PgError
	if errors.Is(err, pgx.ErrNoRows) || errors.As(err, &pg) && (pg.Code == "22P02" || pg.Code == "23503") {
		return permission.ErrNotFound
	}
	return err
}

// Overrides implements help.Store.
func (s *Store) Overrides(ctx context.Context, locales []string) ([]help.Override, error) {
	rows, _ := s.db.Query(ctx, `SELECT key, locale, hint, tooltip, panel, steps, updated_by, updated_at
		FROM help_entries WHERE locale = ANY($1) ORDER BY key, locale`, locales)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (help.Override, error) {
		var o help.Override
		var steps []byte
		err := row.Scan(&o.Key, &o.Locale, &o.Hint, &o.Tooltip, &o.Panel, &steps, &o.UpdatedBy, &o.UpdatedAt)
		if err == nil {
			err = json.Unmarshal(steps, &o.Steps)
		}
		return o, err
	})
}

const insertEvent = `INSERT INTO audit_log (actor_kind, actor_id, action, target, request_id, address, detail)
	VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7::jsonb, '{}'))`

// change runs one write and appends its event in the same transaction.
func (s *Store) change(ctx context.Context, e audit.Event, write func(pgx.Tx) error) error {
	return translate(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := write(tx); err != nil {
			return err
		}
		return record(ctx, tx, e)
	}))
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func record(ctx context.Context, q execer, e audit.Event) error {
	var address *netip.Addr
	if e.Address.IsValid() {
		address = &e.Address
	}
	_, err := q.Exec(ctx, insertEvent, e.Actor.Kind, e.Actor.ID, e.Action, e.Target, e.RequestID, address, e.Detail)
	return err
}

// Record implements help.Store.
func (s *Store) Record(ctx context.Context, e audit.Event) error { return record(ctx, s.db, e) }

// Put implements help.Store.
func (s *Store) Put(ctx context.Context, o help.Override, e audit.Event) error {
	steps, _ := json.Marshal(append([]help.Step{}, o.Steps...)) // strings always encode
	return s.change(ctx, e, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO help_entries (key, locale, hint, tooltip, panel, steps, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (key, locale) DO UPDATE SET hint = $3, tooltip = $4, panel = $5, steps = $6, updated_by = $7, updated_at = $8`,
			o.Key, o.Locale, o.Hint, o.Tooltip, o.Panel, steps, o.UpdatedBy, o.UpdatedAt)
		return err
	})
}

// Reset implements help.Store.
func (s *Store) Reset(ctx context.Context, key, locale string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM help_entries WHERE key = $1 AND locale = $2`, key, locale)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}

// Seen implements help.Store.
func (s *Store) Seen(ctx context.Context, userID string) ([]string, error) {
	rows, _ := s.db.Query(ctx, `SELECT tour FROM help_tours_seen WHERE user_id = $1 ORDER BY tour`, userID)
	tours, err := pgx.CollectRows(rows, pgx.RowTo[string])
	return tours, translate(err)
}

// See implements help.Store.
func (s *Store) See(ctx context.Context, userID, tour string) error {
	_, err := s.db.Exec(ctx, `INSERT INTO help_tours_seen (user_id, tour) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, tour)
	return translate(err)
}

// Unsee implements help.Store.
func (s *Store) Unsee(ctx context.Context, userID, tour string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM help_tours_seen WHERE user_id = $1 AND tour = $2`, userID, tour)
	return translate(err)
}
