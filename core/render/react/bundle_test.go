package react

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/pagecache"
)

// Spec: ADR-0039. The demo theme's real server bundle (npm run build:server in admin/) under the
// supervisor, through the whole site handler.

const demoBundle = "../../../themes/demo/server/renderer.cjs"

func startDemo(t testing.TB, mutate func(*Config)) *Engine {
	t.Helper()
	node := nodeBinary(t)
	if _, err := os.Stat(demoBundle); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("the demo bundle must be built in CI: %v", err)
		}
		t.Skip("the demo bundle is not built: npm run build:server in admin/")
	}
	cfg := Config{Node: node, Bundle: demoBundle, Theme: render.ThemeRef{Name: "demo", Version: "0.1.0"}, Logger: slog.New(slog.DiscardHandler)}
	if mutate != nil {
		mutate(&cfg)
	}
	e, err := Start(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

// articles serves one published entry with a block document.
type articles struct{ fields string }

func (articles) Collections(context.Context) ([]content.Collection, error) {
	return []content.Collection{{Handle: "articles", URLPattern: "/blog/{slug}"}}, nil
}

func (a articles) Entries(_ context.Context, collection string, p content.QueryParams) (content.Page, error) {
	var filter map[string]map[string]string
	if err := json.Unmarshal([]byte(p.Filter), &filter); err != nil {
		return content.Page{}, err
	}
	if collection != "articles" || filter["slug"]["eq"] != "hello" {
		return content.Page{}, nil
	}
	return content.Page{Entries: []content.Entry{{ID: "a1", Collection: "articles", Slug: "hello", Locale: "en", Status: "published", Data: json.RawMessage(a.fields)}}}, nil
}

const helloFields = `{"title": "Earth <houses>", "body": {"type": "doc", "content": [
	{"type": "section", "attrs": {"style": {"color": {"background": "ink"}}}, "content": [
		{"type": "hero", "attrs": {"headline": "Build", "ctaLabel": "Visit", "ctaUrl": "https://example.test/v"}},
		{"type": "paragraph", "content": [{"type": "text", "text": "Raw & local", "marks": [{"type": "link", "attrs": {"href": "javascript:alert(1)"}}]}]}]}]}}`

func TestDemoThemePagesThroughTheSiteHandler(t *testing.T) {
	e := startDemo(t, nil)
	manifest, err := render.LoadManifest(os.DirFS("../../../themes/demo"), "theme.json")
	if err != nil {
		t.Fatal(err)
	}
	themeStyles, err := render.LoadStyles(os.DirFS("../../../themes/demo"), manifest)
	if err != nil {
		t.Fatal(err)
	}
	site := &render.Site{Builder: &render.Builder{Content: articles{helloFields}, Manifest: manifest, Styles: themeStyles}, Engine: e, Mode: render.Public}
	rec := httptest.NewRecorder()
	site.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/blog/hello", nil))
	body := rec.Body.String()
	for _, want := range []string{
		"<title>Earth &lt;houses&gt;</title>",
		"<h1>Earth &lt;houses&gt;</h1>",
		`class="rubrel-block rubrel-block-section rubrel-bg-ink"`,
		`<link rel="stylesheet" href="` + themeStyles.Sheet.URL() + `">`,
		`<section class="hero rubrel-block-hero" data-full-width="false"><h2>Build</h2><a href="https://example.test/v">Visit</a></section>`,
		"<p>Raw &amp; local</p>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in %s", want, body)
		}
	}
	if rec.Code != http.StatusOK || strings.Contains(body, "javascript:") {
		t.Errorf("%d, unsafe link in %s", rec.Code, body)
	}
	if rec := get(site, "/"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>Rubrel</title>") {
		t.Errorf("home: %d %s", rec.Code, rec.Body)
	}
	if rec := get(site, "/nowhere"); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Page not found") {
		t.Errorf("the theme's 404 page: %d %s", rec.Code, rec.Body)
	}
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestDemoBundleReportsMissingTemplatesAndUnderstandsOnlyItsTheme(t *testing.T) {
	e := startDemo(t, nil)
	if _, err := e.Render(t.Context(), render.View{Template: "archive"}); !errors.Is(err, render.ErrNoTemplate) {
		t.Errorf("%v", err)
	}
	// A bundle built for another theme or version is refused at startup.
	cfg := Config{Node: nodeBinary(t), Bundle: demoBundle, Theme: render.ThemeRef{Name: "demo", Version: "9.9.9"}, HandshakeTimeout: time.Second, Logger: slog.New(slog.DiscardHandler)}
	if e, err := Start(t.Context(), cfg); err == nil {
		_ = e.Close()
		t.Error("started with another version")
	}
}

// With Node stopped, cached pages stay up and the others get the clear 503 (rendering plan, milestone 9).
func TestCachedPagesSurviveTheRendererStopping(t *testing.T) {
	e := startDemo(t, nil)
	manifest, err := render.LoadManifest(os.DirFS("../../../themes/demo"), "theme.json")
	if err != nil {
		t.Fatal(err)
	}
	site := &render.Site{Builder: &render.Builder{Content: articles{helloFields}, Manifest: manifest}, Engine: e, Mode: render.Public, Cache: pagecache.New(pagecache.Config{})}
	if rec := get(site, "/blog/hello"); rec.Code != http.StatusOK || rec.Header().Get("X-Rubrel-Cache") != "miss" {
		t.Fatalf("first: %d %v", rec.Code, rec.Header())
	}
	if err := e.Close(); err != nil { // every Node process is gone
		t.Fatal(err)
	}
	rec := get(site, "/blog/hello")
	if rec.Code != http.StatusOK || rec.Header().Get("X-Rubrel-Cache") != "hit" || !strings.Contains(rec.Body.String(), "Build") {
		t.Errorf("a cached page stays up: %d %v", rec.Code, rec.Header())
	}
	if rec := get(site, "/"); rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "5" || !strings.Contains(rec.Body.String(), "try again") {
		t.Errorf("an uncached page gets the 503: %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}
