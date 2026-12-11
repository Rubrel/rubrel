package postgres

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
)

// testDB returns a freshly migrated schema of its own (see databasetest).
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	return db
}
