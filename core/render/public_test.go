package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// Spec: F-SEO-01, F-SEO-02, ADR-0022, ADR-0051: what Go writes for search engines and agents around
// a theme's pages: the home and index pages, the head, redirects and Markdown on every page.

// headEngine echoes a head of its own, so that what Go replaces shows.
type headEngine struct{ description string }

func (e headEngine) Render(_ context.Context, v View) (Page, error) {
	head := Head{Title: "engine title", Meta: []Meta{{Name: "theme-color", Content: "#fff"}}}
	if e.description != "" {
		head.Meta = append(head.Meta, Meta{Name: "description", Content: e.description})
	}
	return Page{Head: head, Body: []byte("<main>" + v.Template + "</main>")}, nil
}

func publicSite(t *testing.T, articles int) (*Site, *fakeContent) {
	t.Helper()
	reg, err := blocks.Core()
	if err != nil {
		t.Fatal(err)
	}
	c := &fakeContent{collections: []content.Collection{
		{Handle: "drafts", Name: "Drafts"},
		{Handle: "articles", Name: "Articles", URLPattern: "/blog/{slug}", Sort: content.SortByDate},
		{Handle: "news", Name: "News", URLPattern: "/{locale}/news/{slug}", Sort: content.SortManual},
		{Handle: "pages", Name: "Pages", URLPattern: "/{slug}", Sort: content.SortManual},
	}}
	for i := range articles {
		c.entries = append(c.entries, content.Entry{ID: fmt.Sprint("a", i), Collection: "articles", Slug: fmt.Sprint("post-", i), Locale: "en",
			Status: content.Published, Data: json.RawMessage(fmt.Sprintf(`{"title": "Post %d [x]"}`, i))})
	}
	c.entries = append(c.entries,
		content.Entry{ID: "p1", Collection: "pages", Slug: "about", Locale: "en", Status: content.Published,
			Data: json.RawMessage(`{"title": "About", "seo": {"title": "About us", "description": "Who </script> we are", "canonical": "/company", "noindex": true}}`)},
		content.Entry{ID: "p2", Collection: "pages", Slug: "syndicated", Locale: "en", Status: content.Published,
			Data: json.RawMessage(`{"seo": {"canonical": "https://elsewhere.example/post"}}`)})
	return &Site{Builder: &Builder{Content: c, Manifest: demoManifest(t), SiteURL: "https://site.example"}, Engine: headEngine{},
		Mode: Public, Markdown: &markdown.Writer{Blocks: reg}}, c
}

func wants(t *testing.T, rec *httptest.ResponseRecorder, status int, parts ...string) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	for _, p := range parts {
		if !strings.Contains(rec.Body.String(), p) {
			t.Errorf("%q missing from %s", p, rec.Body)
		}
	}
}

func TestHomeAndIndexPages(t *testing.T) {
	site, c := publicSite(t, 45)
	site.Builder.Info = func(context.Context) (SiteInfo, error) {
		return SiteInfo{Title: "My site", Description: "About the site"}, nil
	}
	wants(t, getAccept(site, "/", "text/html"), http.StatusOK, "<title>My site</title>", `<link rel="canonical" href="https://site.example/">`,
		`"@type":"WebSite"`, `<meta name="description" content="About the site">`)
	wants(t, getAccept(site, "/", "text/markdown"), http.StatusOK, "# My site\n\nAbout the site\n", `- [Post 0 \[x\]](https://site.example/blog/post-0)`)

	wants(t, getAccept(site, "/blog", "text/html"), http.StatusOK, "<title>Articles</title>", `"@type":"CollectionPage"`, "<main>index</main>")
	first := getAccept(site, "/blog", "text/markdown")
	wants(t, first, http.StatusOK, "# Articles", "[Older entries](https://site.example/blog/page/2)", "/blog/post-19)")
	if strings.Contains(first.Body.String(), "/blog/post-20)") || strings.Contains(first.Body.String(), "Newer entries") {
		t.Errorf("page 1 lists twenty entries: %s", first.Body)
	}
	last := getAccept(site, "/blog/page/3", "text/markdown")
	wants(t, last, http.StatusOK, "[Newer entries](https://site.example/blog/page/2)", "/blog/post-44)")
	if strings.Contains(last.Body.String(), "Older") {
		t.Errorf("the last page has no next one: %s", last.Body)
	}
	wants(t, getAccept(site, "/blog/page/2", "text/markdown"), http.StatusOK, "[Newer entries](https://site.example/blog)")
	for _, path := range []string{"/blog/page/1", "/blog/page/4", "/blog/page/02", "/blog/page/x", "/blog/page/9999", "/page/2", "/drafts"} {
		if rec := getAccept(site, path, "text/html"); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	// A localized index lists its locale's entries, and is a page even when empty. "news" is sorted by
	// hand, so it asks for its own order (the empty sort) instead of the newest change.
	c.queries = nil
	wants(t, getAccept(site, "/fr/news", "text/markdown"), http.StatusOK, "# News\n")
	if len(c.queries) != 1 || !strings.Contains(c.queries[0].Filter, `"fr"`) || !c.queries[0].Published || c.queries[0].Sort != "" {
		t.Errorf("queries %+v", c.queries)
	}
	// Without a name, the home page keeps the engine's title and says nothing of itself.
	site.Builder.Info, site.Builder.SiteURL = nil, ""
	rec := getAccept(site, "/", "text/html")
	wants(t, rec, http.StatusOK, "<title>engine title</title>")
	if strings.Contains(rec.Body.String(), "canonical") || strings.Contains(rec.Body.String(), "ld+json") {
		t.Errorf("no address without a site URL: %s", rec.Body)
	}
	wants(t, getAccept(site, "/", "text/markdown"), http.StatusOK, "# Home\n", "(/blog/post-0)")
}

func TestHeadOfEntryPages(t *testing.T) {
	site, _ := publicSite(t, 1)
	wants(t, getAccept(site, "/about", "text/html"), http.StatusOK, "<title>About us</title>",
		`<meta name="theme-color" content="#fff">`, `<meta name="description" content="Who &lt;/script&gt; we are">`,
		`<meta name="robots" content="noindex">`, `<link rel="canonical" href="https://site.example/company">`,
		`<meta property="og:title" content="About us">`, `"description":"Who \u003c/script\u003e we are"`, `"@type":"WebPage"`)
	wants(t, getAccept(site, "/syndicated", "text/html"), http.StatusOK, `href="https://elsewhere.example/post"`, `"name":"syndicated"`)
	site.Engine = headEngine{description: "from the theme"}
	post := getAccept(site, "/blog/post-0", "text/html")
	wants(t, post, http.StatusOK, "<title>engine title</title>", `<meta name="description" content="from the theme">`,
		`"@type":"Article"`, `<meta property="og:type" content="article">`, `href="https://site.example/blog/post-0"`)
	// The theme's description gives way to the entry's.
	if rec := getAccept(site, "/about", "text/html"); strings.Contains(rec.Body.String(), "from the theme") {
		t.Errorf("two descriptions: %s", rec.Body)
	}
	site.Builder.SiteURL = ""
	wants(t, getAccept(site, "/about", "text/html"), http.StatusOK, `href="/company"`)
	wants(t, getAccept(site, "/nowhere", "text/html"), http.StatusNotFound, `<meta name="robots" content="noindex">`)
}

// F-EXT-03: the last word on the title and description of a page is escaped like any other text.
func TestTheMetaOfAnEntryCanBeChanged(t *testing.T) {
	site, _ := publicSite(t, 1)
	site.Builder.EntryMeta = func(_ context.Context, m EntryMeta, p EntryPage) EntryMeta {
		return EntryMeta{Title: m.Title + " <" + p.Collection + " " + p.Slug + " " + p.Locale + ">", Description: p.ID + " at " + p.URL}
	}
	wants(t, getAccept(site, "/about", "text/html"), http.StatusOK, "<title>About us &lt;pages about en&gt;</title>",
		`<meta name="description" content="p1 at /about">`, `"description":"p1 at /about"`)
}

type redirects map[string]string

func (r redirects) Redirect(_ context.Context, path string) (string, int, error) {
	if path == "/failing" {
		return "", 0, errors.New("database down")
	}
	if to, ok := r[path]; ok {
		return to, http.StatusMovedPermanently, nil
	}
	return "", 0, nil
}

func TestPathsWithoutAPage(t *testing.T) {
	site, _ := publicSite(t, 1)
	site.Redirects = redirects{"/old": "/blog/post-0", "/accent": "/é t", "/blog/post-0": "/never"}
	rec := getAccept(site, "/old", "text/html")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/blog/post-0" {
		t.Errorf("%d %v", rec.Code, rec.Header())
	}
	if rec := getAccept(site, "/accent", "text/markdown"); rec.Header().Get("Location") != "/%C3%A9%20t" {
		t.Errorf("the target is escaped: %v", rec.Header())
	}
	if rec := getAccept(site, "/blog/post-0", "text/html"); rec.Code != http.StatusOK {
		t.Errorf("a redirect never hides a page: %d", rec.Code)
	}
	if rec := getAccept(site, "/failing", "text/html"); rec.Code != http.StatusInternalServerError {
		t.Errorf("%d", rec.Code)
	}
	if rec := getAccept(site, "/gone", "text/markdown"); rec.Code != http.StatusNotFound || rec.Body.String() != notFoundMarkdown {
		t.Errorf("%d %q", rec.Code, rec.Body)
	}
	site.Mode = Preview
	if rec := getAccept(site, "/old", "text/html"); rec.Code != http.StatusNotFound {
		t.Errorf("a preview redirects nowhere: %d", rec.Code)
	}
}

func TestListFailures(t *testing.T) {
	site, c := publicSite(t, 1)
	down := errors.New("database down")
	site.Builder.Info = func(context.Context) (SiteInfo, error) { return SiteInfo{}, down }
	if rec := getAccept(site, "/", "text/html"); rec.Code != http.StatusInternalServerError {
		t.Errorf("site name: %d", rec.Code)
	}
	site.Builder.Info = nil
	c.err = down
	if _, err := site.Builder.Build(t.Context(), Request{Path: "/", Mode: Public}); !errors.Is(err, down) {
		t.Errorf("collections: %v", err)
	}
	c.err = nil
	failing := &Builder{Content: brokenLists{c}, Manifest: site.Builder.Manifest}
	for _, path := range []string{"/", "/blog"} {
		if _, err := failing.Build(t.Context(), Request{Path: path, Mode: Public}); !errors.Is(err, errBroken) {
			t.Errorf("%s: %v", path, err)
		}
	}
	// An entry page whose stored data is no object has no Markdown.
	c.entries = []content.Entry{{ID: "x", Collection: "articles", Slug: "x", Locale: "en", Status: content.Published, Data: json.RawMessage(`[]`)}}
	if rec := getAccept(site, "/blog/x", "text/markdown"); rec.Code != http.StatusInternalServerError {
		t.Errorf("%d", rec.Code)
	}
	bare, err := ParseManifest("theme.json", []byte(`{"name": "bare", "version": "1.0.0", "engine": "react"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/blog"} {
		if _, err := (&Builder{Content: c, Manifest: bare}).Build(t.Context(), Request{Path: path, Mode: Public}); !errors.Is(err, ErrNotFound) {
			t.Errorf("a theme without the template, %s: %v", path, err)
		}
	}
}

var errBroken = errors.New("broken")

// brokenLists fails the queries of lists, not those for one entry.
type brokenLists struct{ *fakeContent }

func (b brokenLists) Entries(ctx context.Context, collection string, p content.QueryParams) (content.Page, error) {
	if p.Sort != "" {
		return content.Page{}, errBroken
	}
	return b.fakeContent.Entries(ctx, collection, p)
}

func TestTemplatesOfIndexPages(t *testing.T) {
	m, err := ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "react", "templates": {"index/news": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if name, ok := m.IndexTemplate("news"); name != "index/news" || !ok {
		t.Errorf("%q %v", name, ok)
	}
	if _, ok := m.IndexTemplate("articles"); ok {
		t.Error("no index for articles")
	}
	headless := &Manifest{Engine: EngineHeadless}
	if name, ok := headless.IndexTemplate("x"); name != "index" || !ok || !headless.Serves("home") {
		t.Errorf("%q %v", name, ok)
	}
}

func TestMarkdownOfOddPages(t *testing.T) {
	site, _ := publicSite(t, 0)
	broken := Built{View: View{Entry: &EntryView{Fields: json.RawMessage(`[]`)}}}
	if _, err := site.respond(t.Context(), broken, http.StatusOK, true); err == nil {
		t.Error("fields that are no object have no Markdown")
	}
	for fields, want := range map[string]string{`{}`: "", `{"title": 3}`: "", `{"title": "a*b"}`: "# a\\*b\n"} {
		if got, err := site.entryMarkdown(&EntryView{Fields: json.RawMessage(fields)}); err != nil || got != want {
			t.Errorf("%s: %q, %v", fields, got, err)
		}
	}
	got := site.listMarkdown(&ListView{Title: "T", Items: []ListItem{{Title: "A", URL: "/a", Description: "why"}}})
	if !strings.Contains(got, "- [A](https://site.example/a): why\n") {
		t.Errorf("%q", got)
	}
	for pattern, want := range map[string]bool{"/{locale}/{slug}": true, "/blog/{slug}": false} {
		if p, ok := ParsePattern(pattern); !ok || p.Localized() != want {
			t.Errorf("%s: localized %v", pattern, !want)
		}
	}
}

// Spec: F-IA-09, ADR-0099: a page tells machines what a model wrote in it, unless the site turned that off.
func TestPagesTellWhatAIWrote(t *testing.T) {
	site, c := publicSite(t, 0)
	c.entries = append(c.entries, content.Entry{ID: "p3", Collection: "pages", Slug: "helped", Locale: "en", Status: content.Published,
		Data: json.RawMessage(`{"title":"Helped","seo":{"description":"D"},"_ai":{"marks":[{"on":"seo.description","at":"2027-01-01T00:00:00Z"},{"on":"title","at":"2027-01-01T00:00:00Z"}]}}`)})
	const meta, source = `<meta name="ai-generated" content="seo.description title">`, `"digitalSourceType":"https://schema.org/CompositeWithTrainedAlgorithmicMediaDigitalSource"`
	wants(t, getAccept(site, "/helped", "text/html"), http.StatusOK, meta, source)
	wants(t, getAccept(site, "/helped", "text/markdown"), http.StatusOK, "# Helped\n\nWritten in part by AI: title.\n")
	if page := getAccept(site, "/about", "text/html"); strings.Contains(page.Body.String(), "ai-generated") {
		t.Errorf("a page without a mark: %s", page.Body)
	}
	info := SiteInfo{HideAI: true}
	var down error
	site.Builder.Info = func(context.Context) (SiteInfo, error) { return info, down }
	for _, accept := range []string{"text/html", "text/markdown"} {
		if page := getAccept(site, "/helped", accept).Body.String(); strings.Contains(page, "ai-generated") || strings.Contains(page, "digitalSource") || strings.Contains(page, "by AI") {
			t.Errorf("the site does not tell: %s", page)
		}
	}
	down = errors.New("down")
	if page := getAccept(site, "/helped", "text/html"); page.Code != http.StatusInternalServerError {
		t.Errorf("status %d", page.Code)
	}
}
