package postgres

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/seo"
)

// Spec: F-SEO-01, F-SEO-02, ADR-0051: the store of the settings, the redirects and the public lists.

func seoStore(t *testing.T) (SEO, audit.Event) {
	t.Helper()
	return NewSEO(testDB(t)), audit.New(t.Context(), audit.Actor{Kind: audit.User, ID: "u"}, "redirects.create", "x")
}

// Spec: F-EDIT-01, ADR-0102: the providers of embeds are a setting of their own.
func TestEmbedSettingsStore(t *testing.T) {
	store, ev := seoStore(t)
	embeds := Embeds(store)
	if err := embeds.SaveSettings(t.Context(), json.RawMessage(`{"providers": ["vimeo"]}`), ev); err != nil {
		t.Fatal(err)
	}
	if raw, err := embeds.Settings(t.Context()); err != nil || string(raw) != `{"providers": ["vimeo"]}` {
		t.Errorf("%s %v", raw, err)
	}
	if raw, err := store.Settings(t.Context()); err != nil || raw != nil {
		t.Errorf("the settings of search engines changed: %s %v", raw, err)
	}
}

func TestSettingsStore(t *testing.T) {
	store, ev := seoStore(t)
	ctx := t.Context()
	if raw, err := store.Settings(ctx); err != nil || raw != nil {
		t.Fatalf("%s %v", raw, err)
	}
	for _, v := range []string{`{"title": "a"}`, `{"title": "b"}`} {
		if err := store.SaveSettings(ctx, json.RawMessage(v), ev); err != nil {
			t.Fatal(err)
		}
	}
	if raw, err := store.Settings(ctx); err != nil || string(raw) != `{"title": "b"}` {
		t.Fatalf("%s %v", raw, err)
	}

	if err := store.SaveSettings(ctx, json.RawMessage(`not JSON`), ev); err == nil {
		t.Error("the database refuses what is not JSON")
	}
	store.db.Close()
	if _, err := store.Settings(ctx); err == nil {
		t.Error("closed pool")
	}
	if _, _, err := store.RedirectFrom(ctx, "/a"); err == nil {
		t.Error("closed pool")
	}
}

// The database holds the rule whatever writes the table.
func refusedByTheDatabase(t *testing.T, store SEO, ev audit.Event) {
	t.Helper()
	for _, to := range []string{"//evil.example", "https://evil.example", "/\\evil.example", "/a b", "/x\ny"} {
		if _, err := store.AddRedirect(t.Context(), seo.Redirect{From: "/from", To: to, Status: 301}, ev); err == nil {
			t.Errorf("%q was stored", to)
		}
	}
}

func TestRedirectStore(t *testing.T) {
	store, ev := seoStore(t)
	ctx := t.Context()
	added, err := store.AddRedirect(ctx, seo.Redirect{From: "/a", To: "/b", Status: 301}, ev)
	if err != nil || added.ID == "" {
		t.Fatal(added, err)
	}
	for name, r := range map[string]seo.Redirect{
		"duplicate":       {From: "/a", To: "/c", Status: 301},
		"chain before":    {From: "/z", To: "/a", Status: 301},
		"chain after":     {From: "/b", To: "/c", Status: 301},
		"loop with /a->b": {From: "/b", To: "/a", Status: 301},
	} {
		if _, err := store.AddRedirect(ctx, r, ev); !errors.Is(err, seo.ErrConflict) {
			t.Errorf("%s: %v", name, err)
		}
	}
	refusedByTheDatabase(t, store, ev)
	all, err := store.Redirects(ctx)
	if err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	if r, found, err := store.RedirectFrom(ctx, "/a"); err != nil || !found || r.To != "/b" {
		t.Error(r, found, err)
	}
	if _, found, err := store.RedirectFrom(ctx, "/none"); err != nil || found {
		t.Error(found, err)
	}
	if err := store.DeleteRedirect(ctx, 999, ev); !errors.Is(err, seo.ErrNotFound) {
		t.Error(err)
	}
	if err := store.DeleteRedirect(ctx, 1, ev); err != nil {
		t.Error(err)
	}

	var audited int
	if err := store.db.QueryRow(ctx, `SELECT count(*) FROM audit_log`).Scan(&audited); err != nil || audited != 2 {
		t.Errorf("an added and a deleted redirect leave one line each: %d %v", audited, err)
	}
}

// journal is a store with a routed collection, and what the tests do to its entries.
type journal struct {
	t     *testing.T
	store SEO
	s     *content.Service
}

func newJournal(t *testing.T) (journal, audit.Event) {
	t.Helper()
	store, ev := seoStore(t)
	j := journal{t, store, content.NewService(store.Repository)}
	for _, c := range []content.Collection{{Handle: "articles", Name: "Articles", URLPattern: "/blog/{slug}"}, {Handle: "notes", Name: "Notes"}} {
		if _, err := j.s.CreateCollection(t.Context(), c, json.RawMessage(`{"type": "object"}`)); err != nil {
			t.Fatal(err)
		}
	}
	return j, ev
}

func (j journal) create(slug, data string) content.Entry {
	j.t.Helper()
	e, err := j.s.CreateEntry(j.t.Context(), content.Entry{Collection: "articles", Slug: slug, Data: json.RawMessage(data)})
	if err != nil {
		j.t.Fatal(err)
	}
	return j.publish(e.ID)
}

func (j journal) publish(id string) content.Entry {
	j.t.Helper()
	e, err := j.s.Publish(j.t.Context(), "articles", id, content.Transition{})
	if err != nil {
		j.t.Fatal(err)
	}
	return e
}

func (j journal) rename(e content.Entry, slug string) {
	j.t.Helper()
	if _, err := j.s.UpdateEntry(j.t.Context(), content.Entry{Collection: "articles", ID: e.ID, Slug: slug, Data: e.Data}); err != nil {
		j.t.Fatal(err)
	}
}

func (j journal) moves() []seo.Move {
	j.t.Helper()
	m, err := j.store.Moves(j.t.Context())
	if err != nil {
		j.t.Fatal(err)
	}
	return m
}

func TestPublicListsStore(t *testing.T) {
	j, _ := newJournal(t)
	store, ctx := j.store, t.Context()
	j.create("first", `{"title": "First"}`)
	j.create("hidden", `{"title": "Hidden", "seo": {"noindex": true}}`)
	j.create("elsewhere", `{"seo": {"canonical": "https://elsewhere.example/x"}}`)
	j.create("second", `{"title": "Second", "seo": {"description": "d"}}`)
	handles := []string{"articles"}
	pages, err := store.Pages(ctx, handles, 0, 10)
	if err != nil || len(pages) != 2 || pages[0].Slug != "second" || pages[0].SEO.Description != "d" || pages[1].Title != "First" {
		t.Fatal(pages, err)
	}
	if n, err := store.CountPages(ctx, handles); err != nil || n != 2 {
		t.Error(n, err)
	}
	if l, err := store.Listings(ctx, handles); err != nil || !slices.Equal(l, []seo.Listing{{Collection: "articles", Locale: "en"}}) {
		t.Error(l, err)
	}
}

// A published slug that changes is remembered, once the change is online.
func TestSlugHistory(t *testing.T) {
	j, ev := newJournal(t)
	store, ctx := j.store, t.Context()
	first := j.create("first", `{}`)
	j.rename(first, "renamed")
	if got := j.moves(); len(got) != 0 {
		t.Fatalf("a draft change moves nothing: %+v", got)
	}
	j.publish(first.ID)
	move, found, err := store.MoveFrom(ctx, "articles", "en", "first")
	if err != nil || !found || move.ToSlug != "renamed" || move.URLPattern != "/blog/{slug}" || len(j.moves()) != 1 {
		t.Fatal(move, found, err)
	}
	// Offline, the old address leads nowhere; back online under another slug, both old ones follow.
	if _, err := j.s.Unpublish(ctx, "articles", first.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.MoveFrom(ctx, "articles", "en", "first"); found {
		t.Error("an offline entry redirects")
	}
	j.rename(first, "third")
	j.publish(first.ID)
	if got := j.moves(); len(got) != 2 || got[0].ToSlug != "third" || got[1].ToSlug != "third" {
		t.Fatalf("%+v", got)
	}
	// Going back to an old address takes it back.
	j.rename(first, "first")
	j.publish(first.ID)
	if _, found, _ := store.MoveFrom(ctx, "articles", "en", "first"); found {
		t.Error("the live address still redirects")
	}
	got := j.moves()
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if err := store.DeleteMove(ctx, got[0].ID, ev); err != nil {
		t.Error(err)
	}
	if err := j.s.DeleteEntry(ctx, "articles", first.ID); err != nil {
		t.Fatal(err)
	}
	if len(j.moves()) != 0 {
		t.Error("a deleted entry redirects")
	}
}
