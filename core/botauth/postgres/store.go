// Package postgres stores the agent rules, the settings and the traffic counts of the site in PostgreSQL
// (ADR 0085). Every change of a rule or a setting appends its audit line in the same transaction.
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
	"github.com/rubrel/rubrel/core/botauth"
	"github.com/rubrel/rubrel/core/permission"
)

// Store implements botauth.Store on a connection pool.
type Store struct{ db *pgxpool.Pool }

var _ botauth.Store = (*Store)(nil)

// New returns a store using db. Run database.Migrate first.
func New(db *pgxpool.Pool) *Store { return &Store{db: db} }

// The statements are whole, constant texts: the values travel as parameters.
const (
	listAgents = `SELECT id::text, name, COALESCE(origin, ''), COALESCE(token, ''), policy, rate, created_at, updated_at
		FROM agent_rules ORDER BY lower(name), id`
	insertAgent = `INSERT INTO agent_rules (name, origin, token, policy, rate) VALUES ($1, $2, $3, $4, $5)
		RETURNING id::text, name, COALESCE(origin, ''), COALESCE(token, ''), policy, rate, created_at, updated_at`
	updateAgent = `UPDATE agent_rules SET name = $2, origin = $3, token = $4, policy = $5, rate = $6, updated_at = now()
		WHERE id = $1
		RETURNING id::text, name, COALESCE(origin, ''), COALESCE(token, ''), policy, rate, created_at, updated_at`
)

func scanAgent(row pgx.CollectableRow) (botauth.Agent, error) {
	var a botauth.Agent
	var policy string
	err := row.Scan(&a.ID, &a.Name, &a.Origin, &a.Token, &policy, &a.Rate, &a.CreatedAt, &a.UpdatedAt)
	a.Policy = botauth.Policy(policy)
	return a, err
}

// translate maps what the database says to what the service layers understand: no row, or an ID that
// is not one, is a rule that does not exist; a second rule for an origin or a token is a conflict.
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

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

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

// Record implements botauth.Store.
func (s *Store) Record(ctx context.Context, e audit.Event) error { return record(ctx, s.db, e) }

// change runs one write and appends its event in the same transaction.
func (s *Store) change(ctx context.Context, e audit.Event, write func(pgx.Tx) error) error {
	return translate(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := write(tx); err != nil {
			return err
		}
		return record(ctx, tx, e)
	}))
}

// Agents implements botauth.Store.
func (s *Store) Agents(ctx context.Context) ([]botauth.Agent, error) {
	rows, _ := s.db.Query(ctx, listAgents)
	return pgx.CollectRows(rows, scanAgent)
}

// CreateAgent implements botauth.Store.
func (s *Store) CreateAgent(ctx context.Context, a botauth.Agent, e audit.Event) (botauth.Agent, error) {
	err := s.change(ctx, e, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, insertAgent, a.Name, nullable(a.Origin), nullable(a.Token), string(a.Policy), a.Rate)
		var err error
		a, err = pgx.CollectExactlyOneRow(rows, scanAgent)
		return err
	})
	return a, err
}

// UpdateAgent implements botauth.Store.
func (s *Store) UpdateAgent(ctx context.Context, a botauth.Agent, e audit.Event) (botauth.Agent, error) {
	err := s.change(ctx, e, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, updateAgent, a.ID, a.Name, nullable(a.Origin), nullable(a.Token), string(a.Policy), a.Rate)
		var err error
		a, err = pgx.CollectExactlyOneRow(rows, scanAgent)
		return err
	})
	return a, err
}

// DeleteAgent implements botauth.Store.
func (s *Store) DeleteAgent(ctx context.Context, id string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM agent_rules WHERE id = $1`, id)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}

// Settings implements botauth.Store.
func (s *Store) Settings(ctx context.Context) (botauth.Settings, error) {
	var out botauth.Settings
	var policy string
	err := s.db.QueryRow(ctx, `SELECT default_policy, default_rate, retention_days FROM agent_settings`).Scan(&policy, &out.DefaultRate, &out.RetentionDays)
	out.DefaultPolicy = botauth.Policy(policy)
	return out, err
}

// SaveSettings implements botauth.Store.
func (s *Store) SaveSettings(ctx context.Context, in botauth.Settings, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE agent_settings SET default_policy = $1, default_rate = $2, retention_days = $3`,
			string(in.DefaultPolicy), in.DefaultRate, in.RetentionDays)
		return err
	})
}

// AddTraffic implements botauth.Sink: the counts are added to what their hour already holds.
func (s *Store) AddTraffic(ctx context.Context, counts []botauth.Count) error {
	batch := &pgx.Batch{}
	for _, c := range counts {
		batch.Queue(`INSERT INTO agent_traffic (bucket, agent, class, decision, reason, requests) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (bucket, agent, class, decision, reason) DO UPDATE SET requests = agent_traffic.requests + EXCLUDED.requests`,
			c.Bucket, c.Agent, c.Class, c.Decision, c.Reason, c.Requests)
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		results := tx.SendBatch(ctx, batch)
		for range counts {
			if _, err := results.Exec(); err != nil {
				_ = results.Close()
				return err
			}
		}
		return results.Close()
	})
}

// Traffic implements botauth.Store.
func (s *Store) Traffic(ctx context.Context, since time.Time) ([]botauth.Traffic, error) {
	rows, _ := s.db.Query(ctx, `SELECT agent, class, decision, reason, sum(requests)::bigint, max(bucket) FROM agent_traffic
		WHERE bucket >= $1 GROUP BY agent, class, decision, reason ORDER BY sum(requests) DESC, agent, class, decision, reason`, since)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (botauth.Traffic, error) {
		var t botauth.Traffic
		err := row.Scan(&t.Agent, &t.Class, &t.Decision, &t.Reason, &t.Requests, &t.LastSeen)
		return t, err
	})
}

// Prune implements botauth.Store.
func (s *Store) Prune(ctx context.Context, before time.Time) (int, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM agent_traffic WHERE bucket < $1`, before)
	return int(tag.RowsAffected()), err
}
