package fixtures

import (
	"context"
	"database/sql"
	"fmt"
)

func sqlFixtures(ctx context.Context, db *sql.DB, name string) {
	// ruleid: go-sql-injection
	db.Query("SELECT * FROM entries WHERE slug = '" + name + "'")
	// ruleid: go-sql-injection
	db.ExecContext(ctx, fmt.Sprintf("DELETE FROM entries WHERE slug = '%s'", name))
	// ok: go-sql-injection
	db.Query("SELECT * FROM entries WHERE slug = $1", name)
	// ok: go-sql-injection
	db.QueryRowContext(ctx, "SELECT count(*) FROM entries")
}
