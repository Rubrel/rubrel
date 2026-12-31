package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/permission"
)

var _ ai.JobStore = (*Store)(nil)

const (
	readSettings   = `SELECT data, version FROM ai_settings`
	insertSettings = `INSERT INTO ai_settings (data, version) VALUES ($1, 1) ON CONFLICT DO NOTHING`
	updateSettings = `UPDATE ai_settings SET data = $1, version = version + 1, updated_at = now() WHERE version = $2`

	// enqueue does nothing when the same job is under way; findOpen then gives it.
	enqueue = `INSERT INTO ai_jobs (task, target, provider_id, provider_name, model, material, requested_by, base)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (task, target) WHERE status IN ('queued', 'running') DO NOTHING RETURNING id::text`
	findOpen = `SELECT id::text FROM ai_jobs WHERE task = $1 AND target = $2 AND status IN ('queued', 'running')`

	giveUp = `UPDATE ai_jobs SET status = 'failed', material = '{}', ended_at = $1, locked_until = NULL,
			reason = 'The server stopped while the job was running. Ask again.'
		WHERE status = 'running' AND locked_until < $1`
	claim = `WITH due AS (
			SELECT id FROM ai_jobs WHERE status = 'queued' AND next_attempt_at <= $1
			ORDER BY next_attempt_at, id LIMIT $3 FOR UPDATE SKIP LOCKED)
		UPDATE ai_jobs j SET status = 'running', attempts = attempts + 1, reason = '', locked_until = $1 + make_interval(secs => $2)
		FROM due WHERE j.id = due.id
		RETURNING j.id::text, task, target, COALESCE(provider_id::text, ''), provider_name, model, status, material, result, reason,
			requested_by, attempts, created_at, ended_at`
	listJobs = `SELECT id::text, task, target, COALESCE(provider_id::text, ''), provider_name, model, status, '{}'::jsonb, NULL::jsonb, reason,
			requested_by, attempts, created_at, ended_at
		FROM ai_jobs ORDER BY created_at DESC, id LIMIT $1`

	retryJob = `UPDATE ai_jobs SET status = 'queued', next_attempt_at = $2, reason = $3, locked_until = NULL WHERE id = $1 AND status = 'running'`
	endJob   = `WITH ended AS (UPDATE ai_jobs SET status = $2, result = $3, reason = $4, material = '{}', ended_at = now(), locked_until = NULL
			WHERE id = $1 AND status = 'running' RETURNING *),
		old AS (UPDATE ai_suggestions s SET status = 'superseded', decided_at = now() FROM ended e
			WHERE s.task = e.task AND s.target = e.target AND s.status = 'pending' AND e.status = 'done' RETURNING s.id)
		SELECT count(*) FROM ended, (SELECT count(*) FROM old) o`
	suggest = `INSERT INTO ai_suggestions (job_id, task, target, provider_name, model, before, after, requested_by)
		SELECT id, task, target, provider_name, model, base, result, requested_by FROM ai_jobs WHERE id = $1 AND status = 'done'`
	cancelJob = `UPDATE ai_jobs SET status = 'cancelled', material = '{}', ended_at = now(), locked_until = NULL WHERE id = $1 AND status IN ('queued', 'running')`
	// cancelStray cancels the jobs of a provider that has no consent any more.
	cancelStray = `UPDATE ai_jobs j SET status = 'cancelled', material = '{}', ended_at = now(), locked_until = NULL,
			reason = 'The agreement with the provider ended.'
		WHERE j.provider_id = $1 AND j.status IN ('queued', 'running')
			AND NOT EXISTS (SELECT 1 FROM ai_consents c WHERE c.provider_id = $1 AND c.revoked_at IS NULL)`
	pruneJobs        = `DELETE FROM ai_jobs WHERE ended_at < $1`
	pruneSuggestions = `DELETE FROM ai_suggestions WHERE status <> 'approved' AND created_at < $1`
	// What was suggested for an entry or a file goes with it: it holds its text.
	pruneOrphans = `DELETE FROM ai_suggestions s WHERE
		(target LIKE 'entries/%' AND NOT EXISTS (SELECT FROM entries e WHERE e.id::text = split_part(s.target, '/', 3))) OR
		(target LIKE 'assets/%' AND NOT EXISTS (SELECT FROM assets a WHERE a.id::text = split_part(s.target, '/', 2)))`

	// jobsAbout is the latest job of each task, when it did not end well.
	jobsAbout = `SELECT * FROM (SELECT DISTINCT ON (task) id::text, task, target, COALESCE(provider_id::text, ''), provider_name, model, status,
				'{}'::jsonb, NULL::jsonb, reason, requested_by, attempts, created_at, ended_at
			FROM ai_jobs WHERE target = $1 ORDER BY task, created_at DESC) latest
		WHERE status IN ('queued', 'running', 'failed')`
	suggestionsAbout = `SELECT id::text, task, target, provider_name, model, before, after, status, requested_by, decided_by, created_at, decided_at
		FROM ai_suggestions WHERE target = $1 AND status IN ('pending', 'approved') ORDER BY created_at DESC LIMIT 50`
	oneSuggestion = `SELECT id::text, task, target, provider_name, model, before, after, status, requested_by, decided_by, created_at, decided_at
		FROM ai_suggestions WHERE id = $1`
	decide = `UPDATE ai_suggestions SET status = $2, decided_by = $3, decided_at = now() WHERE id = $1 AND status = 'pending'`

	// oneReservation makes reservations take turns until the end of the transaction, so that two of them
	// never both see the last tokens of the month. The number is this lock's own.
	oneReservation = `SELECT pg_advisory_xact_lock(7290098)`
	stillRunning   = `SELECT count(*) FROM ai_jobs WHERE id = $1 AND status = 'running'`
	usedSince      = `SELECT COALESCE(sum(input_tokens + output_tokens), 0)::bigint, COALESCE(sum(cost_micros), 0)::bigint,
			COALESCE(sum(input_tokens + output_tokens) FILTER (WHERE task = $2), 0)::bigint, COALESCE(sum(cost_micros) FILTER (WHERE task = $2), 0)::bigint
		FROM ai_calls WHERE called_at >= $1`
	insertCall = `INSERT INTO ai_calls (id, job_id, task, target, provider_name, model, input_tokens, output_tokens, cost_micros)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	settleCall = `UPDATE ai_calls SET state = $2, model = COALESCE(NULLIF($3, ''), model), input_tokens = $4, output_tokens = $5, cost_micros = $6 WHERE id = $1`
	// whoAsked holds the job until the audit line is written: an erasure of the person comes before, and gave their
	// pseudonym, or after, and finds the line (ADR 0101).
	whoAsked = `SELECT j.requested_by FROM ai_jobs j JOIN ai_calls c ON c.job_id = j.id WHERE c.id = $1 FOR SHARE OF j`
	dropCall = `DELETE FROM ai_calls WHERE id = $1`
	useSince = `SELECT task, count(*)::int, sum(input_tokens)::bigint, sum(output_tokens)::bigint, sum(cost_micros)::bigint
		FROM ai_calls WHERE called_at >= $1 GROUP BY task ORDER BY task`
)

// Settings implements ai.Store.
func (s *Store) Settings(ctx context.Context) (raw json.RawMessage, version int, err error) {
	err = s.db.QueryRow(ctx, readSettings).Scan(&raw, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, nil
	}
	return raw, version, err
}

// SaveSettings implements ai.Store.
func (s *Store) SaveSettings(ctx context.Context, raw json.RawMessage, version int, e audit.Event) error {
	save := step{sql: updateSettings, args: []any{raw, version}, missing: permission.ErrConflict}
	if version == 0 {
		save.sql, save.args = insertSettings, []any{raw}
	}
	return s.change(ctx, e, save)
}

// Enqueue implements ai.JobStore.
func (s *Store) Enqueue(ctx context.Context, j ai.Job) (id string, err error) {
	material, err := json.Marshal(j.Material)
	if err != nil {
		return "", err
	}
	err = s.db.QueryRow(ctx, enqueue, j.Task, j.Target, j.Provider, j.ProviderName, j.Model, material, j.By, orEmpty(j.Base)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = s.db.QueryRow(ctx, findOpen, j.Task, j.Target).Scan(&id)
	}
	return id, translate(err)
}

// orEmpty is an object for a task that replaces nothing.
func orEmpty(raw json.RawMessage) json.RawMessage {
	if raw == nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func scanJob(row pgx.CollectableRow) (ai.Job, error) {
	var j ai.Job
	var material []byte
	err := row.Scan(&j.ID, &j.Task, &j.Target, &j.Provider, &j.ProviderName, &j.Model, &j.Status, &material, &j.Result, &j.Reason,
		&j.By, &j.Attempts, &j.Created, &j.Ended)
	return j, errors.Join(err, json.Unmarshal(material, &j.Material))
}

// Claim implements ai.JobStore. SKIP LOCKED lets several instances take different jobs at once.
func (s *Store) Claim(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]ai.Job, error) {
	if _, err := s.db.Exec(ctx, giveUp, now); err != nil {
		return nil, err
	}
	rows, _ := s.db.Query(ctx, claim, now, lease.Seconds(), limit)
	return pgx.CollectRows(rows, scanJob)
}

// Reserve implements ai.JobStore.
func (s *Store) Reserve(ctx context.Context, c ai.Call, since time.Time, site, task ai.Limit) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, oneReservation); err != nil {
			return err
		}
		var running int
		if err := tx.QueryRow(ctx, stillRunning, c.JobID).Scan(&running); err != nil {
			return err
		}
		if running == 0 {
			return ai.ErrStopped
		}
		var all, own ai.Totals
		if err := tx.QueryRow(ctx, usedSince, since, c.Task).Scan(&all.Tokens, &all.Micros, &own.Tokens, &own.Micros); err != nil {
			return err
		}
		asked := ai.Totals{Tokens: int64(c.Usage.Input + c.Usage.Output), Micros: c.Micros}
		if !site.Allows(all, asked) || !task.Allows(own, asked) {
			return ai.ErrBudget
		}
		_, err := tx.Exec(ctx, insertCall, c.ID, c.JobID, c.Task, c.Target, c.ProviderName, c.Model, c.Usage.Input, c.Usage.Output, c.Micros)
		return err
	})
}

// Settle implements ai.JobStore.
func (s *Store) Settle(ctx context.Context, id string, o ai.Outcome, e audit.Event) error {
	return translate(pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, settleCall, id, o.State, o.Model, o.Usage.Input, o.Usage.Output, o.Micros)
		if err == nil && tag.RowsAffected() == 0 {
			err = permission.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, whoAsked, id).Scan(&e.Actor.ID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return record(ctx, tx, e)
	}))
}

func (s *Store) exec(ctx context.Context, sql string, args ...any) error {
	_, err := s.db.Exec(ctx, sql, args...)
	return err
}

// Release implements ai.JobStore.
func (s *Store) Release(ctx context.Context, id string) error { return s.exec(ctx, dropCall, id) }

// Retry implements ai.JobStore.
func (s *Store) Retry(ctx context.Context, id string, at time.Time, reason string) error {
	return s.exec(ctx, retryJob, id, at, reason)
}

// End implements ai.JobStore.
func (s *Store) End(ctx context.Context, id, status string, result json.RawMessage, reason string) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var ended int
		err := tx.QueryRow(ctx, endJob, id, status, result, reason).Scan(&ended)
		if err == nil && ended > 0 && status == ai.Done {
			_, err = tx.Exec(ctx, suggest, id)
		}
		return err
	})
}

func scanSuggestion(row pgx.CollectableRow) (ai.Suggestion, error) {
	var g ai.Suggestion
	err := row.Scan(&g.ID, &g.Task, &g.Target, &g.ProviderName, &g.Model, &g.Before, &g.After, &g.Status, &g.By, &g.DecidedBy, &g.Created, &g.Decided)
	return g, err
}

// About implements ai.JobStore.
func (s *Store) About(ctx context.Context, target string) ([]ai.Job, []ai.Suggestion, error) {
	rows, _ := s.db.Query(ctx, jobsAbout, target)
	jobs, err := pgx.CollectRows(rows, scanJob)
	if err != nil {
		return nil, nil, err
	}
	rows, _ = s.db.Query(ctx, suggestionsAbout, target)
	suggestions, err := pgx.CollectRows(rows, scanSuggestion)
	return jobs, suggestions, err
}

// Suggestion implements ai.JobStore.
func (s *Store) Suggestion(ctx context.Context, id string) (ai.Suggestion, error) {
	rows, _ := s.db.Query(ctx, oneSuggestion, id)
	g, err := pgx.CollectExactlyOneRow(rows, scanSuggestion)
	return g, translate(err)
}

// Decide implements ai.JobStore. The person is the one the audit line names.
func (s *Store) Decide(ctx context.Context, id, status string, e audit.Event) error {
	return s.change(ctx, e, step{sql: decide, args: []any{id, status, e.Actor.ID}, missing: permission.ErrConflict})
}

// Cancel implements ai.JobStore.
func (s *Store) Cancel(ctx context.Context, id string, e audit.Event) error {
	return s.change(ctx, e, step{sql: cancelJob, args: []any{id}, missing: permission.ErrConflict})
}

// Jobs implements ai.JobStore.
func (s *Store) Jobs(ctx context.Context, limit int) ([]ai.Job, error) {
	rows, _ := s.db.Query(ctx, listJobs, limit)
	return pgx.CollectRows(rows, scanJob)
}

// Use implements ai.JobStore.
func (s *Store) Use(ctx context.Context, since time.Time) ([]ai.TaskUse, error) {
	rows, _ := s.db.Query(ctx, useSince, since)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ai.TaskUse])
}

// Prune implements ai.JobStore.
func (s *Store) Prune(ctx context.Context, before time.Time) error {
	return errors.Join(s.exec(ctx, pruneJobs, before), s.exec(ctx, pruneSuggestions, before), s.exec(ctx, pruneOrphans))
}
