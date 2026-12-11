package postgres

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// databaseURLEnv names a PostgreSQL database reserved for tests: every test drops and recreates the
// content tables in it. The name is project-specific so that a development database is never wiped
// by accident.
const databaseURLEnv = "RUBREL_TEST_DATABASE_URL"

// testDB connects to the test database and resets the content tables through MigrateDown then Migrate.
// Without a database the test is skipped, except in CI, where a skipped integration test would let
// the gate pass silently.
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(databaseURLEnv)
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s must be set in CI so that the PostgreSQL integration tests run", databaseURLEnv)
		}
		t.Skipf("%s is not set: skipping the PostgreSQL integration test", databaseURLEnv)
	}
	db, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatalf("connect to %s: %v", databaseURLEnv, err)
	}
	t.Cleanup(db.Close)
	if err := MigrateDown(t.Context(), db); err != nil {
		t.Fatalf("MigrateDown() = %v", err)
	}
	if err := Migrate(t.Context(), db); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	return db
}
