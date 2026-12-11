package postgres

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rubrel/rubrel/core/content"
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

func TestLoadMigrationsRequiresADownScript(t *testing.T) {
	files := fstest.MapFS{"migrations/0001_x.up.sql": {Data: []byte("SELECT 1")}}
	if _, err := loadMigrations(files); err == nil || !strings.Contains(err.Error(), "no down script") {
		t.Fatalf("loadMigrations() error = %v, want a missing down script error", err)
	}
}

// Migrations are reversible on a populated database (docs/specs/Harness.md, "Migrations").
func TestMigrationsRoundTripOnAPopulatedDatabase(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	repo := NewRepository(db)
	if _, err := repo.CreateCollection(ctx, content.Collection{Handle: "articles", Name: "Articles", Sort: content.SortByDate}, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateEntry(ctx, content.Entry{Collection: "articles", SchemaVersion: 1, Slug: "a", Locale: "en", Data: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate() on an up-to-date database = %v, want nil", err)
	}

	if err := MigrateDown(ctx, db); err != nil {
		t.Fatalf("MigrateDown() = %v", err)
	}
	var exists bool
	if err := db.QueryRow(ctx, `SELECT to_regclass('entries') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatalf("entries table exists after MigrateDown: %v, %v", exists, err)
	}

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate() after MigrateDown = %v", err)
	}
	if all, err := repo.Collections(ctx); err != nil || len(all) != 0 {
		t.Fatalf("Collections() after a round trip = %v, %v; want an empty database", all, err)
	}
}
