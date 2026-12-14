package postgres

import (
	"encoding/json"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/database"
)

// Migrations are reversible on a populated database (docs/specs/Harness.md, "Migrations").
func TestMigrationsRoundTripOnAPopulatedDatabase(t *testing.T) {
	db := testDB(t)
	ctx := t.Context()
	repo := NewRepository(db)
	if _, err := repo.CreateCollection(ctx, content.Collection{Handle: "articles", Name: "Articles", Sort: content.SortByDate}, json.RawMessage(`{}`), nil, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "collection.create"}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateEntry(ctx, content.Entry{Collection: "articles", SchemaVersion: 1, Slug: "a", Locale: "en", Data: json.RawMessage(`{}`)}, ev()); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate() on an up-to-date database = %v, want nil", err)
	}

	if err := database.MigrateDown(ctx, db); err != nil {
		t.Fatalf("MigrateDown() = %v", err)
	}
	var exists bool
	if err := db.QueryRow(ctx, `SELECT to_regclass('entries') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatalf("entries table exists after MigrateDown: %v, %v", exists, err)
	}

	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate() after MigrateDown = %v", err)
	}
	if all, err := repo.Collections(ctx); err != nil || len(all) != 0 {
		t.Fatalf("Collections() after a round trip = %v, %v; want an empty database", all, err)
	}
}
