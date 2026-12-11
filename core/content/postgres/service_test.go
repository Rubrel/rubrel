package postgres

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// F-CONT-01 and F-CONT-09 end to end through the service: a collection with a JSON Schema, entries
// validated against it, a versioned schema change and its undo, all on PostgreSQL.
func TestServiceVersionsSchemasOnPostgres(t *testing.T) {
	s := content.NewService(NewRepository(testDB(t)))
	ctx := t.Context()
	v1 := json.RawMessage(`{"type": "object", "required": ["title"]}`)
	if _, err := s.CreateCollection(ctx, content.Collection{Handle: "articles", Name: "Articles"}, v1); err != nil {
		t.Fatal(err)
	}
	old, err := s.CreateEntry(ctx, content.Entry{Collection: "articles", Slug: "old", Data: json.RawMessage(`{"title": "Old"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEntry(ctx, content.Entry{Collection: "articles", Slug: "bad", Data: json.RawMessage(`{}`)}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("CreateEntry() without title = %v, want ErrInvalid", err)
	}

	if _, err := s.ReviseSchema(ctx, "articles", 1, json.RawMessage(`{"type": "object", "required": ["title", "summary"]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEntry(ctx, content.Entry{Collection: "articles", Slug: "new", Data: json.RawMessage(`{"title": "New"}`)}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("CreateEntry() against version 2 without summary = %v, want ErrInvalid", err)
	}
	if got, _ := s.Entry(ctx, "articles", old.ID); got.SchemaVersion != 1 {
		t.Fatalf("existing entry at schema version %d, want 1 (the version it was written with)", got.SchemaVersion)
	}

	if _, err := s.RevertSchema(ctx, "articles", 2, 1); err != nil {
		t.Fatal(err)
	}
	e, err := s.CreateEntry(ctx, content.Entry{Collection: "articles", Slug: "new", Data: json.RawMessage(`{"title": "New"}`)})
	if err != nil || e.SchemaVersion != 3 {
		t.Fatalf("CreateEntry() after undo = %+v, %v; want schema version 3", e, err)
	}
}
