package render_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/pagecache"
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
	if _, err := service.Publish(ctx, "articles", published.ID, content.Transition{}); err != nil {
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

func seedNews(t *testing.T, service *content.Service) content.Entry {
	t.Helper()
	for _, c := range []content.Collection{{Handle: "advice", Name: "Advice", URLPattern: "/news/{slug}"}, {Handle: "articles", Name: "Articles", URLPattern: "/news/{slug}"}} {
		if _, err := service.CreateCollection(t.Context(), c, json.RawMessage(`{"type": "object"}`)); err != nil {
			t.Fatal(err)
		}
	}
	entry, err := service.CreateEntry(t.Context(), content.Entry{Collection: "articles", Slug: "a", Data: json.RawMessage(`{"title": "First"}`)})
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

// ADR 0012: no stale page after a write. The cache is purged by the service once a write has
// committed, and the page is built again from PostgreSQL (F-EDIT-03).
func TestNoStalePageAfterAWrite(t *testing.T) {
	db := databasetest.Open(t)
	ctx := t.Context()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	cache := pagecache.New(pagecache.Config{})
	service := content.NewService(postgres.NewRepository(db), content.WithOnChange(func(_ context.Context, c content.Change) { cache.Purge(render.ChangeTags(c)...) }))
	entry := seedNews(t, service)
	publish := func(collection, id string) {
		t.Helper()
		if _, err := service.Publish(ctx, collection, id, content.Transition{}); err != nil {
			t.Fatal(err)
		}
	}
	publish("articles", entry.ID)
	site, renders := staleTestSite(t, service, cache)
	if got := pageBody(site, "/news/a"); !strings.Contains(got, "First") {
		t.Fatal(got)
	}
	pageBody(site, "/news/a")
	if *renders != 1 {
		t.Fatalf("cached: %d renders", *renders)
	}
	if _, err := service.UpdateEntry(ctx, content.Entry{Collection: "articles", ID: entry.ID, Data: json.RawMessage(`{"title": "Second"}`)}); err != nil {
		t.Fatal(err)
	}
	if got := pageBody(site, "/news/a"); !strings.Contains(got, "First") || strings.Contains(got, "Second") {
		t.Errorf("an edit reached the public before publishing: %s", got)
	}
	publish("articles", entry.ID)
	if got := pageBody(site, "/news/a"); !strings.Contains(got, "Second") || strings.Contains(got, "First") {
		t.Errorf("stale after publishing: %s", got)
	}
	// A new entry in a collection that is looked at first (collections are walked by handle) takes the path over.
	winner, err := service.CreateEntry(ctx, content.Entry{Collection: "advice", Slug: "a", Data: json.RawMessage(`{"title": "Winner"}`)})
	if err != nil {
		t.Fatal(err)
	}
	publish("advice", winner.ID)
	if got := pageBody(site, "/news/a"); !strings.Contains(got, "Winner") {
		t.Errorf("stale after a new entry shadowed the page: %s", got)
	}
	if err := service.DeleteEntry(ctx, "advice", winner.ID); err != nil {
		t.Fatal(err)
	}
	if got := pageBody(site, "/news/a"); !strings.Contains(got, "Second") {
		t.Errorf("stale after a delete: %s", got)
	}
	unpublishing(t, service, site, entry.ID)
}

func unpublishing(t *testing.T, service *content.Service, site *render.Site, id string) {
	t.Helper()
	if _, err := service.Unpublish(t.Context(), "articles", id, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	if got := pageBody(site, "/news/a"); strings.Contains(got, "Second") {
		t.Errorf("stale after unpublishing: %s", got)
	}
}

// staleTestSite is a cached site whose engine counts its renders and prints the entry's fields.
func staleTestSite(t *testing.T, service *content.Service, cache *pagecache.Cache) (*render.Site, *int) {
	t.Helper()
	manifest, err := render.ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "react", "templates": {"entry": {}, "404": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	renders := new(int)
	engine := render.EngineFunc(func(_ context.Context, v render.View) (render.Page, error) {
		*renders++
		if v.Entry == nil {
			return render.Page{Body: []byte("<p>" + v.Template + "</p>")}, nil
		}
		return render.Page{Body: []byte("<p>" + v.Template + " " + string(v.Entry.Fields) + "</p>")}, nil
	})
	return &render.Site{Builder: &render.Builder{Content: service, Manifest: manifest}, Engine: engine, Mode: render.Public, Cache: cache}, renders
}

func pageBody(site *render.Site, path string) string {
	rec := httptest.NewRecorder()
	site.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Body.String()
}
