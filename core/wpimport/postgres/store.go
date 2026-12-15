// Package postgres stores the runs of the WordPress import and the map from sources to what they became
// (ADR 0084). The start and the end of a run are written with their audit line in one transaction.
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
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/wpimport"
)

// Store implements wpimport.Store on a connection pool.
type Store struct{ db *pgxpool.Pool }

var _ wpimport.Store = (*Store)(nil)

// New returns a store using db. Run database.Migrate first.
func New(db *pgxpool.Pool) *Store { return &Store{db: db} }

const (
	insertLine = `INSERT INTO audit_log (actor_kind, actor_id, action, target, request_id, address, detail)
		VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7::jsonb, '{}'))`
)

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func record(ctx context.Context, q querier, e audit.Event) error {
	var address *netip.Addr
	if e.Address.IsValid() {
		address = &e.Address
	}
	_, err := q.Exec(ctx, insertLine, e.Actor.Kind, e.Actor.ID, e.Action, e.Target, e.RequestID, address, e.Detail)
	return err
}

// Record implements wpimport.Store.
func (s *Store) Record(ctx context.Context, e audit.Event) error { return record(ctx, s.db, e) }

func scan(row pgx.CollectableRow) (wpimport.Run, error) {
	var r wpimport.Run
	var options, report []byte
	err := row.Scan(&r.ID, &r.Kind, &r.Site, &r.DryRun, &r.Status, &options, &report, &r.Error, &r.StartedBy, &r.CreatedAt, &r.UpdatedAt, &r.FinishedAt)
	if err == nil {
		err = errors.Join(json.Unmarshal(options, &r.Options), json.Unmarshal(report, &r.Report))
	}
	return r, err
}

// translate says an ID that is not one is a run that does not exist.
func translate(err error) error {
	var pg *pgconn.PgError
	if errors.Is(err, pgx.ErrNoRows) || errors.As(err, &pg) && pg.Code == "22P02" {
		return permission.ErrNotFound
	}
	return err
}

// CreateRun implements wpimport.Store.
func (s *Store) CreateRun(ctx context.Context, r wpimport.Run, e audit.Event) (wpimport.Run, error) {
	options, _ := json.Marshal(r.Options) // plain values always encode
	report, _ := json.Marshal(r.Report)
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `INSERT INTO import_runs (source_kind, site, dry_run, options, report, started_by)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text, source_kind, site, dry_run, status, options, report, error, started_by, created_at, updated_at, finished_at`, r.Kind, r.Site, r.DryRun, options, report, r.StartedBy)
		var err error
		if r, err = pgx.CollectExactlyOneRow(rows, scan); err != nil {
			return err
		}
		e.Target = r.ID
		return record(ctx, tx, e)
	})
	return r, err
}

// Progress implements wpimport.Store.
func (s *Store) Progress(ctx context.Context, id string, report *wpimport.Report) error {
	raw, _ := json.Marshal(report) // plain values always encode
	_, err := s.db.Exec(ctx, `UPDATE import_runs SET report = $2, updated_at = now() WHERE id = $1`, id, raw)
	return err
}

// Finish implements wpimport.Store.
func (s *Store) Finish(ctx context.Context, id, status, failure string, report *wpimport.Report, e audit.Event) error {
	raw, _ := json.Marshal(report)
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE import_runs SET status = $2, error = $3, report = $4, updated_at = now(), finished_at = now() WHERE id = $1`,
			id, status, failure, raw); err != nil {
			return err
		}
		return record(ctx, tx, e)
	})
}

// Run implements wpimport.Store.
func (s *Store) Run(ctx context.Context, id string) (wpimport.Run, error) {
	rows, _ := s.db.Query(ctx, `SELECT id::text, source_kind, site, dry_run, status, options, report, error, started_by, created_at, updated_at, finished_at FROM import_runs WHERE id = $1`, id)
	r, err := pgx.CollectExactlyOneRow(rows, scan)
	return r, translate(err)
}

// Runs implements wpimport.Store.
func (s *Store) Runs(ctx context.Context, limit int) ([]wpimport.Run, error) {
	rows, _ := s.db.Query(ctx, `SELECT id::text, source_kind, site, dry_run, status, options, report, error, started_by, created_at, updated_at, finished_at FROM import_runs ORDER BY created_at DESC, id LIMIT $1`, limit)
	return pgx.CollectRows(rows, scan)
}

// Interrupt implements wpimport.Store.
func (s *Store) Interrupt(ctx context.Context) error {
	_, err := s.db.Exec(ctx, `UPDATE import_runs SET status = 'interrupted', error = 'The server stopped.', finished_at = now() WHERE status = 'running'`)
	return err
}

// Mapped implements wpimport.Store.
func (s *Store) Mapped(ctx context.Context, site, kind, sourceID string) (wpimport.Mapping, bool, error) {
	m := wpimport.Mapping{Kind: kind, SourceID: sourceID}
	err := s.db.QueryRow(ctx, `SELECT target_id, collection, fingerprint FROM import_items WHERE site = $1 AND kind = $2 AND source_id = $3`,
		site, kind, sourceID).Scan(&m.TargetID, &m.Collection, &m.Fingerprint)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, false, nil
	}
	return m, err == nil, err
}

// Map implements wpimport.Store. A source item brought again after its target was deleted points to the
// new one.
func (s *Store) Map(ctx context.Context, site, runID string, m wpimport.Mapping) error {
	_, err := s.db.Exec(ctx, `INSERT INTO import_items (site, kind, source_id, target_id, collection, fingerprint, run_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (site, kind, source_id) DO UPDATE SET target_id = EXCLUDED.target_id, collection = EXCLUDED.collection,
			fingerprint = EXCLUDED.fingerprint, run_id = EXCLUDED.run_id`,
		site, m.Kind, m.SourceID, m.TargetID, m.Collection, m.Fingerprint, runID)
	return err
}
