package database

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/database/databasetest"
)

func TestLoadMigrationsPairsUpAndDown(t *testing.T) {
	all, err := loadMigrations(migrationFiles)
	if err != nil || len(all) == 0 {
		t.Fatalf("loadMigrations() = %v, %v; want at least one migration", all, err)
	}
	for _, m := range all {
		if strings.TrimSpace(m.up) == "" || strings.TrimSpace(m.down) == "" {
			t.Fatalf("migration %s has an empty script", m.name)
		}
	}
}

// The content migration keeps the name it was first applied under, so existing histories still match.
func TestLoadMigrationsKeepsHistoryNames(t *testing.T) {
	all, err := loadMigrations(migrationFiles)
	if err != nil || all[0].name != "0001_content" {
		t.Fatalf("first migration = %+v, %v; want 0001_content", all[0], err)
	}
}

func TestLoadMigrationsRequiresADownScript(t *testing.T) {
	files := fstest.MapFS{"migrations/0001_x.up.sql": {Data: []byte("SELECT 1")}}
	if _, err := loadMigrations(files); err == nil || !strings.Contains(err.Error(), "no down script") {
		t.Fatalf("loadMigrations() error = %v, want a missing down script error", err)
	}
	if err := migrateUp(t.Context(), nil, files); err == nil {
		t.Fatal("migrateUp() with an invalid migration set = nil, want an error")
	}
}

func count(t *testing.T, db *pgxpool.Pool, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const (
	countTables  = `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename <> 'rubrel_migrations'`
	countApplied = `SELECT count(*) FROM rubrel_migrations`
)

// Every migration is reversible (docs/specs/Harness.md, "Migrations"): down leaves only the history
// table, empty, and up rebuilds the schema; running either twice is a no-op.
func TestMigrationsRoundTrip(t *testing.T) {
	db := databasetest.Open(t)
	ctx := t.Context()
	for range 2 {
		if err := Migrate(ctx, db); err != nil {
			t.Fatalf("Migrate() = %v", err)
		}
	}
	if count(t, db, countTables) == 0 {
		t.Fatal("no table after Migrate")
	}
	for range 2 {
		if err := MigrateDown(ctx, db); err != nil {
			t.Fatalf("MigrateDown() = %v", err)
		}
	}
	if n, m := count(t, db, countApplied), count(t, db, countTables); n != 0 || m != 0 {
		t.Fatalf("after MigrateDown: %d migrations recorded, %d tables left; want 0 and 0", n, m)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate() after MigrateDown = %v", err)
	}
}

// A failing script rolls the whole batch back: either every migration lands, or none.
func TestFailingMigrationRollsTheBatchBack(t *testing.T) {
	db := databasetest.Open(t)
	files := fstest.MapFS{
		"migrations/0001_a.up.sql":   {Data: []byte("CREATE TABLE a (id int)")},
		"migrations/0001_a.down.sql": {Data: []byte("DROP TABLE missing")},
		"migrations/0002_b.up.sql":   {Data: []byte("CREATE TABLE")},
		"migrations/0002_b.down.sql": {Data: []byte("SELECT 1")},
	}
	if err := migrateUp(t.Context(), db, files); err == nil || !strings.Contains(err.Error(), "migration 0002_b") {
		t.Fatalf("migrateUp() = %v, want the error of 0002_b", err)
	}
	if n := count(t, db, countTables); n != 0 {
		t.Fatalf("%d tables after a failed batch, want 0", n)
	}
	delete(files, "migrations/0002_b.up.sql")
	delete(files, "migrations/0002_b.down.sql")
	if err := migrateUp(t.Context(), db, files); err != nil {
		t.Fatal(err)
	}
	if err := migrateDown(t.Context(), db, files); err == nil || !strings.Contains(err.Error(), "migration 0001_a") {
		t.Fatalf("migrateDown() = %v, want the error of 0001_a", err)
	}
	if n := count(t, db, countApplied); n != 1 {
		t.Fatalf("%d migrations recorded after a failed revert, want 1", n)
	}
}

// A database failure is reported, never hidden.
func TestMigrateReportsDatabaseFailures(t *testing.T) {
	db := databasetest.Open(t)
	db.Close()
	if err := Migrate(t.Context(), db); err == nil {
		t.Error("Migrate() on a closed pool = nil, want an error")
	}
	if err := MigrateDown(t.Context(), db); err == nil {
		t.Error("MigrateDown() on a closed pool = nil, want an error")
	}
}

// Migration 0014 (ADR 0078) on a database that already holds content: nothing is rewritten, entries get
// the "no position yet" value, the indexes the application built are removed by the down script, and
// the history before it is untouched.
func TestContentModelGapsMigrationOnAPopulatedDatabase(t *testing.T) {
	db := databasetest.Open(t)
	ctx := t.Context()
	before := fstest.MapFS{}
	all, err := loadMigrations(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		if m.name < "0014" {
			before["migrations/"+m.name+".up.sql"] = &fstest.MapFile{Data: []byte(m.up)}
			before["migrations/"+m.name+".down.sql"] = &fstest.MapFile{Data: []byte(m.down)}
		}
	}
	if err := migrateUp(ctx, db, before); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO schema_definitions (kind, handle, name, current_version) VALUES ('collection', 'c', 'C', 1)`,
		`INSERT INTO schema_revisions (definition_id, version, schema) SELECT id, 1, '{}' FROM schema_definitions`,
		`INSERT INTO entries (collection_id, schema_version, slug, locale, data)
			SELECT id, 1, 's' || g, 'en', jsonb_build_object('n', g) FROM schema_definitions, generate_series(1, 5000) g`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate() on a populated database = %v", err)
	}
	const unplaced = `SELECT count(*) FROM entries WHERE sort_position = 2147483647`
	if n := count(t, db, unplaced); n != 5000 {
		t.Fatalf("%d entries unplaced after the migration, want all 5000", n)
	}
	if _, err := db.Exec(ctx, `CREATE INDEX entries_ixd_1_abc ON entries (collection_id, (data #> '{n}'::text[]))`); err != nil {
		t.Fatal(err)
	}
	if err := MigrateDown(ctx, db); err != nil {
		t.Fatalf("MigrateDown() with an application index = %v", err)
	}
	if n := count(t, db, countApplied); n != 0 {
		t.Fatalf("%d migrations left recorded", n)
	}
}

// Migration 0027 (ADR 0099) reverted on a database where AI wrote: its revisions stay, under the name of
// whoever approved them, or of nobody when the suggestion is gone.
func TestTheRevisionsAIWroteOutliveTheirMigration(t *testing.T) {
	db := databasetest.Open(t)
	ctx := t.Context()
	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`INSERT INTO schema_definitions (kind, handle, name, current_version) VALUES ('collection', 'c', 'C', 1)`,
		`INSERT INTO schema_revisions (definition_id, version, schema) SELECT id, 1, '{}' FROM schema_definitions`,
		`INSERT INTO entries (collection_id, schema_version, slug, locale, data) SELECT id, 1, 'a', 'en', '{}' FROM schema_definitions`,
		`INSERT INTO ai_suggestions (task, target, provider_name, model, before, after, requested_by, status, decided_by)
			VALUES ('entry.title', 'x', 'p', 'm', '{}', '{}', 'ada', 'approved', 'grace')`,
		`INSERT INTO entry_revisions (entry_id, number, schema_version, slug, locale, data, author_kind, author_id, reason)
			SELECT e.id, n, 1, 'a', 'en', '{}', 'ai', CASE n WHEN 1 THEN s.id::text ELSE 'gone' END, 'update'
			FROM entries e, ai_suggestions s, generate_series(1, 2) n`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	all, err := loadMigrations(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	only := fstest.MapFS{}
	for _, m := range all {
		if strings.HasSuffix(m.name, "_ai_suggestions") {
			only["migrations/"+m.name+".up.sql"] = &fstest.MapFile{Data: []byte(m.up)}
			only["migrations/"+m.name+".down.sql"] = &fstest.MapFile{Data: []byte(m.down)}
		}
	}
	if err := migrateDown(ctx, db, only); err != nil {
		t.Fatalf("migrateDown() = %v", err)
	}
	for author, want := range map[string]int{"grace": 1, "system": 1} {
		if n := count(t, db, `SELECT count(*) FROM entry_revisions WHERE author_kind = 'user' AND author_id = '`+author+`'`); n != want {
			t.Errorf("%d revisions by %s, want %d", n, author, want)
		}
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate() again = %v", err)
	}
}
