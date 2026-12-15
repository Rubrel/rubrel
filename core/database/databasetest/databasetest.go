// Package databasetest gives each integration test its own PostgreSQL schema.
//
// Go runs the test binaries of several packages at the same time. With one shared schema, a package
// resetting its tables would drop the tables another package is testing; a schema per test keeps them
// apart while every test still runs the real migrations (database.Migrate) on its own schema.
package databasetest

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// URLEnv names a PostgreSQL database reserved for tests. The name is project-specific so that a
// development database is never used by accident.
const URLEnv = "RUBREL_TEST_DATABASE_URL"

// testLock is the advisory lock key that tests resetting the shared schema hold exclusively (the API's
// test helper). Tests here hold it shared: they never conflict with each other, each having its own
// schema, but they wait for, and are waited on by, a test that resets the shared schema.
const testLock = 7_301_964_118

// Open returns a pool whose search_path is a new, empty schema, dropped when the test ends.
// Without a database the test is skipped, except in CI, where a skipped integration test would let the
// gate pass silently.
func Open(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(URLEnv)
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s must be set in CI so that the PostgreSQL integration tests run", URLEnv)
		}
		t.Skipf("%s is not set: skipping the PostgreSQL integration test", URLEnv)
	}
	holdSharedLock(t, url)
	installExtensions(t, url)
	// Lower case: search_path folds unquoted names.
	schema := pgx.Identifier{"test_" + strings.ToLower(rand.Text())}
	// The schema name is generated above, never user input; DDL cannot take it as a parameter.
	admin(t, url, "CREATE SCHEMA "+schema.Sanitize())
	// The test may close its pool, so the schema is dropped over a connection of its own.
	t.Cleanup(func() { admin(t, url, "DROP SCHEMA "+schema.Sanitize()+" CASCADE") })
	cfg, err := pgxpool.ParseConfig(url)
	var db *pgxpool.Pool
	if err == nil {
		// public holds the extensions, which are shared by every schema of the database.
		cfg.ConnConfig.RuntimeParams["search_path"] = schema[0] + ", public"
		db, err = pgxpool.NewWithConfig(t.Context(), cfg)
	}
	if err != nil {
		t.Fatalf("connect to %s: %v", URLEnv, err)
	}
	t.Cleanup(db.Close)
	return db
}

// extensionLock serializes the creation of the extensions: two test binaries creating one at the same
// time fail on its name.
const extensionLock = 7_301_964_119

// installExtensions creates once, in public, the extensions the migrations ask for. A migration that
// created them in a test's own schema would drop them with it, under the tests that still use them.
func installExtensions(t testing.TB, url string) {
	t.Helper()
	admin(t, url, fmt.Sprintf(`SELECT pg_advisory_xact_lock(%d);
		CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA public;
		CREATE EXTENSION IF NOT EXISTS unaccent SCHEMA public`, extensionLock))
}

// admin runs one statement over a short-lived connection; t.Context() is already canceled in cleanups.
func admin(t testing.TB, url, statement string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err == nil {
		defer func() { _ = conn.Close(ctx) }()
		_, err = conn.Exec(ctx, statement)
	}
	if err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// holdSharedLock takes testLock shared on a connection kept until the test ends; closing it releases
// the lock.
func holdSharedLock(t testing.TB, url string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err == nil {
		t.Cleanup(func() { _ = conn.Close(ctx) })
		_, err = conn.Exec(ctx, `SELECT pg_advisory_lock_shared($1)`, testLock)
	}
	if err != nil {
		t.Fatalf("lock the test database: %v", err)
	}
}
