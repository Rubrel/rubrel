package main

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-I18N-01, F-SEO-01, ADR-0091: a two-language site as the server assembles it, on PostgreSQL,
// with the demo theme in templ.

func TestMultilingualSiteEndToEnd(t *testing.T) {
	ctx := t.Context()
	db, err := openDatabase(ctx, env(map[string]string{databaseURLEnv: testDatabaseURL(t)}))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	theme, err := filepath.Abs("../../themes/demo")
	if err != nil {
		t.Fatal(err)
	}
	cfg, closeSite, err := assemble(ctx, env(map[string]string{themeDirEnv: theme, engineEnv: "templ", siteURLEnv: "https://site.example/"}), db, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSite()
	get := getter(server.Handler(cfg))
	publish := func(e content.Entry, err error) content.Entry {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cfg.Content.Publish(ctx, e.Collection, e.ID, content.Transition{}); err != nil {
			t.Fatal(err)
		}
		return e
	}
	createJournalAndHeader(t, cfg.Content)
	english := publish(cfg.Content.CreateEntry(ctx, content.Entry{Collection: "journal", Slug: "hello", Data: json.RawMessage(`{"title": "Hello"}`)}))
	publish(cfg.Content.CreateEntry(ctx, content.Entry{Collection: "header", Data: json.RawMessage(`{"items": [{"entry": "` + english.ID + `"}]}`)}))
	// Cached while the site has one language.
	if page := get("/journal/hello", "text/html").Body.String(); strings.Contains(page, "hreflang") {
		t.Fatal(page)
	}
	if rec := get("/fr", "text/html"); rec.Code != http.StatusNotFound {
		t.Fatalf("/fr = %d", rec.Code)
	}
	if _, err := cfg.Content.SaveLocales(ctx, json.RawMessage(`{"default": "en", "others": ["fr"]}`)); err != nil {
		t.Fatal(err)
	}
	french := publish(cfg.Content.CreateTranslation(ctx, "journal", english.ID, "fr", "bonjour"))
	checkBothLanguages(t, get)
	checkRenamedTranslation(t, cfg.Content, get, french)
	if to, ok := importPaths(cfg.Content)("/journal/{slug}", "a", "fr"); !ok || to != "/fr/journal/a" {
		t.Errorf("%q %v", to, ok)
	}
}

// checkBothLanguages reads the pages of the two languages.
func checkBothLanguages(t *testing.T, get fetch) {
	t.Helper()
	for path, wants := range map[string][]string{
		"/journal/hello":      {`hreflang="fr" href="https://site.example/fr/journal/bonjour"`, `href="/journal/hello"`, `<a href="/fr/journal/bonjour" lang="fr" hreflang="fr">Français</a>`},
		"/fr/journal/bonjour": {`<html lang="fr">`, `href="/fr/journal/bonjour"`},
		"/fr":                 {`/fr/journal/bonjour`},
		"/fr/search?q=Hello":  {`/fr/journal/bonjour`, `<a href="/search" lang="en" hreflang="en">English</a>`},
		"/sitemap.xml":        {`hreflang="x-default"`},
	} {
		body := get(path, "text/html").Body.String()
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("%s: %s missing from %s", path, want, body)
			}
		}
	}
}

func createJournalAndHeader(t *testing.T, service *content.Service) {
	t.Helper()
	ctx := t.Context()
	for _, c := range []struct {
		collection content.Collection
		schema     json.RawMessage
	}{
		{content.Collection{Handle: "journal", Name: "Journal", URLPattern: "/journal/{slug}", Sort: content.SortByDate}, json.RawMessage(`{"type": "object"}`)},
		{content.Collection{Handle: "header", Name: "Header", Kind: content.KindMenu}, nil},
	} {
		if _, err := service.CreateCollection(ctx, c.collection, c.schema); err != nil {
			t.Fatal(err)
		}
	}
}

// checkRenamedTranslation gives the translation a new slug.
func checkRenamedTranslation(t *testing.T, service *content.Service, get fetch, french content.Entry) {
	t.Helper()
	ctx := t.Context()
	// A new slug redirects the old address of the language, through the cache.
	if _, err := service.UpdateEntry(ctx, content.Entry{Collection: "journal", ID: french.ID, Slug: "salut", Data: french.Data}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Publish(ctx, "journal", french.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	if old := get("/fr/journal/bonjour", "text/html"); old.Code != http.StatusMovedPermanently || old.Header().Get("Location") != "/fr/journal/salut" {
		t.Errorf("%d %v", old.Code, old.Header())
	}
	if page := get("/journal/hello", "text/html").Body.String(); !strings.Contains(page, "/fr/journal/salut") {
		t.Errorf("the source page keeps the old address of its translation: %s", page)
	}
}
