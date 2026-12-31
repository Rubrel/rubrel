package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/permission"
)

// known lists every column that names a person, by table. A migration that adds one makes
// TestEveryColumnNamingAPersonIsKnown fail: add it here once core/auth/postgres/privacy.go exports it and erases it,
// and docs/PRIVACY.md lists it. It cannot see inside a JSON document: site_settings holds who accepted a module.
var known = []string{
	"ai_consents.given_by", "ai_consents.revoked_by", "ai_jobs.requested_by", "ai_suggestions.decided_by", "ai_suggestions.requested_by",
	"api_token_addresses.address", "api_tokens.owner_id", "assets.uploaded_by", "audit_log.actor_id", "audit_log.address",
	"entries.author_id", "entries.scheduled_by_id", "entry_locks.holder_name", "entry_locks.user_id",
	"entry_revisions.author_id", "entry_templates.created_by", "help_entries.updated_by", "help_tours_seen.user_id", "identities.email", "identities.user_id",
	"import_runs.started_by", "invitations.user_id", "media_searches.created_by", "passkeys.user_id", "passwords.user_id",
	"recovery_codes.user_id", "schema_revisions.author_id", "sessions.address", "sessions.user_agent", "sessions.user_id",
	"sign_in_challenges.user_id", "sso_requests.user_id", "totp_factors.user_id", "user_roles.user_id", "users.email", "webauthn_ceremonies.user_id",
}

// Spec: ADR 0101: whatever names a person is exported and erased, in the tables of today and of tomorrow.
func TestEveryColumnNamingAPersonIsKnown(t *testing.T) {
	db, _ := testStore(t)
	rows, _ := db.Query(t.Context(), `SELECT table_name || '.' || column_name FROM information_schema.columns
		WHERE table_schema = current_schema() AND (column_name ~ '(^|_)(by|user|owner|author|actor|holder|editor|assignee|reviewer|person|member)(_id|_name)?$'
			OR column_name ~ '(email|address|user_agent|phone|_ip)$' OR data_type = 'inet') ORDER BY 1`)
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	ok(t, err)
	inventory, err := os.ReadFile("../../../docs/PRIVACY.md")
	ok(t, err)
	for _, column := range found {
		if !slices.Contains(known, column) {
			t.Errorf("%s names a person: export it, erase it and list it (see the comment of known)", column)
		}
		if table, _, _ := strings.Cut(column, "."); !strings.Contains(string(inventory), "`"+table+"`") {
			t.Errorf("docs/PRIVACY.md does not list the table %s", table)
		}
	}
	for _, column := range known {
		if !slices.Contains(found, column) {
			t.Errorf("%s is listed but does not exist", column)
		}
	}
}

// someone is a person who left a trace in every table that can hold one, and the one who administers them.
type someone struct {
	id, token, second, email string
}

func (p someone) traces() []string {
	return []string{p.id, p.token, p.second, p.email, "Edith", "192.0.2.77", "edith-now", "edith-before"}
}

func leaveTraces(t *testing.T, db *pgxpool.Pool, s *Store) someone {
	t.Helper()
	ctx := t.Context()
	p := someone{email: "edith@example.test"}
	var err error
	p.id, err = s.CreateUser(ctx, p.email, "Edith")
	ok(t, err)
	// The tokens have identifiers that must go too: what a token did is recorded under its own.
	for i, into := range []*string{&p.token, &p.second} {
		ok(t, db.QueryRow(ctx, `INSERT INTO api_tokens (kind, owner_id, name, display_prefix, hash, expires_at)
			VALUES ('pat', $1, 'Edith laptop', 'rbl_pat_x', $2, now() + interval '1 day') RETURNING id::text`, p.id, sessionKey(fmt.Sprint("t", i))).Scan(into))
	}
	for _, statement := range []string{
		`INSERT INTO user_roles SELECT @user, id FROM roles WHERE handle = 'editor'`,
		`INSERT INTO api_token_addresses (token_id, address) VALUES (@token, '192.0.2.77')`,
		`INSERT INTO invitations (user_id, hash, expires_at) VALUES (@user, sha256('i'), now() + interval '1 day')`,
		`INSERT INTO recovery_codes (user_id, hash) VALUES (@user, sha256('r'))`,
		`INSERT INTO passkeys (user_id, credential_id, name, credential) VALUES (@user, 'c', 'Edith phone', '{}')`,
		`INSERT INTO webauthn_ceremonies (hash, user_id, purpose, data, expires_at) VALUES (sha256('w'), @user, 'reauth', '{}', now())`,
		`INSERT INTO totp_factors (user_id, secret, confirmed_at) VALUES (@user, 'sealed', now())`,
		`INSERT INTO passwords (user_id, hash) VALUES (@user, '$argon2id$x')`,
		`INSERT INTO identities (user_id, issuer, subject, email) VALUES (@user, 'https://id.example.test', 'edith-now', 'edith@example.test')`,
		`INSERT INTO sso_requests (hash, user_id, nonce, verifier, expires_at) VALUES (sha256('o'), @user, 'n', 'v', now())`,
		`INSERT INTO sign_in_challenges (hash, user_id, token_id, expires_at) VALUES (sha256('q'), @user, @token, now())`,
		`INSERT INTO sessions (hash, token_id, user_id, address, user_agent, created_at, last_seen_at, expires_at, reauthenticated_at)
			VALUES (sha256('s'), @token, @user, '192.0.2.77', 'browser', now(), now(), now() + interval '1 hour', now())`,
		`INSERT INTO help_tours_seen (user_id, tour) VALUES (@user, 'first')`,
		`INSERT INTO schema_definitions (kind, handle, name, current_version) VALUES ('collection', 'notes', 'Notes', 1)`,
		`INSERT INTO schema_revisions (definition_id, version, schema, author_kind, author_id) SELECT id, 1, '{}', 'user', @user FROM schema_definitions`,
		`INSERT INTO entries (collection_id, schema_version, slug, locale, data, author_id, scheduled_by_kind, scheduled_by_id)
			SELECT id, 1, 'mine', 'en', '{}', @user, 'token', @token FROM schema_definitions`,
		`INSERT INTO entry_revisions (entry_id, number, schema_version, slug, locale, data, reason, author_kind, author_id)
			SELECT id, 1, 1, 'mine', 'en', '{}', 'create', 'user', @user FROM entries`,
		// Two autosaves by two tokens: one pseudonym cannot hold both.
		`INSERT INTO entry_revisions (entry_id, number, schema_version, slug, locale, data, reason, author_kind, author_id)
			SELECT e.id, n.number, 1, 'mine', 'en', '{}', 'autosave', 'token', n.author FROM entries e, (VALUES (2, @token), (3, @second)) n (number, author)`,
		`INSERT INTO entry_locks (entry_id, user_id, tab, holder_name) SELECT id, @user, 'tab', 'Edith' FROM entries`,
		`INSERT INTO entry_templates (collection_id, name, data, created_by) SELECT id, 'Letter', '{}', @user FROM schema_definitions`,
		`INSERT INTO assets (filename, mime_type, size, sha256, storage_key, uploaded_by) VALUES ('a.png', 'image/png', 1, 'x', 'x', @token)`,
		`INSERT INTO media_searches (name, filter, created_by) VALUES ('Mine', '{}', @user)`,
		`INSERT INTO help_entries (key, locale, updated_by) VALUES ('media', 'en', @user)`,
		`INSERT INTO import_runs (source_kind, site, dry_run, started_by) VALUES ('wxr', 'example.test', true, @user)`,
		`INSERT INTO site_settings (key, value) VALUES ('extensions', jsonb_build_object(
			'hello', jsonb_build_object('version', '1.0.0', 'by', @user, 'at', now()), 'other', '{"version": "2.0.0", "by": "tester"}'::jsonb))`,
		`INSERT INTO ai_consents (provider_name, kind, base_url, classes, given_by, revoked_by, revoked_at) VALUES
			('Mistral', 'openai', 'https://ai.example.test', '{text}', @user, 'tester', now()), ('Mistral', 'openai', 'https://ai.example.test', '{text}', 'tester', @user, now())`,
		`INSERT INTO ai_jobs (task, target, provider_name, model, status, material, requested_by) VALUES
			('entry.title', 'entries/notes/1', 'Mistral', 'small', 'running', '{"text": "a draft"}', @user), ('entry.title', 'entries/notes/2', 'Mistral', 'small', 'done', '{}', @user)`,
		`INSERT INTO ai_suggestions (task, target, provider_name, model, before, after, status, requested_by, decided_by) VALUES
			('entry.title', 'entries/notes/1', 'Mistral', 'small', '{"title": "Old"}', '{"title": "New"}', 'approved', @user, 'tester'),
			('entry.title', 'entries/notes/2', 'Mistral', 'small', '{}', '{}', 'rejected', 'tester', @user),
			('entry.title', 'entries/notes/3', 'Mistral', 'small', '{}', '{}', 'pending', 'tester', ''),
			('entry.title', 'entries/notes/4', 'Mistral', 'small', '{}', '{}', 'pending', @user, ''),
			('entry.title', 'entries/notes/5', 'Mistral', 'small', '{}', '{}', 'rejected', @user, @user)`,
		`INSERT INTO audit_log (actor_kind, actor_id, action, target, address, detail) VALUES
			('user', @user, 'entries.create', 'notes/1', '192.0.2.77', '{"ai": false}'),
			('token', @second, 'accounts.tokenRefused', 'GET /api/v1/admin/users/' || upper(@user), '192.0.2.77', '{}'),
			('user', @user, 'accounts.ssoLink', @user, '192.0.2.77', '{"issuer": "https://id.example.test", "subject": "edith-before"}'),
			('user', @user, 'accounts.ssoLink', @user, '192.0.2.77', '{"issuer": "https://id.example.test", "subject": "edith-now"}'),
			('user', 'other', 'accounts.ssoLink', 'other', '192.0.2.9', '{"issuer": "https://id.example.test", "subject": "someone else"}'),
			('user', 'tester', 'accounts.disable', @user, '192.0.2.5', '{}'),
			('user', 'tester', 'tokens.revoke', @token, '192.0.2.5', jsonb_build_object('owner', @user))`,
	} {
		_, err := db.Exec(ctx, strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(statement, // identifiers made above
			"@user", "'"+p.id+"'"), "@token", "'"+p.token+"'"), "@second", "'"+p.second+"'"))
		if err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	return p
}

// holding returns the tables where a text is found, whatever the column.
func holding(t *testing.T, db *pgxpool.Pool, text string) (found []string) {
	t.Helper()
	rows, _ := db.Query(t.Context(), `SELECT tablename FROM pg_tables WHERE schemaname = current_schema() ORDER BY 1`)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	ok(t, err)
	for _, table := range tables {
		var n int
		ok(t, db.QueryRow(t.Context(), `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()+` x
			WHERE strpos(lower(x::text), lower($1)) > 0`, text).Scan(&n))
		if n > 0 {
			found = append(found, table)
		}
	}
	return found
}

// Spec: ADR 0101 (GDPR, Vision-and-functional.md): nothing the database holds leads back to an erased
// person, what they wrote stays under one pseudonym, and the log still says what was done.
func TestErasingAPersonLeavesNoTrace(t *testing.T) {
	db, s := testStore(t)
	ctx := t.Context()
	p := leaveTraces(t, db, s)
	before := holding(t, db, p.id)
	lines := count(t, db, `SELECT count(*) FROM audit_log`)

	if _, err := s.Erase(ctx, p.id, event(t, accounts.ActionErase)); !errors.Is(err, accounts.ErrNotErasable) {
		t.Fatalf("Erase() of an account in use = %v", err)
	}
	preview, err := s.PreviewErasure(ctx, p.id)
	ok(t, err)
	if after := holding(t, db, p.id); !slices.Equal(before, after) || preview.Pseudonym != "" {
		t.Fatalf("a preview changed something: %v, then %v", before, after)
	}
	exec(t, db, `UPDATE users SET disabled_at = now()`)
	e, err := s.Erase(ctx, p.id, event(t, accounts.ActionErase))
	ok(t, err)
	if fmt.Sprint(e.Changed) != fmt.Sprint(preview.Changed) {
		t.Errorf("Erase() changed %v, the preview said %v", e.Changed, preview.Changed)
	}
	for _, table := range []string{"account", "tokens", "authenticator_app", "password", "single_sign_on", "autosaves", "entries", "revisions", "assets", "audit_log"} {
		if e.Changed[table] == 0 {
			t.Errorf("nothing changed in %s: %v", table, e.Changed)
		}
	}
	for _, trace := range p.traces() {
		if found := holding(t, db, trace); len(found) != 0 {
			t.Errorf("%q is still in %v", trace, found)
		}
	}
	checkPseudonym(t, db, e.Pseudonym)
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE host(address) = '192.0.2.5'`); n != 2 {
		t.Errorf("%d lines keep the address of who administered the account, want 2", n)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log`); n != lines+1 {
		t.Errorf("%d lines in the log, want the %d of before and the erasure", n, lines)
	}
	if _, err := s.Erase(ctx, p.id, event(t, accounts.ActionErase)); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Erase() twice = %v", err)
	}
}

func checkPseudonym(t *testing.T, db *pgxpool.Pool, pseudonym string) {
	t.Helper()
	if want := []string{"ai_consents", "ai_jobs", "ai_suggestions", "assets", "audit_log", "entries", "entry_revisions", "help_entries", "import_runs", "media_searches", "schema_revisions", "site_settings"}; !slices.Equal(holding(t, db, pseudonym), want) {
		t.Errorf("the pseudonym is in %v, want %v", holding(t, db, pseudonym), want)
	}
	if n := count(t, db, `SELECT count(*) FROM site_settings WHERE value->'other' = '{"version": "2.0.0", "by": "tester"}'
		AND value->'hello'->>'version' = '1.0.0'`); n != 1 {
		t.Error("the erasure changed more of the accepted modules than who accepted one")
	}
	if n := count(t, db, `SELECT count(*) FROM ai_consents WHERE concat_ws(' ', given_by, revoked_by) IN ($1 || ' tester', 'tester ' || $1)`, pseudonym); n != 2 {
		t.Errorf("%d agreements name the pseudonym next to who else acted, want 2", n)
	}
	if n := count(t, db, `SELECT count(*) FROM ai_jobs WHERE status IN ('queued', 'running') OR material <> '{}'`); n != 0 {
		t.Errorf("%d AI requests of an erased person are still under way", n)
	}
	// What was approved keeps its text and who else acted, what nobody used is gone, and what others asked stays.
	if n := count(t, db, `SELECT count(*) FROM ai_suggestions WHERE (target, requested_by, decided_by, after->>'title') IN (('entries/notes/1', $1, 'tester', 'New'))
		OR (target, requested_by, decided_by) IN (('entries/notes/2', 'tester', $1), ('entries/notes/3', 'tester', ''))`, pseudonym); n != 3 || count(t, db, `SELECT count(*) FROM ai_suggestions`) != 3 {
		t.Errorf("%d suggestions are as they should be, want 3 and no other", n)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action = 'accounts.ssoLink' AND starts_with(detail->>'subject', 'erased-')`); n != 2 {
		t.Errorf("%d links to a provider say the pseudonym for the subject, want 2", n)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE detail->>'subject' = 'someone else'`); n != 1 {
		t.Error("the erasure changed the link of someone else")
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action = 'privacy.erase' AND starts_with(target, 'erased-')`); n != 1 {
		t.Errorf("%d lines of the erasure name the pseudonym, want 1", n)
	}
}

func exec(t *testing.T, db *pgxpool.Pool, statement string, args ...any) {
	t.Helper()
	_, err := db.Exec(t.Context(), statement, args...)
	ok(t, err)
}

func count(t *testing.T, db *pgxpool.Pool, query string, args ...any) (n int) {
	t.Helper()
	ok(t, db.QueryRow(t.Context(), query, args...).Scan(&n))
	return n
}

// Spec: ADR 0101: an export holds every kind of trace, no secret, and nothing of what others did.
func TestAnExportIsWholeAndHoldsNoSecret(t *testing.T) {
	db, s := testStore(t)
	p := leaveTraces(t, db, s)
	raw, err := s.PersonalData(t.Context(), p.id, event(t, accounts.ActionExport))
	ok(t, err)
	var data map[string][]map[string]any
	ok(t, json.Unmarshal(raw, &data))
	for section := range exports {
		if len(data[section]) == 0 {
			t.Errorf("the export has nothing in %s", section)
		}
	}
	if len(data["actions"]) != 4 || len(data["actions_about"]) != 2 || len(data["revisions"]) != 3 || len(data["tokens"]) != 2 {
		t.Errorf("export = %s", raw)
	}
	for _, secret := range []string{"hash", "credential", "secret", "sealed", "argon2id", "tester", "192.0.2.5\""} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the export holds %q: %s", secret, raw)
		}
	}
	if countEvents(t, db, accounts.ActionExport) != 1 {
		t.Error("an export leaves no line")
	}
	if _, err := s.PersonalData(t.Context(), "nope", event(t, accounts.ActionExport)); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("export of nobody = %v", err)
	}
}

func TestAnAgentIsNotErased(t *testing.T) {
	db, s := testStore(t)
	id := newUser(t, s, "agent-x@agents.invalid")
	exec(t, db, `UPDATE users SET agent = true, disabled_at = now()`)
	if _, err := s.Erase(t.Context(), id, event(t, accounts.ActionErase)); !errors.Is(err, accounts.ErrNotErasable) {
		t.Errorf("Erase() of an agent = %v", err)
	}
	if _, err := s.PreviewErasure(t.Context(), "nope"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("PreviewErasure() of nobody = %v", err)
	}
}

// Spec: ADR 0101: retention forgets what is old and nothing else, and the log says so.
func TestPurge(t *testing.T) {
	db, s := testStore(t)
	ctx := t.Context()
	p := leaveTraces(t, db, s)
	for _, age := range []string{"400 days", "31 days", "10 days"} {
		exec(t, db, `INSERT INTO audit_log (actor_kind, actor_id, action, occurred_at) VALUES ('user', 'old', 'x', now() - $1::interval)`, age)
	}
	exec(t, db, `UPDATE import_runs SET finished_at = now() - interval '20 days'`)
	old := `SELECT count(*) FROM audit_log WHERE actor_id = 'old'`
	for _, step := range []struct {
		keep          accounts.Retention
		lines, purges int
	}{
		{accounts.Retention{}, 3, 0},
		{accounts.Retention{Audit: 365 * 24 * time.Hour, Imports: 30 * 24 * time.Hour}, 2, 1},
		{accounts.Retention{Audit: 365 * 24 * time.Hour}, 2, 1}, // nothing left to forget, nothing to say
		{accounts.Retention{Audit: time.Hour}, 1, 2},            // never under 30 days, whatever is asked
	} {
		ok(t, s.Purge(ctx, time.Now(), step.keep))
		if n := count(t, db, old); n != step.lines || countEvents(t, db, accounts.ActionPurge) != step.purges {
			t.Errorf("%+v: %d lines left and %d purges, want %d and %d", step.keep, n, countEvents(t, db, accounts.ActionPurge), step.lines, step.purges)
		}
	}
	if count(t, db, `SELECT count(*) FROM import_runs`) != 1 || count(t, db, `SELECT count(*) FROM sessions`) != 1 {
		t.Error("something still in its time was forgotten")
	}
	ok(t, s.Purge(ctx, time.Now().Add(48*time.Hour), accounts.Retention{Imports: 21 * 24 * time.Hour}))
	for _, table := range []string{"import_runs", "sessions", "invitations", "webauthn_ceremonies", "sign_in_challenges", "sso_requests", "api_token_addresses", "entry_locks"} {
		if n := count(t, db, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%d rows of %s are left once expired", n, table)
		}
	}
	if len(holding(t, db, p.token)) == 0 {
		t.Error("an expired token is forgotten, though the log names it")
	}
}

// Spec: ADR 0013, ADR 0101: the log is append-only for whoever does not announce an erasure or a purge, and an
// erasure cannot rewrite what happened.
func TestTheLogStaysAppendOnly(t *testing.T) {
	db, s := testStore(t)
	ok(t, s.Record(t.Context(), event(t, "x")))
	exec(t, db, `INSERT INTO audit_log (actor_kind, actor_id, action, occurred_at) VALUES ('user', 'old', 'x', now() - interval '1 year')`)
	for mode, statements := range map[string][]string{
		"":      {`UPDATE audit_log SET actor_id = 'y'`, `DELETE FROM audit_log`, `TRUNCATE audit_log`},
		"erase": {`UPDATE audit_log SET action = 'y'`, `UPDATE audit_log SET occurred_at = now()`, `DELETE FROM audit_log`, `TRUNCATE audit_log`},
		"purge": {`UPDATE audit_log SET actor_id = 'y'`, `DELETE FROM audit_log WHERE actor_id = 'tester'`, `TRUNCATE audit_log`},
	} {
		for _, statement := range statements {
			err := pgx.BeginFunc(t.Context(), db, func(tx pgx.Tx) error {
				if _, err := tx.Exec(t.Context(), `SELECT set_config('rubrel.audit_log', $1, true)`, mode); err != nil {
					return err
				}
				_, err := tx.Exec(t.Context(), statement)
				return err
			})
			if err == nil || !strings.Contains(err.Error(), "append-only") {
				t.Errorf("%q: %s = %v", mode, statement, err)
			}
		}
	}
}

// Spec: ADR 0101: an erasure that fails half way erases nothing.
func TestPrivacyFailuresAreReported(t *testing.T) {
	db, s := testStore(t)
	p := leaveTraces(t, db, s)
	exec(t, db, `UPDATE users SET disabled_at = now()`)
	calls := map[string]func() error{
		"PersonalData":   func() error { _, err := s.PersonalData(context.Background(), p.id, audit.Event{Actor: by}); return err },
		"PreviewErasure": func() error { _, err := s.PreviewErasure(context.Background(), p.id); return err },
		"Erase":          func() error { _, err := s.Erase(context.Background(), p.id, audit.Event{Actor: by}); return err },
		"Purge": func() error {
			return s.Purge(context.Background(), time.Now(), accounts.Retention{Audit: time.Hour, Imports: time.Hour})
		},
	}
	fail := func(why string, names ...string) {
		t.Helper()
		for _, name := range names {
			if calls[name]() == nil {
				t.Errorf("%s: %s succeeded", why, name)
			}
		}
	}
	for _, table := range []string{"help_entries", "help_tours_seen"} {
		exec(t, db, `ALTER TABLE `+table+` RENAME TO away`)
		fail("without "+table, "PersonalData", "PreviewErasure", "Erase")
		exec(t, db, `ALTER TABLE away RENAME TO `+table)
	}
	if n := count(t, db, `SELECT count(*) FROM users`); n != 1 {
		t.Fatal("a failed erasure deleted the account")
	}
	exec(t, db, `ALTER TABLE import_runs RENAME TO away`)
	fail("without import_runs", "Purge")
	exec(t, db, `ALTER TABLE invitations RENAME TO away_too`)
	fail("without invitations", "Purge")
	db.Close()
	fail("closed", "PersonalData", "PreviewErasure", "Erase", "Purge")
}
