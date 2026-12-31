package render

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/content"
)

// The rendering interface of ADR 0038 (rendering plan, milestone 6): a view resolved by Go, pure
// engines, typed errors mapped by the site, cache tags recorded by the view builder.

// fakeContent serves collections and entries from memory, applying the eq filters the builder sends.
type fakeContent struct {
	collections []content.Collection
	entries     []content.Entry
	err         error
	queries     []content.QueryParams
	mu          sync.Mutex // the cache refreshes pages in the background
}

func (f *fakeContent) Collections(context.Context) ([]content.Collection, error) {
	return f.collections, f.err
}

func (f *fakeContent) Entries(_ context.Context, collection string, p content.QueryParams) (content.Page, error) {
	f.mu.Lock()
	f.queries = append(f.queries, p)
	f.mu.Unlock()
	var filter map[string]map[string]string
	if err := json.Unmarshal([]byte(p.Filter), &filter); err != nil {
		return content.Page{}, err
	}
	if filter["slug"]["eq"] == "bad-query" {
		return content.Page{}, &content.QueryError{}
	}
	if filter["slug"]["eq"] == "broken" {
		return content.Page{}, errors.New("database down")
	}
	var page content.Page
	for _, e := range f.entries {
		system := map[string]string{"slug": e.Slug, "locale": e.Locale, "status": e.Status}
		match := e.Collection == collection && (!p.Published || e.Status == content.Published)
		for field, ops := range filter {
			match = match && system[field] == ops["eq"]
		}
		if match {
			page.Entries = append(page.Entries, e)
		}
	}
	page.Entries = page.Entries[min(p.Offset, len(page.Entries)):]
	if p.PageSize > 0 {
		page.Entries = page.Entries[:min(p.PageSize, len(page.Entries))]
	}
	return page, nil
}

func demoManifest(t *testing.T) *Manifest {
	t.Helper()
	m, err := LoadManifest(os.DirFS("../../themes/demo"), "theme.json")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func sampleContent() *fakeContent {
	return &fakeContent{
		collections: []content.Collection{
			{Handle: "pages", URLPattern: ""},
			{Handle: "broken-pattern", URLPattern: "blog/{slug}"},
			{Handle: "news", URLPattern: "/{locale}/news/{slug}"},
			{Handle: "articles", URLPattern: "/blog/{slug}"},
			{Handle: "notes", URLPattern: "/blog/{slug}"},
		},
		entries: []content.Entry{
			{ID: "a1", Collection: "articles", Slug: "hello", Locale: "en", Status: "published", SchemaVersion: 2,
				Data: json.RawMessage(`{"title": "Hello <script>alert(1)</script>"}`)},
			{ID: "a2", Collection: "articles", Slug: "draft", Locale: "en", Status: "draft"},
			{ID: "n1", Collection: "notes", Slug: "note", Locale: "en", Status: "published", Data: json.RawMessage(`{}`)},
			{ID: "f1", Collection: "news", Slug: "bonjour", Locale: "fr", Status: "published"},
		},
	}
}

func TestBuildResolvesEntriesByURLPattern(t *testing.T) {
	c := sampleContent()
	b := &Builder{Content: c, Manifest: demoManifest(t)}
	built, err := b.Build(t.Context(), Request{Path: "/blog/hello", Mode: Public, Nonce: "n"})
	if err != nil {
		t.Fatal(err)
	}
	v := built.View
	if v.Template != "entry" || v.Entry.ID != "a1" || v.Entry.URL != "/blog/hello" || v.Theme.Name != "demo" ||
		v.Nonce != "n" || v.Mode != Public || v.Site.DefaultLocale != "en" || v.Entry.SchemaVersion != 2 {
		t.Errorf("view %+v, entry %+v", v, v.Entry)
	}
	if got := built.Tags.List(); !slices.Equal(got, []string{"collection:articles", "collections", "entry:a1", "lookup:articles:en:hello"}) {
		t.Errorf("tags %v", got)
	}
	// A path of the same shape owned by the next collection: the first one was looked in, too.
	if built, err := b.Build(t.Context(), Request{Path: "/blog/note", Mode: Public}); err != nil || built.View.Entry.ID != "n1" ||
		!slices.Equal(built.Tags.List(), []string{"collection:articles", "collection:notes", "collections", "entry:n1", "lookup:articles:en:note", "lookup:notes:en:note"}) {
		t.Errorf("second collection: %+v, %v, %v", built.View.Entry, err, built.Tags.List())
	}
	if got := ChangeTags(content.Change{Collection: "articles", EntryID: "a1", Slug: "hello", Locale: "en"}); !slices.Equal(got, []string{"entry:a1", "lookup:articles:en:hello"}) {
		t.Errorf("entry change: %v", got)
	}
	if got := ChangeTags(content.Change{Collection: "articles"}); !slices.Equal(got, []string{"collection:articles", "collections"}) {
		t.Errorf("collection change: %v", got)
	}
	built, err = b.Build(t.Context(), Request{Path: "/fr/news/bonjour", Mode: Public})
	if err != nil || built.View.Locale != "fr" || string(built.View.Entry.Fields) != "{}" {
		t.Errorf("locale placeholder, and missing data as an empty object: %+v, %v", built.View, err)
	}
}

func TestDraftsAreOnlyVisibleInPreview(t *testing.T) {
	b := &Builder{Content: sampleContent(), Manifest: demoManifest(t)}
	if _, err := b.Build(t.Context(), Request{Path: "/blog/draft", Mode: Public}); !errors.Is(err, ErrNotFound) {
		t.Errorf("public draft: %v", err)
	}
	built, err := b.Build(t.Context(), Request{Path: "/blog/draft", Mode: Preview})
	if err != nil || built.View.Entry.Status != "draft" {
		t.Errorf("preview draft: %+v, %v", built.View.Entry, err)
	}
}

func TestBuildHomeNotFoundAndFailures(t *testing.T) {
	m := demoManifest(t)
	b := &Builder{Content: sampleContent(), Manifest: m}
	if built, err := b.Build(t.Context(), Request{Path: "/", Mode: Public}); err != nil || built.View.Template != "home" || built.View.Entry != nil {
		t.Errorf("home: %+v, %v", built.View, err)
	}
	for _, path := range []string{"/nowhere", "/blog/missing", "/blog/bad-query", "/blog/hello/extra"} {
		if _, err := b.Build(t.Context(), Request{Path: path, Mode: Public}); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v, want ErrNotFound", path, err)
		}
	}
	if _, err := b.Build(t.Context(), Request{Path: "/blog/broken", Mode: Public}); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("a content failure is not a 404: %v", err)
	}
	b.Content = &fakeContent{err: errors.New("down")}
	if _, err := b.Build(t.Context(), Request{Path: "/blog/hello", Mode: Public}); err == nil {
		t.Error("a failure listing collections is an error")
	}
	bare := &Builder{Content: sampleContent(), Manifest: &Manifest{Name: "bare", Version: "1.0.0", Engine: EngineReact}}
	if _, err := bare.Build(t.Context(), Request{Path: "/", Mode: Public}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no home template: %v", err)
	}
	if _, err := bare.Build(t.Context(), Request{Path: "/blog/hello", Mode: Public}); !errors.Is(err, ErrNoTemplate) {
		t.Errorf("no entry template: %v", err)
	}
}

func TestTemplateFallback(t *testing.T) {
	m := &Manifest{Templates: map[string]Template{"entry/articles": {}, "entry": {}}}
	if got, _ := m.EntryTemplate(content.Collection{Handle: "articles"}); got != "entry/articles" {
		t.Errorf("got %s", got)
	}
	if got, _ := m.EntryTemplate(content.Collection{Handle: "notes"}); got != "entry" {
		t.Errorf("got %s", got)
	}
}

// stubEngine records the view and returns a fixed page or error.
type stubEngine struct {
	page Page
	err  error
	wait bool
	seen View
}

// Spec: F-CONT-06, ADR-0082: a term page may have a template of its own; a theme without one shows it as an entry.
func TestTheTemplateOfATerm(t *testing.T) {
	topics := content.Collection{Handle: "topics", Classification: true}
	for _, c := range []struct{ templates, want string }{
		{`"entry": {}`, "entry"},
		{`"entry": {}, "term": {}`, "term"},
		{`"entry": {}, "term": {}, "entry/topics": {}`, "entry/topics"},
		{`"entry": {}, "term": {}, "entry/topics": {}, "term/topics": {}`, "term/topics"},
	} {
		m, err := ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "react", "templates": {`+c.templates+`}}`))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := m.EntryTemplate(topics); got != c.want {
			t.Errorf("%s: %q, want %q", c.templates, got, c.want)
		}
		if got, _ := m.EntryTemplate(content.Collection{Handle: "notes"}); got != "entry" {
			t.Errorf("%s: an entry that is no term has %q", c.templates, got)
		}
	}
}

func (s *stubEngine) Render(ctx context.Context, v View) (Page, error) {
	s.seen = v
	if s.wait {
		<-ctx.Done()
	}
	return s.page, s.err
}

func get(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestSiteWritesTheDocumentWithANonce(t *testing.T) {
	engine := &stubEngine{page: Page{Head: Head{Title: `A "title" <b>`, Meta: []Meta{{Name: "description", Content: `x" onload="y`}}}, Body: []byte("<p>body</p>")}}
	site := &Site{Builder: &Builder{Content: sampleContent(), Manifest: demoManifest(t)}, Engine: engine, Mode: Public}
	rec := get(site, http.MethodGet, "/blog/hello")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if engine.seen.Nonce == "" || !strings.Contains(csp, "'nonce-"+engine.seen.Nonce+"'") || !strings.Contains(csp, "default-src 'none'") ||
		!strings.Contains(csp, "; img-src 'self' data:; media-src 'self'; ") {
		t.Errorf("CSP %q, nonce %q", csp, engine.seen.Nonce)
	}
	for _, want := range []string{`<html lang="en">`, "<title>A &#34;title&#34; &lt;b&gt;</title>", `content="x&#34; onload=&#34;y"`, "<body><p>body</p></body>"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	if strings.Contains(body, "noindex") || rec.Header().Get("X-Robots-Tag") != "" {
		t.Error("public pages are indexable")
	}
	if again := get(site, http.MethodGet, "/blog/hello"); engine.seen.Nonce == "" || strings.Contains(again.Header().Get("Content-Security-Policy"), "'nonce-"+"'") {
		t.Error("every request gets a nonce")
	}
	engine.page.Status = http.StatusGone
	if rec := get(site, http.MethodHead, "/blog/hello"); rec.Code != http.StatusGone {
		t.Errorf("the engine sets the status: %d", rec.Code)
	}
}

func TestSiteNotFound(t *testing.T) {
	engine := &stubEngine{page: Page{Body: []byte("<p>custom 404</p>")}}
	site := &Site{Builder: &Builder{Content: sampleContent(), Manifest: demoManifest(t)}, Engine: engine, Mode: Public}
	rec := get(site, http.MethodGet, "/nowhere")
	if rec.Code != http.StatusNotFound || engine.seen.Template != "404" || !strings.Contains(rec.Body.String(), "custom 404") {
		t.Errorf("theme 404: %d %q %s", rec.Code, engine.seen.Template, rec.Body)
	}
	bare := &Site{Builder: &Builder{Content: sampleContent(), Manifest: &Manifest{Name: "bare", Version: "1.0.0"}}, Engine: engine, Mode: Public}
	if rec := get(bare, http.MethodGet, "/nowhere"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "This page does not exist.") {
		t.Errorf("Go 404: %d %s", rec.Code, rec.Body)
	}
	if rec := get(site, http.MethodPost, "/blog/hello"); rec.Code != http.StatusNotFound {
		t.Errorf("POST: %d", rec.Code)
	}
}

type failureCase struct {
	engine  *stubEngine
	status  int
	retry   bool
	preview string
}

// TestSiteMapsEngineErrors: what a visitor sees when rendering fails (ADR 0038): in public mode
// never the cause; in preview the cause, for the theme author.
func TestSiteMapsEngineErrors(t *testing.T) {
	cases := map[string]failureCase{
		"unavailable": {&stubEngine{err: ErrUnavailable}, http.StatusServiceUnavailable, true, "The site renderer is not responding"},
		"timeout":     {&stubEngine{wait: true}, http.StatusServiceUnavailable, true, "render timed out"},
		"block":       {&stubEngine{err: &BlockError{BlockID: "b7", BlockType: "hero", Cause: errors.New("boom")}}, http.StatusInternalServerError, false, "block b7 (hero) failed to render: boom"},
		"other":       {&stubEngine{err: errors.New("secret detail")}, http.StatusInternalServerError, false, "secret detail"},
	}
	for name, c := range cases {
		checkFailure(t, name, c, Public)
		checkFailure(t, name, c, Preview)
	}
	noTemplate := &Site{Builder: &Builder{Content: sampleContent(), Manifest: &Manifest{Name: "bare", Version: "1.0.0"}}, Engine: &stubEngine{}, Mode: Preview}
	if rec := get(noTemplate, http.MethodGet, "/blog/hello"); rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "no template: entry/articles or entry") {
		t.Errorf("missing template: %d %s", rec.Code, rec.Body)
	}
}

func checkFailure(t *testing.T, name string, c failureCase, mode Mode) {
	t.Helper()
	site := &Site{Builder: &Builder{Content: sampleContent(), Manifest: demoManifest(t)}, Engine: c.engine, Mode: mode, Deadline: 10 * time.Millisecond}
	rec := get(site, http.MethodGet, "/blog/hello")
	body := rec.Body.String()
	if rec.Code != c.status || (rec.Header().Get("Retry-After") != "") != c.retry {
		t.Errorf("%s %s: %d %v", name, mode, rec.Code, rec.Header())
	}
	if mode == Public && (strings.Contains(body, "secret") || strings.Contains(body, "b7")) {
		t.Errorf("%s: the public page tells the cause: %s", name, body)
	}
	if mode == Preview && (!strings.Contains(body, c.preview) || rec.Header().Get("X-Robots-Tag") != "noindex" || !strings.Contains(body, `content="noindex"`)) {
		t.Errorf("%s: the preview does not explain %q: %s", name, c.preview, body)
	}
}

func TestBlockErrorUnwraps(t *testing.T) {
	cause := errors.New("boom")
	if !errors.Is(&BlockError{Cause: cause}, cause) {
		t.Error("BlockError wraps its cause")
	}
	page, err := EngineFunc(func(context.Context, View) (Page, error) { return Page{Status: 201}, nil }).Render(t.Context(), View{})
	if err != nil || page.Status != 201 {
		t.Error("EngineFunc")
	}
}
