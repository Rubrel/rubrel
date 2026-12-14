package render

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// Spec: ADR-0022 (negotiated Markdown), ADR-0038 (Markdown from the view, whatever the engine).

func TestPrefersMarkdown(t *testing.T) {
	cases := map[string]bool{
		"":    false,
		"*/*": false,
		"text/html,application/xhtml+xml,*/*;q=0.8": false,
		"text/markdown":                       true,
		"TEXT/Markdown; charset=utf-8":        true,
		"text/markdown, text/html":            true,
		"text/markdown;q=0.5, text/html":      false,
		"text/markdown;q=0.9, */*;q=0.8":      true,
		"text/markdown;q=0, */*":              false,
		"text/markdown;q=0.5, text/*;q=0.6":   false,
		"text/markdown;q=nope, text/html;q=1": true,
	}
	for accept, want := range cases {
		if got := PrefersMarkdown([]string{accept}); got != want {
			t.Errorf("%q: %v, want %v", accept, got, want)
		}
	}
	if !PrefersMarkdown([]string{"text/html;q=0.1", "text/markdown"}) {
		t.Error("several Accept lines are read together")
	}
}

func markdownSite(t *testing.T, engine Engine) *Site {
	t.Helper()
	reg, err := blocks.Core()
	if err != nil {
		t.Fatal(err)
	}
	c := sampleContent()
	c.entries = append(c.entries, content.Entry{ID: "a3", Collection: "articles", Slug: "doc", Locale: "en", Status: "published",
		Data: json.RawMessage(`{"title": "x", "body": {"type": "doc", "content": [{"type": "heading", "attrs": {"level": 1}, "content": [{"type": "text", "text": "Earth"}]}]}}`)})
	return &Site{Builder: &Builder{Content: c, Manifest: demoManifest(t)}, Engine: engine, Mode: Public, Markdown: &markdown.Writer{Blocks: reg}}
}

func getAccept(h http.Handler, path, accept string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Accept", accept)
	h.ServeHTTP(rec, r)
	return rec
}

func TestSiteAnswersMarkdownWithoutTheEngine(t *testing.T) {
	engine := &stubEngine{err: ErrUnavailable}
	site := markdownSite(t, engine)
	rec := getAccept(site, "/blog/doc", "text/markdown")
	if rec.Code != http.StatusOK || rec.Body.String() != "# x\n\n# Earth\n" || rec.Header().Get("Content-Type") != "text/markdown; charset=utf-8" ||
		rec.Header().Get("Vary") != "Accept" || engine.seen.Template != "" {
		t.Errorf("%d %v %q (engine saw %q)", rec.Code, rec.Header(), rec.Body, engine.seen.Template)
	}
	if rec := getAccept(site, "/blog/hello", "text/markdown"); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "# Hello") {
		t.Errorf("an entry without blocks: %d %q", rec.Code, rec.Body)
	}
	if rec := getAccept(site, "/blog/doc", "text/html"); rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Vary") != "Accept" {
		t.Errorf("HTML still goes to the engine: %d %v", rec.Code, rec.Header())
	}
	if rec := getAccept(site, "/nowhere", "text/markdown"); rec.Code != http.StatusNotFound || rec.Body.String() != notFoundMarkdown {
		t.Errorf("a 404 is Markdown too, without the engine: %d %q", rec.Code, rec.Body)
	}
}

func TestHeadlessSiteServesMarkdownOnly(t *testing.T) {
	site := markdownSite(t, nil)
	if rec := getAccept(site, "/blog/doc", "text/markdown"); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "# x\n\n# Earth") {
		t.Errorf("Markdown: %d %q", rec.Code, rec.Body)
	}
	if rec := getAccept(site, "/blog/doc", "text/html"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "This page does not exist.") {
		t.Errorf("HTML: %d %s", rec.Code, rec.Body)
	}
	site.Mode = Preview
	if rec := getAccept(site, "/blog/doc", "text/html"); !strings.Contains(rec.Body.String(), "headless") {
		t.Errorf("preview explains: %s", rec.Body)
	}
}

func TestMarkdownOfUnreadableFields(t *testing.T) {
	site := markdownSite(t, nil)
	c := site.Builder.Content.(*fakeContent)
	c.entries = append(c.entries, content.Entry{ID: "a4", Collection: "articles", Slug: "list", Locale: "en", Status: "published", Data: json.RawMessage(`[1]`)})
	if rec := getAccept(site, "/blog/list", "text/markdown"); rec.Code != http.StatusInternalServerError {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}
