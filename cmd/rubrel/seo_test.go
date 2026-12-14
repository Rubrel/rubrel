package main

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-SEO-01, F-SEO-02, ADR-0022, ADR-0051: the assembled public site, on PostgreSQL, with the
// demo theme in templ. Every page the sitemap lists is served as HTML and as Markdown.

func TestPublicSiteEndToEnd(t *testing.T) {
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
	vars := map[string]string{themeDirEnv: theme, engineEnv: "templ", siteURLEnv: "https://site.example/"}
	cfg, closeSite, err := assemble(ctx, env(vars), db, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSite()
	get := getter(server.Handler(cfg))
	const handle = "journal"
	collection := content.Collection{Handle: handle, Name: "Journal", URLPattern: "/" + handle + "/{slug}", Sort: content.SortByDate}
	if _, err := cfg.Content.CreateCollection(ctx, collection, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	e, err := cfg.Content.CreateEntry(ctx, content.Entry{Collection: handle, Slug: "hello",
		Data: json.RawMessage(`{"title": "Hello", "body": {"type": "doc", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "World"}]}]}}`)})
	if err != nil {
		t.Fatal(err)
	}
	// Nothing is listed before it is published.
	if body := get("/sitemap.xml", "").Body.String(); strings.Contains(body, handle) {
		t.Fatalf("a draft is in the sitemap: %s", body)
	}
	if _, err := cfg.Content.Publish(ctx, handle, e.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	checkListedPages(t, get, handle)
	checkFiles(t, get, handle)
	// Renaming a published entry redirects its old address, and drops the cached page.
	if _, err := cfg.Content.UpdateEntry(ctx, content.Entry{Collection: handle, ID: e.ID, Slug: "bonjour", Data: e.Data}); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Content.Publish(ctx, handle, e.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	old := get("/"+handle+"/hello", "text/html")
	if old.Code != http.StatusMovedPermanently || old.Header().Get("Location") != "/"+handle+"/bonjour" {
		t.Errorf("%d %v", old.Code, old.Header())
	}
}

// checkListedPages reads every page the sitemap lists, in both forms.
func checkListedPages(t *testing.T, get fetch, handle string) {
	t.Helper()
	var sitemap struct {
		Locs []string `xml:"url>loc"`
	}
	if err := xml.Unmarshal(get("/sitemap.xml", "").Body.Bytes(), &sitemap); err != nil {
		t.Fatal(err)
	}
	ours := 0
	for _, loc := range sitemap.Locs {
		path, ok := strings.CutPrefix(loc, "https://site.example")
		if !ok {
			t.Fatalf("%s is not on the configured site", loc)
		}
		if strings.Contains(path, handle) {
			ours++
		}
		checkBothForms(t, get, path, loc)
	}
	if ours != 2 {
		t.Errorf("the index and the entry: %v", sitemap.Locs)
	}
}

func checkFiles(t *testing.T, get fetch, handle string) {
	t.Helper()
	if body := get("/llms.txt", "").Body.String(); !strings.Contains(body, "(https://site.example/"+handle+"/hello)") {
		t.Errorf("%s", body)
	}
	robots := get("/robots.txt", "")
	if !strings.Contains(robots.Body.String(), "Sitemap: https://site.example/sitemap.xml") {
		t.Errorf("%s", robots.Body)
	}
	if robots.Header().Get("Strict-Transport-Security") == "" || robots.Header().Get("Cache-Control") != "public, max-age=300" {
		t.Errorf("%v", robots.Header())
	}
}

type fetch func(path, accept string) *httptest.ResponseRecorder

func getter(h http.Handler) fetch {
	return func(path, accept string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "http://forged.example"+path, nil)
		r.Header.Set("Accept", accept)
		h.ServeHTTP(rec, r)
		return rec
	}
}

// checkBothForms reads a public page as HTML, then as Markdown.
func checkBothForms(t *testing.T, get fetch, path, canonical string) {
	t.Helper()
	html := get(path, "text/html")
	if html.Code != http.StatusOK || html.Header().Get("Vary") != "Accept" ||
		(path != "/" && !strings.Contains(html.Body.String(), `<link rel="canonical" href="`+canonical+`">`)) {
		t.Errorf("%s: %d %v %s", path, html.Code, html.Header(), html.Body)
	}
	md := get(path, "text/markdown")
	if md.Code != http.StatusOK || md.Header().Get("Content-Type") != "text/markdown; charset=utf-8" || md.Header().Get("Vary") != "Accept" ||
		!strings.HasPrefix(md.Body.String(), "# ") {
		t.Errorf("%s as Markdown: %d %v %q", path, md.Code, md.Header(), md.Body)
	}
}

func TestPublicAddress(t *testing.T) {
	for raw, want := range map[string]string{"": "", "https://example.com": "https://example.com", "http://localhost:8103/": "http://localhost:8103"} {
		if got, err := publicAddress(raw); err != nil || got != want {
			t.Errorf("%q: %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"example.com", "ftp://example.com", "https://", "https://a@example.com", "https://example.com/blog",
		"https://example.com?x", "https://example.com#x", "http://[::1"} {
		if _, err := publicAddress(raw); err == nil {
			t.Errorf("%q was accepted", raw)
		}
	}
	if _, err := siteHandler(t.Context(), env(map[string]string{themeDirEnv: "x", siteURLEnv: "nope"}), false, noContent{}, nil); err == nil {
		t.Error("a bad site URL stops the server")
	}
}
