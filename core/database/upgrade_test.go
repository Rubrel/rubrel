package database

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/database/databasetest"
)

// What a database in service holds, written out rather than taken from the migrator: a change of runner
// (ADR 0092) must read these as they are. Add the names of new migrations; never change one.
const deployedHistory = `CREATE TABLE rubrel_migrations (
	name       text PRIMARY KEY,
	applied_at timestamptz NOT NULL DEFAULT now()
)`

const deployedLock = 7_301_964_117

var deployed = []string{
	"0001_content", "0002_access", "0003_styles_manage", "0004_publishing", "0005_sessions", "0006_media",
	"0007_modelling", "0008_seo", "0009_accounts", "0010_search", "0011_webhooks", "0012_help",
	"0013_templates_locks", "0014_content_model_gaps", "0019_agent_traffic", "0020_wordpress_import",
	"0022_media_libraries", "0023_multilingual",
}

var deployedAt = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

// deploy leaves db as an installation that stopped at the last of names, with one entry in it.
func deploy(t *testing.T, db *pgxpool.Pool, names []string) {
	t.Helper()
	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := db.Exec(t.Context(), statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(deployedHistory)
	for i, name := range names {
		script, err := migrationFiles.ReadFile("migrations/" + name + ".up.sql")
		if err != nil {
			t.Fatalf("a migration in service is gone: %v", err)
		}
		exec(string(script))
		exec(`INSERT INTO rubrel_migrations (name, applied_at) VALUES ($1, $2)`, name, deployedAt)
		if i == 0 {
			exec(`INSERT INTO schema_definitions (kind, handle, name, current_version) VALUES ('collection', 'kept', 'Kept', 1)`)
			exec(`INSERT INTO schema_revisions (definition_id, version, schema) SELECT id, 1, '{}' FROM schema_definitions WHERE handle = 'kept'`)
			exec(`INSERT INTO entries (collection_id, schema_version, slug, locale, data)
				SELECT id, 1, 'kept', 'en', '{"title": "Kept"}' FROM schema_definitions WHERE handle = 'kept'`)
		}
	}
}

// Spec: ADR 0059 (no loss), ADR 0092: a database at any earlier version upgrades in place. What it has
// applied is neither run nor recorded again, what it holds stays, and it can still go down.
func TestMigrateUpgradesADatabaseInService(t *testing.T) {
	for i := range deployed {
		t.Run("from "+deployed[i], func(t *testing.T) { checkUpgrade(t, deployed[:i+1]) })
	}
}

func checkUpgrade(t *testing.T, names []string) {
	db := databasetest.Open(t)
	ctx := t.Context()
	deploy(t, db, names)
	all, err := loadMigrations(migrationFiles)
	if err != nil {
		t.Fatal(err)
	}
	untouched := fmt.Sprintf(`SELECT count(*) FROM rubrel_migrations WHERE applied_at = '%s'`, deployedAt.Format(time.RFC3339))
	for range 2 { // the second run finds nothing to do
		if err := Migrate(ctx, db); err != nil {
			t.Fatalf("Migrate() = %v", err)
		}
		if kept, total := count(t, db, untouched), count(t, db, countApplied); kept != len(names) || total != len(all) {
			t.Fatalf("%d lines of the history kept and %d in all, want %d and %d", kept, total, len(names), len(all))
		}
	}
	if n := count(t, db, `SELECT count(*) FROM entries WHERE slug = 'kept' AND data = '{"title": "Kept"}'`); n != 1 {
		t.Fatalf("%d entries kept, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'migrations'`); n != 0 {
		t.Fatal("a second history was started")
	}
	if err := MigrateDown(ctx, db); err != nil {
		t.Fatalf("MigrateDown() = %v", err)
	}
	if n, m := count(t, db, countApplied), count(t, db, countTables); n != 0 || m != 0 {
		t.Fatalf("after MigrateDown: %d migrations recorded, %d tables left; want 0 and 0", n, m)
	}
}

// Spec: ADR 0092. During a rolling deployment the old version and the new one start together: they wait
// for each other only while both take the same lock.
func TestMigrateWaitsForAnInstanceInService(t *testing.T) {
	db := databasetest.Open(t)
	// Nothing is left to apply, so only the lock can hold the next call.
	if err := Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	err := pgx.BeginFunc(t.Context(), db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `SELECT pg_advisory_xact_lock($1)`, int64(deployedLock)); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		if err := Migrate(ctx, db); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Migrate() = %v while another instance is migrating, want it to wait", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(t.Context(), db); err != nil {
		t.Fatalf("Migrate() once the other instance is done = %v", err)
	}
}
