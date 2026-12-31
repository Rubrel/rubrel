// Package postgres stores webhooks and their deliveries in PostgreSQL (ADR 0077). Every change of a
// webhook appends its audit line in the same transaction, so none is committed without it.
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
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/webhooks"
)

// Store implements webhooks.Store on a connection pool.
type Store struct{ db *pgxpool.Pool }

var _ webhooks.Store = (*Store)(nil)

// New returns a store using db. Run database.Migrate first.
func New(db *pgxpool.Pool) *Store { return &Store{db: db} }

const (
	listWebhooks = `SELECT id::text, name, url, events, collections, enabled, secret_prefix, created_at, updated_at FROM webhooks ORDER BY lower(name), id`
	oneWebhook   = `SELECT id::text, name, url, events, collections, enabled, secret_prefix, created_at, updated_at FROM webhooks WHERE id = $1`
)

func scanWebhook(row pgx.CollectableRow) (webhooks.Webhook, error) {
	var w webhooks.Webhook
	var events []string
	err := row.Scan(&w.ID, &w.Name, &w.URL, &events, &w.Collections, &w.Enabled, &w.SecretPrefix, &w.CreatedAt, &w.UpdatedAt)
	for _, e := range events {
		w.Events = append(w.Events, webhooks.Event(e))
	}
	return w, err
}

// Webhooks implements webhooks.Store.
func (s *Store) Webhooks(ctx context.Context) ([]webhooks.Webhook, error) {
	rows, _ := s.db.Query(ctx, listWebhooks)
	return pgx.CollectRows(rows, scanWebhook)
}

// Webhook implements webhooks.Store.
func (s *Store) Webhook(ctx context.Context, id string) (webhooks.Webhook, error) {
	rows, _ := s.db.Query(ctx, oneWebhook, id)
	w, err := pgx.CollectExactlyOneRow(rows, scanWebhook)
	return w, translate(err)
}

// translate maps what the database says to what the service layers understand: no row, or an ID that
// is not one, is a webhook that does not exist.
func translate(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.As(err, &pg) && pg.Code == "22P02":
		return permission.ErrNotFound
	}
	return err
}

func names(events []webhooks.Event) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = string(e)
	}
	return out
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

// Record implements webhooks.Store.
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

// one runs a statement that must change a row.
func one(ctx context.Context, tx pgx.Tx, query string, args ...any) error {
	tag, err := tx.Exec(ctx, query, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}

// Create implements webhooks.Store.
func (s *Store) Create(ctx context.Context, w webhooks.Webhook, sealed []byte, e audit.Event) (webhooks.Webhook, error) {
	err := s.change(ctx, e, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `INSERT INTO webhooks (name, url, events, collections, enabled, secret, secret_prefix)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id::text, name, url, events, collections, enabled, secret_prefix, created_at, updated_at`,
			w.Name, w.URL, names(w.Events), nonNil(w.Collections), w.Enabled, sealed, w.SecretPrefix)
		var err error
		w, err = pgx.CollectExactlyOneRow(rows, scanWebhook)
		return err
	})
	return w, err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Update implements webhooks.Store.
func (s *Store) Update(ctx context.Context, w webhooks.Webhook, e audit.Event) (webhooks.Webhook, error) {
	err := s.change(ctx, e, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `UPDATE webhooks SET name = $2, url = $3, events = $4, collections = $5, enabled = $6, updated_at = now()
			WHERE id = $1
			RETURNING id::text, name, url, events, collections, enabled, secret_prefix, created_at, updated_at`,
			w.ID, w.Name, w.URL, names(w.Events), nonNil(w.Collections), w.Enabled)
		var err error
		w, err = pgx.CollectExactlyOneRow(rows, scanWebhook)
		return err
	})
	return w, err
}

// Rotate implements webhooks.Store.
func (s *Store) Rotate(ctx context.Context, id, prefix string, sealed []byte, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		return one(ctx, tx, `UPDATE webhooks SET secret = $2, secret_prefix = $3, updated_at = now() WHERE id = $1`, id, sealed, prefix)
	})
}

// Delete implements webhooks.Store.
func (s *Store) Delete(ctx context.Context, id string, e audit.Event) error {
	return s.change(ctx, e, func(tx pgx.Tx) error {
		return one(ctx, tx, `DELETE FROM webhooks WHERE id = $1`, id)
	})
}

// Enqueue implements webhooks.Store: the delivery ID is drawn in the statement, so that it can be in
// the body it signs.
func (s *Store) Enqueue(ctx context.Context, q webhooks.Enqueue) (int, error) {
	tag, err := s.db.Exec(ctx, `
		WITH due AS (
			SELECT gen_random_uuid() AS id, w.id AS webhook_id FROM webhooks w
			WHERE CASE WHEN $4 <> '' THEN w.id::text = $4
				ELSE w.enabled AND $1 = ANY (w.events)
					AND ($2 = '' OR cardinality(w.collections) = 0 OR $2 = ANY (w.collections)) END)
		INSERT INTO webhook_deliveries (id, webhook_id, event, payload)
		SELECT id, webhook_id, $1, $3::jsonb || jsonb_build_object('id', id) FROM due`,
		string(q.Event), q.Collection, q.Payload, q.WebhookID)
	return int(tag.RowsAffected()), err
}

// Deliveries implements webhooks.Store.
func (s *Store) Deliveries(ctx context.Context, webhookID string, limit int) ([]webhooks.Delivery, error) {
	rows, _ := s.db.Query(ctx, `SELECT id::text, webhook_id::text, event, status, attempts, next_attempt_at,
			COALESCE(response_status, 0), COALESCE(duration_ms, 0), error, created_at, attempted_at, delivered_at
		FROM webhook_deliveries WHERE webhook_id = $1 ORDER BY created_at DESC, id LIMIT $2`, webhookID, limit)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (webhooks.Delivery, error) {
		var d webhooks.Delivery
		var event string
		var ms int
		var attempted, delivered *time.Time
		err := row.Scan(&d.ID, &d.WebhookID, &event, &d.Status, &d.Attempts, &d.NextAttemptAt, &d.ResponseStatus, &ms, &d.Error,
			&d.CreatedAt, &attempted, &delivered)
		d.Event, d.Duration = webhooks.Event(event), time.Duration(ms)*time.Millisecond
		if attempted != nil {
			d.AttemptedAt = *attempted
		}
		if delivered != nil {
			d.DeliveredAt = *delivered
		}
		return d, err
	})
}

// Claim implements webhooks.Store. SKIP LOCKED lets several instances take different rows at once; the
// lease keeps a row from the others while its request is out, without holding a transaction open.
func (s *Store) Claim(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]webhooks.Job, error) {
	rows, _ := s.db.Query(ctx, `
		WITH taken AS (
			SELECT d.id FROM webhook_deliveries d JOIN webhooks w ON w.id = d.webhook_id
			WHERE d.status = 'pending' AND d.next_attempt_at <= $1 AND (d.locked_until IS NULL OR d.locked_until <= $1)
				AND (w.enabled OR d.event = 'webhook.ping')
			ORDER BY d.next_attempt_at, d.id LIMIT $3 FOR UPDATE OF d SKIP LOCKED)
		UPDATE webhook_deliveries d SET attempts = d.attempts + 1, locked_until = $1 + make_interval(secs => $2)
		FROM taken, webhooks w
		WHERE d.id = taken.id AND w.id = d.webhook_id
		RETURNING d.id::text, d.webhook_id::text, d.event, d.attempts, d.payload::text, w.url, w.secret`,
		now, lease.Seconds(), limit)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (webhooks.Job, error) {
		var j webhooks.Job
		var event, body string
		err := row.Scan(&j.ID, &j.WebhookID, &event, &j.Attempts, &body, &j.URL, &j.Sealed)
		j.Event, j.Body = webhooks.Event(event), []byte(body)
		return j, err
	})
}

// Finish implements webhooks.Store.
func (s *Store) Finish(ctx context.Context, id string, r webhooks.Result) error {
	var delivered *time.Time
	next := r.Next
	if r.State == webhooks.Delivered {
		delivered = &r.At
	}
	if r.Next.IsZero() {
		next = r.At
	}
	_, err := s.db.Exec(ctx, `UPDATE webhook_deliveries SET status = $2, next_attempt_at = $3, locked_until = NULL, attempted_at = $4,
			response_status = NULLIF($5, 0), duration_ms = $6, error = $7, delivered_at = $8
		WHERE id = $1`, id, r.State, next, r.At, r.Status, r.Duration.Milliseconds(), r.Error, delivered)
	return err
}

// Prune implements webhooks.Store: only what is over is forgotten.
func (s *Store) Prune(ctx context.Context, before time.Time) (int, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM webhook_deliveries WHERE status <> 'pending' AND created_at < $1`, before)
	return int(tag.RowsAffected()), err
}

// Backlog returns how many deliveries are waiting, and for how long the oldest one has been due: a queue nothing
// empties, or a dispatcher that is late.
func (s *Store) Backlog(ctx context.Context) (waiting int, late time.Duration, err error) {
	var seconds float64
	err = s.db.QueryRow(ctx, `SELECT count(*), coalesce(greatest(extract(epoch FROM now() - min(next_attempt_at)), 0), 0)::float8
		FROM webhook_deliveries WHERE status = 'pending'`).Scan(&waiting, &seconds)
	return waiting, time.Duration(seconds * float64(time.Second)), err
}
