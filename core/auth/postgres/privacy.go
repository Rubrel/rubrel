package postgres

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/permission"
)

// Everything the site knows of a person, across the tables of every component (ADR 0101). It is in one
// place so that it can be read, and tested, whole: a table that names a person in a new column must be
// added to the export, to the erasure and to docs/PRIVACY.md. TestEveryColumnNamingAPersonIsKnown fails
// until it is.
//
// Rows name a person by the ID of their account or, for what one of their tokens did, by the token's: the
// parameter of every query is that list, the account first.

// person is an account as these queries need it.
type person struct {
	disabled, agent bool
	ids             []string
}

// findPerson reads an account and locks it, so that nothing gives it a new token meanwhile.
func findPerson(ctx context.Context, tx pgx.Tx, id string) (p person, err error) {
	var tokens []string
	err = tx.QueryRow(ctx, `SELECT u.disabled_at IS NOT NULL, u.agent, u.id::text,
			ARRAY(SELECT t.id::text FROM api_tokens t WHERE t.owner_id = u.id)
		FROM users u WHERE u.id = $1 FOR UPDATE OF u`, id).Scan(&p.disabled, &p.agent, &id, &tokens)
	p.ids = append([]string{id}, tokens...)
	return p, err
}

const (
	rowsOf = `SELECT coalesce(json_agg(x), '[]') FROM (`
	end    = `) x`
	// self is the account, from the list of its identifiers.
	self = `($1::text[])[1]::uuid`
)

// exports are the sections of an export. None holds a hash, a credential or what someone else did: a line
// of the audit log about the person, but not by them, says what happened and when, not who did it.
var exports = map[string]string{
	"account": rowsOf + `SELECT id, email, name, agent, created_at, disabled_at,
		ARRAY(SELECT r.handle FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = u.id ORDER BY r.handle) AS roles
		FROM users u WHERE id = ` + self + end,
	"invitations": rowsOf + `SELECT expires_at FROM invitations WHERE user_id = ` + self + end,
	"tokens": rowsOf + `SELECT id, kind, name, display_prefix, restrictions, created_at, expires_at, revoked_at, last_used_at,
		ARRAY(SELECT json_build_object('address', a.address, 'first_seen_at', a.first_seen_at) FROM api_token_addresses a
			WHERE a.token_id = t.id ORDER BY a.first_seen_at) AS addresses
		FROM api_tokens t WHERE owner_id = ` + self + ` ORDER BY created_at` + end,
	"passkeys":          rowsOf + `SELECT id, name, created_at, last_used_at FROM passkeys WHERE user_id = ` + self + ` ORDER BY created_at` + end,
	"authenticator_app": rowsOf + `SELECT confirmed_at AS added_at FROM totp_factors WHERE user_id = ` + self + end,
	"password":          rowsOf + `SELECT created_at AS set_at FROM passwords WHERE user_id = ` + self + end,
	"single_sign_on":    rowsOf + `SELECT issuer, subject, email, created_at, last_used_at FROM identities WHERE user_id = ` + self + ` ORDER BY created_at` + end,
	"sessions": rowsOf + `SELECT id, address, user_agent, created_at, last_seen_at, expires_at FROM sessions
		WHERE user_id = ` + self + ` ORDER BY created_at` + end,
	"tours_seen":  rowsOf + `SELECT tour, seen_at FROM help_tours_seen WHERE user_id = ` + self + ` ORDER BY seen_at` + end,
	"entry_locks": rowsOf + `SELECT entry_id, holder_name, acquired_at, heartbeat_at FROM entry_locks WHERE user_id = ` + self + end,
	"entries": rowsOf + `SELECT d.handle AS collection, e.id, e.locale, e.slug, e.created_at, e.author_id = ANY($1) AS author,
		coalesce(e.scheduled_by_id = ANY($1), false) AS scheduled FROM entries e JOIN schema_definitions d ON d.id = e.collection_id
		WHERE e.author_id = ANY($1) OR e.scheduled_by_id = ANY($1) ORDER BY e.created_at` + end,
	"revisions": rowsOf + `SELECT entry_id, number, reason, created_at FROM entry_revisions WHERE author_id = ANY($1)
		ORDER BY created_at, entry_id, number` + end,
	"schema_revisions": rowsOf + `SELECT d.handle, r.version, r.created_at FROM schema_revisions r
		JOIN schema_definitions d ON d.id = r.definition_id WHERE r.author_id = ANY($1) ORDER BY r.created_at` + end,
	"assets":          rowsOf + `SELECT id, filename, mime_type, created_at FROM assets WHERE uploaded_by = ANY($1) ORDER BY created_at` + end,
	"media_searches":  rowsOf + `SELECT id, name, created_at FROM media_searches WHERE created_by = ANY($1) ORDER BY created_at` + end,
	"entry_templates": rowsOf + `SELECT id, name, created_at FROM entry_templates WHERE created_by = ` + self + ` ORDER BY created_at` + end,
	"help_texts":      rowsOf + `SELECT key, locale, updated_at FROM help_entries WHERE updated_by = ANY($1) ORDER BY updated_at` + end,
	"imports":         rowsOf + `SELECT id, source_kind, site, created_at FROM import_runs WHERE started_by = ANY($1) ORDER BY created_at` + end,
	"modules_accepted": rowsOf + `SELECT m.key AS module, m.value->>'version' AS version, m.value->>'at' AS accepted_at
		FROM site_settings s, jsonb_each(s.value) m WHERE s.key = 'extensions' AND m.value->>'by' = ANY($1) ORDER BY m.key` + end,
	"ai_agreements": rowsOf + `SELECT provider_name, base_url, classes, given_at, given_by = ANY($1) AS given, revoked_at, revoked_by = ANY($1) AS revoked
		FROM ai_consents WHERE given_by = ANY($1) OR revoked_by = ANY($1) ORDER BY given_at` + end,
	"ai_requests": rowsOf + `SELECT task, target, provider_name, model, status, created_at, ended_at FROM ai_jobs
		WHERE requested_by = ANY($1) ORDER BY created_at` + end,
	"ai_suggestions": rowsOf + `SELECT task, target, status, created_at, requested_by = ANY($1) AS requested, decided_at, decided_by = ANY($1) AS decided
		FROM ai_suggestions WHERE requested_by = ANY($1) OR decided_by = ANY($1) ORDER BY created_at` + end,
	"actions":       rowsOf + `SELECT occurred_at, action, target, address, detail FROM audit_log WHERE actor_id = ANY($1) ORDER BY id` + end,
	"actions_about": rowsOf + `SELECT occurred_at, action FROM audit_log WHERE target = ANY($1) AND actor_id <> ALL($1) ORDER BY id` + end,
}

// PersonalData implements accounts.PrivacyStore.
func (s *Store) PersonalData(ctx context.Context, id string, e audit.Event) ([]byte, error) {
	data := map[string]json.RawMessage{}
	err := s.change(ctx, e, func(tx pgx.Tx) error {
		p, err := findPerson(ctx, tx, id)
		if err != nil {
			return err
		}
		for section, query := range exports {
			var rows json.RawMessage
			if err := tx.QueryRow(ctx, query, p.ids).Scan(&rows); err != nil {
				return fmt.Errorf("export %s: %w", section, err)
			}
			data[section] = rows
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return json.Marshal(data)
}

// statement is one step of an erasure, by what it changes.
type statement struct{ name, query string }

// pseudonyms replace the person where the row stays: the work remains the site's, and two things done by
// the same person still read as such. $1 is the list of identifiers, $2 the pseudonym.
var pseudonyms = []statement{
	{"entries", `UPDATE entries SET author_id = CASE WHEN author_id = ANY($1) THEN $2 ELSE author_id END,
		scheduled_by_id = CASE WHEN scheduled_by_id = ANY($1) THEN $2 ELSE scheduled_by_id END
		WHERE author_id = ANY($1) OR scheduled_by_id = ANY($1)`},
	{"revisions", `UPDATE entry_revisions SET author_id = $2 WHERE author_id = ANY($1)`},
	{"schema_revisions", `UPDATE schema_revisions SET author_id = $2 WHERE author_id = ANY($1)`},
	{"assets", `UPDATE assets SET uploaded_by = $2 WHERE uploaded_by = ANY($1)`},
	{"media_searches", `UPDATE media_searches SET created_by = $2 WHERE created_by = ANY($1)`},
	{"help_texts", `UPDATE help_entries SET updated_by = $2 WHERE updated_by = ANY($1)`},
	{"imports", `UPDATE import_runs SET started_by = $2 WHERE started_by = ANY($1)`},
	// Who accepted a module is inside the one document that holds the acceptances (ADR 0100).
	{"modules_accepted", `UPDATE site_settings SET value = (SELECT jsonb_object_agg(m.key,
			CASE WHEN m.value->>'by' = ANY($1) THEN m.value || jsonb_build_object('by', $2::text) ELSE m.value END) FROM jsonb_each(value) m)
		WHERE key = 'extensions' AND EXISTS (SELECT 1 FROM jsonb_each(value) m WHERE m.value->>'by' = ANY($1))`},
	// The record of an agreement to send data to an AI provider outlives who gave it (ADR 0099).
	{"ai_agreements", `UPDATE ai_consents SET given_by = CASE WHEN given_by = ANY($1) THEN $2 ELSE given_by END,
		revoked_by = CASE WHEN revoked_by = ANY($1) THEN $2 ELSE revoked_by END WHERE given_by = ANY($1) OR revoked_by = ANY($1)`},
	{"ai_requests", `UPDATE ai_jobs SET requested_by = $2, result = NULL WHERE requested_by = ANY($1)`},
	{"ai_suggestions", `UPDATE ai_suggestions SET requested_by = CASE WHEN requested_by = ANY($1) THEN $2 ELSE requested_by END,
		decided_by = CASE WHEN decided_by = ANY($1) THEN $2 ELSE decided_by END WHERE requested_by = ANY($1) OR decided_by = ANY($1)`},
	// A target or a detail may hold an identifier among other things, such as the path of a refused request.
	// Identifiers are UUIDs, so their alternation is a safe pattern. A link to a provider also keeps who the
	// person is there (ADR 0097), even once removed: it leads back to them as an email does.
	{"audit_log", `UPDATE audit_log SET
		address = CASE WHEN actor_id = ANY($1) THEN NULL ELSE address END,
		actor_id = CASE WHEN actor_id = ANY($1) THEN $2 ELSE actor_id END,
		target = regexp_replace(target, array_to_string($1, '|'), $2, 'gi'),
		detail = regexp_replace(detail::text, array_to_string($1, '|'), $2, 'gi')::jsonb
			|| CASE WHEN target = ANY($1) AND detail ? 'subject' THEN jsonb_build_object('subject', $2::text) ELSE '{}' END
		WHERE actor_id = ANY($1) OR target ~* array_to_string($1, '|') OR detail::text ~* array_to_string($1, '|')`},
}

// deletions are what goes with the account. The foreign keys delete most of it: it is deleted here to be
// counted, sessions before what opened them. Autosaves are drafts nobody else reads, and one pseudonym could not hold two of them.
var deletions = []statement{
	// What still waits for an AI provider is not sent any more, nor its answer kept.
	{"ai_requests_stopped", `UPDATE ai_jobs SET status = 'cancelled', material = '{}', ended_at = now(), locked_until = NULL
		WHERE requested_by = ANY($1) AND status IN ('queued', 'running')`},
	// A suggestion that was approved is the text of an entry or a file, and stays with it. The others are
	// what the person asked for and nobody used; none can arrive once the requests are stopped.
	{"ai_suggestions_unused", `DELETE FROM ai_suggestions WHERE requested_by = ANY($1) AND status <> 'approved'`},
	{"autosaves", `DELETE FROM entry_revisions WHERE reason = 'autosave' AND author_id = ANY($1)`},
	{"sessions", `DELETE FROM sessions WHERE user_id = ` + self},
	{"passkeys", `DELETE FROM passkeys WHERE user_id = ` + self},
	{"password", `DELETE FROM passwords WHERE user_id = ` + self},
	{"single_sign_on", `DELETE FROM identities WHERE user_id = ` + self},
	{"authenticator_app", `DELETE FROM totp_factors WHERE user_id = ` + self},
	{"tokens", `DELETE FROM api_tokens WHERE owner_id = ` + self},
	{"tours_seen", `DELETE FROM help_tours_seen WHERE user_id = ` + self},
}

const (
	allowErase = `SELECT set_config('rubrel.audit_log', 'erase', true)`
	allowPurge = `SELECT set_config('rubrel.audit_log', 'purge', true)`
	forbid     = `SELECT set_config('rubrel.audit_log', '', true)`
)

func erase(ctx context.Context, tx pgx.Tx, p person, pseudonym string) (map[string]int64, error) {
	changed := map[string]int64{}
	run := func(name, query string, args ...any) error {
		tag, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("erase from %s: %w", name, err)
		}
		changed[name] = tag.RowsAffected()
		return nil
	}
	for _, d := range deletions {
		if err := run(d.name, d.query, p.ids); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, allowErase); err != nil {
		return nil, err
	}
	for _, u := range pseudonyms {
		if err := run(u.name, u.query, p.ids, pseudonym); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, forbid); err != nil {
		return nil, err
	}
	return changed, run("account", `DELETE FROM users WHERE id = `+self, p.ids)
}

// errPreview rolls the transaction of a preview back.
var errPreview = errors.New("preview")

// PreviewErasure implements accounts.PrivacyStore. It erases for real and rolls back, so that it cannot
// disagree with what Erase does.
func (s *Store) PreviewErasure(ctx context.Context, id string) (accounts.Erasure, error) {
	var out accounts.Erasure
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		p, err := findPerson(ctx, tx, id)
		if err != nil {
			return err
		}
		if out.Changed, err = erase(ctx, tx, p, "preview"); err != nil {
			return err
		}
		return errPreview
	})
	if errors.Is(err, errPreview) {
		return out, nil
	}
	return out, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// Erase implements accounts.PrivacyStore.
func (s *Store) Erase(ctx context.Context, id string, e audit.Event) (accounts.Erasure, error) {
	out := accounts.Erasure{Pseudonym: "erased-" + strings.ToLower(rand.Text()[:16])}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		p, err := findPerson(ctx, tx, id)
		switch {
		case err != nil:
			return err
		case p.agent:
			return fmt.Errorf("%w: it is an agent's, which is nobody's", accounts.ErrNotErasable)
		case !p.disabled:
			return fmt.Errorf("%w: disable it first", accounts.ErrNotErasable)
		}
		if out.Changed, err = erase(ctx, tx, p, out.Pseudonym); err != nil {
			return err
		}
		e.Target = out.Pseudonym
		return record(ctx, tx, e)
	})
	return out, translate(err, permission.ErrNotFound, permission.ErrConflict)
}

// expired is what nothing can use any more, whatever the retention. A token's row stays, revoked or not:
// the log names it. The addresses it was used from go with its use.
var expired = []string{
	`DELETE FROM sessions WHERE expires_at <= $1`,
	`DELETE FROM webauthn_ceremonies WHERE expires_at <= $1`,
	`DELETE FROM sign_in_challenges WHERE expires_at <= $1`,
	`DELETE FROM sso_requests WHERE expires_at <= $1`,
	`DELETE FROM invitations WHERE expires_at <= $1`,
	`DELETE FROM entry_locks WHERE heartbeat_at < $1::timestamptz - interval '1 day'`,
	`DELETE FROM api_token_addresses a USING api_tokens t WHERE t.id = a.token_id AND (t.revoked_at <= $1 OR t.expires_at <= $1)`,
}

// Purge forgets what is past its retention at now, and says so in the log when a line of it went. Several
// instances may run it: what one forgot the next does not find.
func (s *Store) Purge(ctx context.Context, now time.Time, keep accounts.Retention) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, query := range expired {
			if _, err := tx.Exec(ctx, query, now); err != nil {
				return err
			}
		}
		if keep.Imports > 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM import_runs WHERE finished_at < $1`, now.Add(-keep.Imports)); err != nil {
				return err
			}
		}
		if keep.Audit <= 0 {
			return nil
		}
		return purgeLog(ctx, tx, now.Add(-keep.Audit))
	})
}

// purgeLog keeps to what the trigger lets go, by the clock of the database.
func purgeLog(ctx context.Context, tx pgx.Tx, before time.Time) error {
	if _, err := tx.Exec(ctx, allowPurge); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM audit_log WHERE occurred_at < least($1, now() - interval '30 days')`, before)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: "system"}, accounts.ActionPurge, "audit_log")
	e.Detail, _ = json.Marshal(map[string]any{"before": before.UTC().Format(time.RFC3339), "lines": tag.RowsAffected()}) // always encodes
	return record(ctx, tx, e)
}
