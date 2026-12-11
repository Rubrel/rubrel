package postgres

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Open connects to PostgreSQL and checks the connection, so that a wrong URL fails at startup rather
// than on the first request.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("database URL: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to the database: %w", err)
	}
	return db, nil
}

// TestDatabaseURLEnv names a PostgreSQL database reserved for tests: every test drops and recreates the
// content tables in it. The name is project-specific so that a development database is never wiped
// by accident.
const TestDatabaseURLEnv = "RUBREL_TEST_DATABASE_URL"

// testLock serializes the tests of every package on the test database: go test runs packages in
// parallel, and each test resets the tables. The value is arbitrary but must stay stable.
const testLock = 7_301_964_118

// TB is the part of testing.TB the test database needs; it keeps the testing package out of the binary.
type TB interface {
	Helper()
	Context() context.Context
	Cleanup(func())
	Skipf(format string, args ...any)
	Fatalf(format string, args ...any)
}

// OpenTestDatabase connects to the test database, waits for the tests of other packages to release
// it, and resets the content tables through MigrateDown then Migrate. Without a database the test is
// skipped, except in CI, where a skipped integration test would let the gate pass silently.
func OpenTestDatabase(t TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(TestDatabaseURLEnv)
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s must be set in CI so that the PostgreSQL integration tests run", TestDatabaseURLEnv)
		}
		t.Skipf("%s is not set: skipping the PostgreSQL integration test", TestDatabaseURLEnv)
	}
	// The lock lives on its own connection, outside the pool, so a test may close the pool.
	ctx := context.WithoutCancel(t.Context())
	lock, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect to %s: %v", TestDatabaseURLEnv, err)
	}
	t.Cleanup(func() { _ = lock.Close(ctx) }) // closing the session releases the lock
	if _, err := lock.Exec(ctx, `SELECT pg_advisory_lock($1)`, testLock); err != nil {
		t.Fatalf("lock the test database: %v", err)
	}
	db, err := Open(ctx, url)
	if err != nil {
		t.Fatalf("%v", err)
	}
	t.Cleanup(db.Close)
	if err := MigrateDown(ctx, db); err != nil {
		t.Fatalf("MigrateDown() = %v", err)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	return db
}
