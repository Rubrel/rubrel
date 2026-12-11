package postgres

import (
	"os"
	"testing"

	"github.com/rubrel/rubrel/core/database/databasetest"
)

// Open fails at startup on a wrong URL or an unreachable server, not on the first request.
func TestOpen(t *testing.T) {
	databasetest.Open(t) // skips without a test database
	db, err := Open(t.Context(), os.Getenv(databasetest.URLEnv))
	if err != nil {
		t.Fatalf("Open(test database) = %v", err)
	}
	db.Close()
	for _, url := range []string{"postgres://%zz", "postgres://nobody@127.0.0.1:1/none?connect_timeout=1"} {
		if db, err := Open(t.Context(), url); err == nil {
			db.Close()
			t.Errorf("Open(%q) = nil error, want one", url)
		}
	}
}
