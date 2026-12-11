package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// testDB is the test database, reset for each test (see OpenTestDatabase).
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return OpenTestDatabase(t)
}
