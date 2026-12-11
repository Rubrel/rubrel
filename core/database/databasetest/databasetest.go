// Package databasetest gives each integration test its own PostgreSQL schema.
//
// Go runs the test binaries of several packages at the same time. With one shared schema, a package
// resetting its tables would drop the tables another package is testing; a schema per test keeps them
// apart while every test still runs the real migrations (database.Migrate) on its own schema.
package databasetest

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// URLEnv names a PostgreSQL database reserved for tests. The name is project-specific so that a
// development database is never used by accident.
const URLEnv = "RUBREL_TEST_DATABASE_URL"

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
	// Lower case: search_path folds unquoted names.
	schema := pgx.Identifier{"test_" + strings.ToLower(rand.Text())}
	// The schema name is generated above, never user input; DDL cannot take it as a parameter.
	admin(t, url, "CREATE SCHEMA "+schema.Sanitize())
	// The test may close its pool, so the schema is dropped over a connection of its own.
	t.Cleanup(func() { admin(t, url, "DROP SCHEMA "+schema.Sanitize()+" CASCADE") })
	cfg, err := pgxpool.ParseConfig(url)
	var db *pgxpool.Pool
	if err == nil {
		cfg.ConnConfig.RuntimeParams["search_path"] = schema[0]
		db, err = pgxpool.NewWithConfig(t.Context(), cfg)
	}
	if err != nil {
		t.Fatalf("connect to %s: %v", URLEnv, err)
	}
	t.Cleanup(db.Close)
	return db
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
