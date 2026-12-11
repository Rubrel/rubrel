package render_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/render"
)

// The view builder on the real content service and PostgreSQL: the filters it sends (slug, locale,
// status) are valid in the ADR 0011 grammar and select the right entry (rendering plan, milestone 6).
func TestBuildOnPostgres(t *testing.T) {
	db := databasetest.Open(t)
	ctx := t.Context()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	service := content.NewService(postgres.NewRepository(db))
	articles := content.Collection{Handle: "articles", Name: "Articles", URLPattern: "/blog/{slug}"}
	if _, err := service.CreateCollection(ctx, articles, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	draft, err := service.CreateEntry(ctx, content.Entry{Collection: "articles", Slug: "draft", Data: json.RawMessage(`{"title": "Draft"}`)})
	if err != nil {
		t.Fatal(err)
	}
	published, err := service.CreateEntry(ctx, content.Entry{Collection: "articles", Slug: "live", Data: json.RawMessage(`{"title": "Live"}`)})
	if err != nil {
		t.Fatal(err)
	}
	// No publishing workflow exists yet (F-EDIT-03): the fixture publishes the entry in SQL.
	if _, err := db.Exec(ctx, `UPDATE entries SET status = 'published' WHERE id = $1`, published.ID); err != nil {
		t.Fatal(err)
	}
	manifest, err := render.ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "react", "templates": {"entry": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	b := &render.Builder{Content: service, Manifest: manifest}
	built, err := b.Build(ctx, render.Request{Path: "/blog/live", Mode: render.Public})
	if err != nil || built.View.Entry.ID != published.ID || string(built.View.Entry.Fields) == "" {
		t.Fatalf("published entry: %+v, %v", built.View.Entry, err)
	}
	if _, err := b.Build(ctx, render.Request{Path: "/blog/draft", Mode: render.Public}); !errors.Is(err, render.ErrNotFound) {
		t.Fatalf("draft in public mode: %v", err)
	}
	if built, err := b.Build(ctx, render.Request{Path: "/blog/draft", Mode: render.Preview}); err != nil || built.View.Entry.ID != draft.ID {
		t.Fatalf("draft in preview: %+v, %v", built.View.Entry, err)
	}
	if _, err := b.Build(ctx, render.Request{Path: "/blog/Not_A_Slug", Mode: render.Preview}); !errors.Is(err, render.ErrNotFound) {
		t.Fatalf("a path outside the slug grammar: %v", err)
	}
}
