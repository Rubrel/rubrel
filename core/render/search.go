package render

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/search"
)

// The search page (F-RECH-02, ADR 0076): a form and the published entries that match, at /search. It is
// a page of the theme like the others (the "search" template), built by Go from a plain GET form, so it
// works without scripts and its results are links.

// SearchPath is the address of the search page. It is reserved: no collection's page is served there.
const SearchPath = "/search"

// SearchPageSize is how many results a page lists.
const SearchPageSize = 10

// SearchView is what the search page shows.
type SearchView struct {
	// Action is where the form sends the query.
	Action string `json:"action"`
	Query  string `json:"query"`
	// Searched is false on the page without a query, which shows the form only.
	Searched bool `json:"searched"`
	Total    int  `json:"total"`
	// Fuzzy says that no word matched and the results are close spellings.
	Fuzzy  bool          `json:"fuzzy,omitempty"`
	Hits   []SearchHit   `json:"hits"`
	Facets []SearchFacet `json:"facets,omitempty"`
	// PreviousURL and NextURL are the neighbouring pages of the results, "" at its ends.
	PreviousURL string `json:"previousUrl,omitempty"`
	NextURL     string `json:"nextUrl,omitempty"`
}

// SearchHit is one result.
type SearchHit struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	// Collection is the name of the collection the entry belongs to.
	Collection string `json:"collection"`
	// Snippet is the passage that matched, as text and marked pieces, never as markup.
	Snippet []search.Fragment `json:"snippet,omitempty"`
}

// SearchFacet is a link that narrows the results to one collection, or back to all of them.
type SearchFacet struct {
	Name    string `json:"name"`
	Count   int    `json:"count"`
	URL     string `json:"url"`
	Current bool   `json:"current,omitempty"`
}

// PathOf is the address of an entry under a collection's URL pattern, for the search service; ok is
// false when the pattern is unusable or has no page for the locale.
func PathOf(languages content.Locales, pattern, slug, locale string) (string, bool) {
	p, ok := ParsePattern(pattern)
	if !ok || !p.Serves(languages, locale) {
		return "", false
	}
	return p.PathIn(languages, content.Entry{Slug: slug, Locale: locale}), true
}

// searches reports whether a request is for the search page this site serves, in any of its
// languages; it tells which.
func (s *Site) searches(r *http.Request) (content.Locales, string, bool) {
	if s.Search == nil || s.Mode != Public || !strings.HasSuffix(r.URL.Path, SearchPath) || !s.Builder.Manifest.Serves("search") {
		return content.Locales{}, "", false
	}
	// A site whose languages cannot be read still serves its default search page.
	languages, err := languagesOf(r.Context(), s.Builder.Content)
	if err != nil {
		languages = content.SingleLocale()
	}
	locale, rest := SplitLocale(languages, r.URL.Path)
	return languages, locale, rest == SearchPath
}

// serveSearch answers the search page. It is not kept in the page cache, whose key is the path alone and
// which a visitor could fill with queries: the service keeps recent answers itself.
func (s *Site) serveSearch(w http.ResponseWriter, r *http.Request, languages content.Locales, locale, nonce string, markdownRequest bool) {
	h := w.Header()
	// Results are never a page to index, but the links on them are worth following.
	h.Set("X-Robots-Tag", "noindex, follow")
	built := Built{View: View{
		Theme: s.Builder.Manifest.Ref(), Template: "search", Locale: locale, Mode: s.Mode, Nonce: nonce,
		Site: SiteView{DefaultLocale: languages.Default}, Styles: s.Builder.stylesView(),
	}}
	view, err := s.searchView(r.Context(), r.URL.Query(), locale, prefixed(languages, locale, SearchPath))
	if err != nil {
		h.Set("Content-Type", "text/html; charset=utf-8")
		s.fail(w, r, err)
		return
	}
	built.View.Search = view
	// The words of one language say little in another: its search page opens empty.
	built.View.Languages = languageLinks(languages, inEveryLanguage(languages, func(in string) string { return prefixed(languages, in, SearchPath) }), locale)
	item, err := s.respond(r.Context(), built, http.StatusOK, markdownRequest)
	if err != nil {
		h.Set("Content-Type", "text/html; charset=utf-8")
		s.fail(w, r, err)
		return
	}
	s.write(w, item, nonce, "")
}

// searchView runs the query of the form: q, collection and page, among the entries of one language.
func (s *Site) searchView(ctx context.Context, form url.Values, locale, action string) (*SearchView, error) {
	text := truncate(strings.Join(strings.Fields(form.Get("q")), " "), search.MaxText)
	view := &SearchView{Action: action, Query: text, Hits: []SearchHit{}}
	if text == "" {
		return view, nil
	}
	collection := form.Get("collection")
	page, _ := strconv.Atoi(form.Get("page"))
	if page < 1 || (page-1)*SearchPageSize > search.MaxOffset {
		page = 1
	}
	res, err := s.Search.Search(ctx, search.Query{Text: text, Locale: locale, Collection: collection, Limit: SearchPageSize, Offset: (page - 1) * SearchPageSize})
	if err != nil {
		return nil, err
	}
	view.Searched, view.Total, view.Fuzzy = true, res.Total, res.Fuzzy
	names := map[string]string{}
	for _, f := range res.Facets {
		names[f.Collection] = f.Name
	}
	for _, h := range res.Hits {
		title := h.Title
		if title == "" {
			title = h.Slug
		}
		view.Hits = append(view.Hits, SearchHit{Title: title, URL: h.URL, Collection: names[h.Collection], Snippet: h.Snippet})
	}
	view.Facets = searchFacets(action, text, collection, res)
	view.PreviousURL = pageURL(action, text, collection, page-1)
	if page*SearchPageSize < min(res.Total, search.MaxOffset+SearchPageSize) {
		view.NextURL = pageURL(action, text, collection, page+1)
	}
	return view, nil
}

// truncate cuts s to at most n characters without splitting one.
func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// searchFacets lists "All" and each collection with matches, the current one marked.
func searchFacets(action, text, collection string, res search.Result) []SearchFacet {
	if len(res.Facets) < 2 && collection == "" {
		return nil // one collection: nothing to choose
	}
	all := 0
	for _, f := range res.Facets {
		all += f.Count
	}
	out := []SearchFacet{{Name: "All", Count: all, URL: pageURL(action, text, "", 1), Current: collection == ""}}
	for _, f := range res.Facets {
		out = append(out, SearchFacet{Name: f.Name, Count: f.Count, URL: pageURL(action, text, f.Collection, 1), Current: collection == f.Collection})
	}
	return out
}

// pageURL is the address of one page of results; "" for a page before the first.
func pageURL(action, text, collection string, page int) string {
	if page < 1 {
		return ""
	}
	v := url.Values{"q": {text}}
	if collection != "" {
		v.Set("collection", collection)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	return action + "?" + v.Encode()
}

// searchMarkdown is the results for an agent: a link per result.
func (s *Site) searchMarkdown(v *SearchView) string {
	var b strings.Builder
	b.WriteString("# Search\n")
	if !v.Searched {
		return b.String()
	}
	b.WriteString("\n" + strconv.Itoa(v.Total) + " results for " + markdown.Text(v.Query) + "\n\n")
	for _, hit := range v.Hits {
		address := hit.URL
		if absolute := s.Builder.absolute(hit.URL); absolute != "" {
			address = absolute
		}
		b.WriteString("- " + markdown.Link(hit.Title, address))
		var passage strings.Builder
		for _, f := range hit.Snippet {
			passage.WriteString(f.Text)
		}
		if text := strings.TrimSpace(passage.String()); text != "" {
			b.WriteString(": " + markdown.Text(text))
		}
		b.WriteString("\n")
	}
	return b.String()
}
