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
