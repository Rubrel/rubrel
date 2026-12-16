package seo_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/seo"
)

// Spec: F-SEO-01, F-SEO-02, ADR-0051: redirects that stay on the site, and what crawlers and agents
// read besides the pages, on PostgreSQL.

type site struct {
	t       *testing.T
	content *content.Service
	service *seo.Service
	public  *seo.Public
	handler http.Handler
}

func newSite(t *testing.T) *site {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	cache := pagecache.New(pagecache.Config{})
	store := postgres.NewSEO(db)
	s := &site{t: t, service: &seo.Service{Store: store, OnChange: func() { cache.Purge(seo.Tag) }}}
	s.content = content.NewService(store.Repository, content.WithOnChange(func(_ context.Context, c content.Change) { cache.Purge(render.ChangeTags(c)...) }))
	manifest, err := render.ParseManifest("theme.json", []byte(`{"name": "demo", "version": "1.0.0", "engine": "react", "templates": {"home": {}, "index": {}}}`))
	if err != nil {
		t.Fatal(err)
	}
	s.public = &seo.Public{Service: s.service, Manifest: manifest, SiteURL: "https://site.example", Cache: cache}
	s.handler = s.public.Routes(http.NotFoundHandler())
	for _, c := range []content.Collection{
		{Handle: "articles", Name: "Articles", URLPattern: "/blog/{slug}"},
		{Handle: "news", Name: "News", URLPattern: "/{locale}/news/{slug}"},
		{Handle: "pages", Name: "Pages", URLPattern: "/{slug}"},
		{Handle: "notes", Name: "Notes"},
	} {
		if _, err := s.content.CreateCollection(t.Context(), c, json.RawMessage(`{"type": "object"}`)); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s *site) publish(collection, locale, slug, data string) content.Entry {
	s.t.Helper()
	e, err := s.content.CreateEntry(s.t.Context(), content.Entry{Collection: collection, Locale: locale, Slug: slug, Data: json.RawMessage(data)})
	if err != nil {
		s.t.Fatal(err)
	}
	if e, err = s.content.Publish(s.t.Context(), collection, e.ID, content.Transition{}); err != nil {
		s.t.Fatal(err)
	}
	return e
}

func (s *site) get(path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://forged.example"+path, nil))
	return rec
}

func (s *site) save(settings string) {
	s.t.Helper()
	if _, err := s.service.SaveSettings(s.t.Context(), json.RawMessage(settings)); err != nil {
		s.t.Fatal(err)
	}
}

func locations(t *testing.T, body []byte) []string {
	t.Helper()
	var doc struct {
		Locs []string `xml:"url>loc"`
		Maps []string `xml:"sitemap>loc"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return append(doc.Locs, doc.Maps...)
}

// ADR 0085: the agents the administrator blocks by their User-Agent token are refused in robots.txt too.
func TestRobotsNamesTheBlockedAgents(t *testing.T) {
	s := newSite(t)
	s.public.Cache = nil
	s.public.Blocked = func(context.Context) ([]string, error) { return []string{"GPTBot", "CCBot"}, nil }
	body := s.get("/robots.txt").Body.String()
	if !strings.Contains(body, "\nUser-agent: GPTBot\nDisallow: /\n\nUser-agent: CCBot\nDisallow: /\n") || !strings.Contains(body, "Sitemap:") {
		t.Errorf("%s", body)
	}
	s.public.Blocked = func(context.Context) ([]string, error) { return nil, errors.New("down") }
	if rec := s.get("/robots.txt"); rec.Code != http.StatusInternalServerError {
		t.Errorf("robots.txt when the rules cannot be read = %d", rec.Code)
	}
}

func TestRobots(t *testing.T) {
	s := newSite(t)
	rec := s.get("/robots.txt")
	body := rec.Body.String()
	for _, want := range []string{"User-agent: *\nContent-Signal: search=yes, ai-train=no\nAllow: /\n", "Disallow: /admin/\n", "Disallow: /preview/\n", "Disallow: /search\n",
		"Sitemap: https://site.example/sitemap.xml\n", "# Content Signals"} {
		if !strings.Contains(body, want) {
			t.Errorf("%q missing from %s", want, body)
		}
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=300" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("%v", rec.Header())
	}
	// Saving purges what was cached.
	s.save(`{"content_signals": {"search": "", "ai_input": "no", "ai_train": ""}}`)
	if body := s.get("/robots.txt").Body.String(); !strings.Contains(body, "Content-Signal: ai-input=no\n") {
		t.Errorf("%s", body)
	}
	s.save(`{"content_signals": {"search": "", "ai_input": "", "ai_train": ""}}`)
	s.public.SiteURL = ""
	s.public.Cache = nil
	if body := s.get("/robots.txt").Body.String(); strings.Contains(body, "Content-Signal") || strings.Contains(body, "Sitemap") {
		t.Errorf("%s", body)
	}
	for _, path := range []string{"/sitemap.xml", "/sitemaps/1.xml"} {
		if rec := s.get(path); rec.Code != http.StatusNotFound {
			t.Errorf("%s without a site URL: %d", path, rec.Code)
		}
	}
}

// Other paths and methods are the site's.
func TestOtherPathsAreTheSites(t *testing.T) {
	s := newSite(t)
	for _, path := range []string{"/sitemaps/0.xml", "/sitemaps/01.xml", "/sitemaps/x.xml", "/sitemaps/1", "/other"} {
		if rec := s.get(path); rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "page not found") {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/robots.txt", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("POST: %d", rec.Code)
	}
}

func TestSitemap(t *testing.T) {
	s := newSite(t)
	if got := locations(t, s.get("/sitemap.xml").Body.Bytes()); !slices.Equal(got, []string{"https://site.example/"}) {
		t.Errorf("empty site: %v", got)
	}
	s.publish("articles", "", "first", `{"title": "First"}`)
	s.publish("articles", "fr", "premier", `{}`) // no page: the pattern has no locale
	s.publish("news", "fr", "salut", `{}`)
	s.publish("pages", "", "blog", `{}`) // takes the address of the articles index
	s.publish("pages", "", "private", `{"seo": {"noindex": true}}`)
	draft, err := s.content.CreateEntry(t.Context(), content.Entry{Collection: "articles", Slug: "draft", Data: json.RawMessage(`{}`)})
	if err != nil || draft.Slug == "" {
		t.Fatal(err)
	}
	want := []string{"https://site.example/", "https://site.example/blog", "https://site.example/fr/news",
		"https://site.example/blog/first", "https://site.example/fr/news/salut"}
	got := locations(t, s.get("/sitemap.xml").Body.Bytes())
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if rec := s.get("/sitemaps/1.xml"); rec.Code != http.StatusNotFound {
		t.Errorf("a single sitemap has no numbered files: %d", rec.Code)
	}
	// Past one file's worth, an index of numbered files that together hold everything.
	s.public.PerFile, s.public.Cache = 2, nil
	index := locations(t, s.get("/sitemap.xml").Body.Bytes())
	if !slices.Equal(index, []string{"https://site.example/sitemaps/1.xml", "https://site.example/sitemaps/2.xml"}) {
		t.Fatalf("%v", index)
	}
	var all []string
	for _, f := range index {
		all = append(all, locations(t, s.get(strings.TrimPrefix(f, "https://site.example")).Body.Bytes())...)
	}
	for _, w := range want {
		if !slices.Contains(all, w) {
			t.Errorf("%s missing from %v", w, all)
		}
	}
	if rec := s.get("/sitemaps/3.xml"); rec.Code != http.StatusNotFound {
		t.Errorf("%d", rec.Code)
	}
}

func TestLLMsTxt(t *testing.T) {
	s := newSite(t)
	if body := s.get("/llms.txt").Body.String(); !strings.HasPrefix(body, "# demo\n") || strings.Contains(body, "## ") {
		t.Errorf("%s", body)
	}
	s.publish("articles", "", "first", `{"title": "First [1]", "seo": {"description": "About it"}}`)
	s.publish("articles", "", "seo-title", `{"seo": {"title": "Chosen"}}`)
	s.publish("articles", "", "untitled", `{}`)
	s.publish("news", "fr", "salut", `{}`)
	s.publish("pages", "fr", "sans-page", `{}`)
	s.save(`{"title": "My site", "description": "A summary", "details": "### More\n\nText.", "llms_txt": true}`)
	body := s.get("/llms.txt").Body.String()
	for _, want := range []string{"# My site\n\n> A summary\n\n### More\n\nText.\n", "## Articles\n\n- [untitled](https://site.example/blog/untitled)\n",
		"- [Chosen](https://site.example/blog/seo-title)\n", `- [First \[1\]](https://site.example/blog/first): About it`, "## News\n\n- [salut](https://site.example/fr/news/salut)"} {
		if !strings.Contains(body, want) {
			t.Errorf("%q missing from %s", want, body)
		}
	}
	if strings.Contains(body, "## Pages") {
		t.Errorf("a section without a page: %s", body)
	}
	s.save(`{"llms_txt": false}`)
	if rec := s.get("/llms.txt"); rec.Code != http.StatusNotFound {
		t.Errorf("%d", rec.Code)
	}
}

func TestSettingsAreCheckedAgainstTheirSchema(t *testing.T) {
	s := newSite(t)
	for _, bad := range []string{`{"title": "a\nb"}`, `{"details": "## Section"}`, `{"details": "x\n# Title"}`, `{"llms_txt": "yes"}`,
		`{"content_signals": {"ai_train": "maybe"}}`, `{"other": 1}`, `[]`} {
		if _, err := s.service.SaveSettings(t.Context(), json.RawMessage(bad)); !errors.Is(err, seo.ErrInvalid) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	s.save(`{"title": "t"}`)
	got, err := s.service.Settings(t.Context())
	want := seo.Defaults()
	want.Title = "t"
	if err != nil || got != want {
		t.Errorf("%+v %v", got, err)
	}
}

func TestRefusedRedirects(t *testing.T) {
	s := newSite(t)
	for name, r := range map[string]seo.Redirect{
		"another host":      {From: "/a", To: "https://evil.example"},
		"protocol relative": {From: "/a", To: "//evil.example"},
		"backslash":         {From: "/a", To: `/\evil.example`},
		"tab":               {From: "/a", To: "/\t/evil.example"},
		"query":             {From: "/a?x", To: "/b"},
		"relative":          {From: "a", To: "/b"},
		"long":              {From: "/" + strings.Repeat("a", 600), To: "/b"},
		"the home page":     {From: "/", To: "/b"},
		"the API":           {From: "/api/v1/x", To: "/b"},
		"robots":            {From: "/robots.txt", To: "/b"},
		"itself":            {From: "/a", To: "/a"},
		"status":            {From: "/a", To: "/b", Status: 307},
	} {
		if _, err := s.service.AddRedirect(t.Context(), r); !errors.Is(err, seo.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func (s *site) expect(path, to string, status int) {
	s.t.Helper()
	got, code, err := s.service.Redirect(s.t.Context(), path)
	if err != nil || got != to || code != status {
		s.t.Errorf("%s: %q %d %v, want %q %d", path, got, code, err, to, status)
	}
}

func (s *site) rename(collection string, e content.Entry, slug string) {
	s.t.Helper()
	if _, err := s.content.UpdateEntry(s.t.Context(), content.Entry{Collection: collection, ID: e.ID, Slug: slug, Data: e.Data}); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.content.Publish(s.t.Context(), collection, e.ID, content.Transition{}); err != nil {
		s.t.Fatal(err)
	}
}

func TestRedirects(t *testing.T) {
	s := newSite(t)
	ctx := t.Context()
	manual, err := s.service.AddRedirect(ctx, seo.Redirect{From: "/old", To: "/new"})
	if err != nil || manual.Status != http.StatusMovedPermanently || manual.Automatic() {
		t.Fatal(manual, err)
	}
	s.expect("/old", "/new", 301)
	s.expect("/nothing", "", 0)
	s.expect("/blog/nothing", "", 0)
	s.expect("//evil.example", "", 0)

	e := s.publish("articles", "", "before", `{}`)
	n := s.publish("news", "fr", "avant", `{}`)
	s.rename("articles", e, "after")
	s.rename("news", n, "after")
	s.expect("/blog/before", "/blog/after", 301)
	s.expect("/fr/news/avant", "/fr/news/after", 301)
	s.expect("/en/news/avant", "", 0)
	all, err := s.service.Redirects(ctx)
	if err != nil || len(all) != 3 || all[0].From != "/old" || !all[1].Automatic() {
		t.Fatal(all, err)
	}
	// A collection that loses its pages has nothing to redirect.
	if _, err := s.content.UpdateCollection(ctx, content.Collection{Handle: "news", Name: "News"}); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.service.Redirects(ctx); len(all) != 2 {
		t.Errorf("%+v", all)
	}
	for _, r := range all[:2] {
		if err := s.service.DeleteRedirect(ctx, r.ID); err != nil {
			t.Errorf("%s: %v", r.ID, err)
		}
	}
	for _, id := range []string{"manual-x", "moved-999", "999"} {
		if err := s.service.DeleteRedirect(ctx, id); !errors.Is(err, seo.ErrNotFound) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

var errDown = errors.New("database down")

// failing is a store whose named method fails.
type failing struct {
	seo.Store
	method string
}

func (f failing) Settings(ctx context.Context) (json.RawMessage, error) {
	switch f.method {
	case "Settings":
		return nil, errDown
	case "garbled":
		return json.RawMessage(`[`), nil
	}
	return f.Store.Settings(ctx)
}

func (f failing) SaveSettings(ctx context.Context, v json.RawMessage, ev audit.Event) error {
	if f.method == "SaveSettings" {
		return errDown
	}
	return f.Store.SaveSettings(ctx, v, ev)
}

func fail[T any](f failing, method string, call func() (T, error)) (T, error) {
	if f.method == method {
		var none T
		return none, errDown
	}
	return call()
}

func (f failing) Redirects(ctx context.Context) ([]seo.Redirect, error) {
	return fail(f, "Redirects", func() ([]seo.Redirect, error) { return f.Store.Redirects(ctx) })
}

func (f failing) Moves(ctx context.Context) ([]seo.Move, error) {
	return fail(f, "Moves", func() ([]seo.Move, error) { return f.Store.Moves(ctx) })
}

func (f failing) Collections(ctx context.Context) ([]content.Collection, error) {
	return fail(f, "Collections", func() ([]content.Collection, error) { return f.Store.Collections(ctx) })
}

func (f failing) CountPages(ctx context.Context, c []string) (int, error) {
	return fail(f, "CountPages", func() (int, error) { return f.Store.CountPages(ctx, c) })
}

func (f failing) Pages(ctx context.Context, c []string, offset, limit int) ([]seo.Page, error) {
	return fail(f, "Pages", func() ([]seo.Page, error) { return f.Store.Pages(ctx, c, offset, limit) })
}

func (f failing) Listings(ctx context.Context, c []string) ([]seo.Listing, error) {
	return fail(f, "Listings", func() ([]seo.Listing, error) { return f.Store.Listings(ctx, c) })
}

func (f failing) Locales(ctx context.Context) (content.Locales, error) {
	return fail(f, "Locales", func() (content.Locales, error) { return f.Store.Locales(ctx) })
}

func (f failing) Alternates(ctx context.Context, c, groups []string) ([]seo.Page, error) {
	return fail(f, "Alternates", func() ([]seo.Page, error) { return f.Store.Alternates(ctx, c, groups) })
}

func (f failing) MoveFrom(ctx context.Context, c, l, slug string) (seo.Move, bool, error) {
	if f.method == "MoveFrom" {
		return seo.Move{}, false, errDown
	}
	return f.Store.MoveFrom(ctx, c, l, slug)
}

func TestStoreFailures(t *testing.T) {
	s := newSite(t)
	s.public.Cache = nil
	s.publish("articles", "", "first", `{}`)
	store := s.service.Store
	ctx := t.Context()
	for method, paths := range map[string][]string{
		"Settings":    {"/robots.txt", "/llms.txt"},
		"garbled":     {"/robots.txt"},
		"Collections": {"/sitemap.xml", "/llms.txt"},
		"CountPages":  {"/sitemap.xml"},
		"Pages":       {"/sitemap.xml", "/llms.txt"},
		"Listings":    {"/sitemap.xml"},
		"Locales":     {"/sitemap.xml", "/llms.txt"},
	} {
		s.service.Store = failing{store, method}
		for _, path := range paths {
			if rec := s.get(path); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "database") {
				t.Errorf("%s, %s: %d %s", method, path, rec.Code, rec.Body)
			}
		}
	}
	s.service.Store = failing{store, "SaveSettings"}
	if _, err := s.service.SaveSettings(ctx, json.RawMessage(`{}`)); !errors.Is(err, errDown) {
		t.Error(err)
	}
	for _, method := range []string{"Redirects", "Moves", "Locales"} {
		s.service.Store = failing{store, method}
		if _, err := s.service.Redirects(ctx); !errors.Is(err, errDown) {
			t.Errorf("%s: %v", method, err)
		}
	}
	for _, method := range []string{"Collections", "MoveFrom", "Locales"} {
		s.service.Store = failing{store, method}
		if _, _, err := s.service.Redirect(ctx, "/blog/gone"); !errors.Is(err, errDown) {
			t.Errorf("%s: %v", method, err)
		}
	}
}
