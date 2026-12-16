package render

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/search"
)

// Spec: F-RECH-02, ADR 0076: the search page is a page of the theme, built from a plain GET form.

type searchIndex struct {
	hits   []search.Hit
	counts map[string]int
	asked  []search.Request
	err    error
}

func (i *searchIndex) Find(_ context.Context, r search.Request) ([]search.Hit, error) {
	i.asked = append(i.asked, r)
	return i.hits, i.err
}
func (i *searchIndex) Count(context.Context, search.Request) (map[string]int, error) {
	return i.counts, i.err
}
func (i *searchIndex) Lookup(context.Context, search.Request, []string) ([]search.Hit, error) {
	return nil, nil
}

type searchScopes struct{ collections []content.Collection }

func (s searchScopes) SearchScopes(context.Context) ([]content.SearchScope, error) {
	var out []content.SearchScope
	for _, c := range s.collections {
		out = append(out, content.SearchScope{Collection: c})
	}
	return out, nil
}

// viewEngine keeps the last view it rendered.
type viewEngine struct{ view View }

func (e *viewEngine) Render(_ context.Context, v View) (Page, error) {
	e.view = v
	return Page{Head: Head{Title: "engine"}, Body: []byte("<main>" + v.Template + "</main>")}, nil
}

func searchSite(t *testing.T, index *searchIndex) (*Site, *viewEngine) {
	t.Helper()
	site, c := publicSite(t, 0)
	engine := &viewEngine{}
	site.Engine = engine
	site.Search = &search.Service{Index: index, Scopes: searchScopes{c.collections}, Path: PathOf, DefaultLocale: content.DefaultLocale}
	return site, engine
}

func TestSearchPageWithoutAQueryShowsTheForm(t *testing.T) {
	site, engine := searchSite(t, &searchIndex{})
	rec := getAccept(site, "/search", "text/html")
	wants(t, rec, http.StatusOK, "<main>search</main>", `<meta name="robots" content="noindex">`)
	if rec.Header().Get("X-Robots-Tag") != "noindex, follow" || rec.Header().Get("Vary") != "Accept" {
		t.Errorf("headers %v", rec.Header())
	}
	if s := engine.view.Search; s == nil || s.Searched || s.Action != "/search" || s.Query != "" || len(s.Hits) != 0 {
		t.Fatalf("view = %+v", engine.view.Search)
	}
	wants(t, getAccept(site, "/search", "text/markdown"), http.StatusOK, "# Search\n")
}

func TestSearchPageListsResultsFacetsAndPages(t *testing.T) {
	index := &searchIndex{
		counts: map[string]int{"articles": 23, "pages": 2},
		hits: []search.Hit{
			{ID: "1", Collection: "articles", Slug: "post", Locale: "en", Title: "A <post>", Snippet: []search.Fragment{{Text: "the "}, {Text: "post", Match: true}}},
			{ID: "2", Collection: "pages", Slug: "about", Locale: "en"},
		},
	}
	site, engine := searchSite(t, index)
	wants(t, getAccept(site, "/search?q=post&page=2", "text/html"), http.StatusOK)
	s := engine.view.Search
	if !s.Searched || s.Total != 25 || len(s.Hits) != 2 {
		t.Fatalf("view = %+v", s)
	}
	if h := s.Hits[0]; h.Title != "A <post>" || h.URL != "/blog/post" || h.Collection != "Articles" || len(h.Snippet) != 2 {
		t.Errorf("hit = %+v", h)
	}
	if h := s.Hits[1]; h.Title != "about" || h.URL != "/about" {
		t.Errorf("a hit without a title is named by its slug: %+v", h)
	}
	if len(s.Facets) != 3 || s.Facets[0].Name != "All" || s.Facets[0].Count != 25 || !s.Facets[0].Current || s.Facets[0].URL != "/search?q=post" ||
		s.Facets[1].URL != "/search?collection=articles&q=post" {
		t.Errorf("facets = %+v", s.Facets)
	}
	if s.PreviousURL != "/search?q=post" || s.NextURL != "/search?page=3&q=post" {
		t.Errorf("previous %q, next %q", s.PreviousURL, s.NextURL)
	}
	if got := index.asked[len(index.asked)-1]; got.Offset != SearchPageSize || got.Limit != SearchPageSize {
		t.Errorf("the second page asked for %+v", got)
	}

	md := getAccept(site, "/search?q=post", "text/markdown")
	wants(t, md, http.StatusOK, "# Search\n", "25 results for post", `- [A &lt;post&gt;](https://site.example/blog/post): the post`, "- [about](https://site.example/about)")
}

func TestSearchPageMovesBetweenPagesAndFilters(t *testing.T) {
	index := &searchIndex{counts: map[string]int{"articles": 23, "pages": 2}, hits: []search.Hit{{ID: "1", Collection: "articles", Slug: "post", Locale: "en", Title: "P"}}}
	site, engine := searchSite(t, index)
	// The last page has no next one; a filter marks its facet and keeps the others.
	getAccept(site, "/search?q=post&collection=articles&page=3", "text/html")
	s := engine.view.Search
	if s.NextURL != "" || s.PreviousURL != "/search?collection=articles&page=2&q=post" || !s.Facets[1].Current || s.Facets[0].Current {
		t.Errorf("last page of a filter = %+v", s)
	}
	// A page number nobody can reach is the first page.
	for _, page := range []string{"0", "-1", "x", "9999"} {
		getAccept(site, "/search?q=post&page="+page, "text/html")
		if engine.view.Search.PreviousURL != "" {
			t.Errorf("page=%s: previous = %q", page, engine.view.Search.PreviousURL)
		}
	}
	// A query is cut to its limit rather than refused.
	getAccept(site, "/search?q="+strings.Repeat("é", search.MaxText+50), "text/html")
	if n := len([]rune(engine.view.Search.Query)); n != search.MaxText {
		t.Errorf("query of %d characters", n)
	}
}

func TestSearchPageWithOneCollectionHasNoFacets(t *testing.T) {
	site, engine := searchSite(t, &searchIndex{counts: map[string]int{"articles": 1}, hits: []search.Hit{{ID: "1", Collection: "articles", Slug: "p", Locale: "en", Title: "P"}}})
	getAccept(site, "/search?q=p", "text/html")
	if engine.view.Search.Facets != nil || engine.view.Search.NextURL != "" {
		t.Errorf("view = %+v", engine.view.Search)
	}
	// Without an address, a result is a path.
	site.Builder.SiteURL = ""
	wants(t, getAccept(site, "/search?q=p", "text/markdown"), http.StatusOK, "- [P](/blog/p)")
	site, _ = searchSite(t, &searchIndex{})
	wants(t, getAccept(site, "/search?q=nothing", "text/markdown"), http.StatusOK, "0 results for nothing")
}

func TestSearchPageIsOnlyWhereItIsWanted(t *testing.T) {
	site, _ := searchSite(t, &searchIndex{})
	site.Search = nil
	if rec := getAccept(site, "/search", "text/html"); rec.Code != http.StatusNotFound {
		t.Errorf("without a search: %d", rec.Code)
	}
	site, _ = searchSite(t, &searchIndex{})
	site.Mode = Preview
	wants(t, getAccept(site, "/search", "text/html"), http.StatusNotFound)
	site, _ = searchSite(t, &searchIndex{})
	delete(site.Builder.Manifest.Templates, "search")
	wants(t, getAccept(site, "/search", "text/html"), http.StatusNotFound)
}

func TestSearchPageFailuresAreTheSitesFailures(t *testing.T) {
	site, _ := searchSite(t, &searchIndex{counts: map[string]int{"articles": 1}, err: errors.New("database down")})
	rec := getAccept(site, "/search?q=x", "text/html")
	wants(t, rec, http.StatusInternalServerError)
	if strings.Contains(rec.Body.String(), "database down") {
		t.Errorf("the cause is shown: %s", rec.Body)
	}
	site, _ = searchSite(t, &searchIndex{})
	site.Engine = &stubEngine{err: ErrUnavailable}
	wants(t, getAccept(site, "/search?q=x", "text/html"), http.StatusServiceUnavailable)
}

func TestPathOfAnEntry(t *testing.T) {
	for _, c := range []struct {
		pattern, locale, want string
		ok                    bool
	}{
		{"/blog/{slug}", "en", "/blog/x", true},
		{"/blog/{slug}", "fr", "", false},
		{"/{locale}/news/{slug}", "fr", "/fr/news/x", true},
		{"", "en", "", false},
		{"blog/{slug}", "en", "", false},
	} {
		if got, ok := PathOf(content.SingleLocale(), c.pattern, "x", c.locale); got != c.want || ok != c.ok {
			t.Errorf("PathOf(%q, %q) = %q, %v; want %q, %v", c.pattern, c.locale, got, ok, c.want, c.ok)
		}
	}
	if got := pageURL(SearchPath, "a b&c", "", 0); got != "" {
		t.Errorf("page 0 = %q", got)
	}
	if got := pageURL(SearchPath, "a b&c", "", 1); got != "/search?q=a+b%26c" {
		t.Errorf("page 1 = %q", got)
	}
}

func TestTheSearchTemplateIsKnownToThemes(t *testing.T) {
	m, err := ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "headless", "templates": {"search": {}}}`))
	if err != nil || !m.HasTemplate("search") {
		t.Fatalf("a theme with a search template = %v, %v", m, err)
	}
	if _, err := ParseManifest("theme.json", []byte(`{"name": "t", "version": "1.0.0", "engine": "headless", "templates": {"find": {}}}`)); err == nil || !strings.Contains(err.Error(), "search") {
		t.Fatalf("an unknown template = %v; want the list of templates to name search", err)
	}
}
