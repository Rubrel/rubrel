package render

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/content"
)

// The home page and the index page of a collection (F-SEO-01, ADR 0051).

const (
	// homeItems is how many of the latest entries the home page lists.
	homeItems = 10
	// indexItems is how many entries one page of an index lists, and maxIndexPage the last page it
	// serves: the sitemap lists every entry, so older ones stay reachable.
	indexItems   = 20
	maxIndexPage = 500
)

// ListView is what a home or index page lists.
type ListView struct {
	Title       string     `json:"title"`
	Description string     `json:"description,omitempty"`
	URL         string     `json:"url"`
	Items       []ListItem `json:"items"`
	// PreviousURL and NextURL are the neighbouring pages of an index or of a term, "" at its ends.
	PreviousURL string `json:"previousUrl,omitempty"`
	NextURL     string `json:"nextUrl,omitempty"`
}

// ListItem is one entry of a list.
type ListItem struct {
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	Description string    `json:"description,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// SiteInfo is what the site says of itself, shown on its home page.
type SiteInfo struct {
	Title, Description string
	// HideAI leaves out of the pages the marks of what AI wrote (ADR 0099).
	HideAI bool
}

// Serves reports whether the site has pages from a template. A headless theme declares none: its
// front end renders the HTML, and Rubrel still answers the Markdown.
func (m *Manifest) Serves(template string) bool {
	return m.Engine == EngineHeadless || m.HasTemplate(template)
}

// IndexTemplate is the template of a collection's index page: index/<collection>, then index; false
// when the site has no index pages for it.
func (m *Manifest) IndexTemplate(collection string) (string, bool) {
	for _, name := range []string{"index/" + collection, "index"} {
		if m.HasTemplate(name) {
			return name, true
		}
	}
	return "index", m.Engine == EngineHeadless
}

// home fills the view of "/": the latest entries of every collection that has pages, in the language
// of the address.
func (b *Builder) home(ctx context.Context, built *Built, languages content.Locales, mode Mode) error {
	if !b.Manifest.Serves("home") {
		return ErrNotFound
	}
	built.View.Template = "home"
	locale := built.View.Locale
	list := &ListView{URL: HomePath(languages, locale), Items: []ListItem{}}
	built.Alternates = inEveryLanguage(languages, func(in string) string { return HomePath(languages, in) })
	built.View.Languages = languageLinks(languages, built.Alternates, locale)
	if b.Info != nil {
		info, err := b.Info(ctx)
		if err != nil {
			return err
		}
		list.Title, list.Description = info.Title, info.Description
		built.Tags.Add(TagSite)
	}
	collections, err := b.Content.Collections(ctx)
	if err != nil {
		return err
	}
	built.Tags.Add(TagCollections)
	for _, c := range collections {
		pattern, ok := ParsePattern(c.URLPattern)
		if !ok {
			continue
		}
		built.Tags.Add("collection:" + c.Handle)
		items, err := b.items(ctx, c.Handle, pattern, languages, locale, 0, homeItems, latest, mode)
		if err != nil {
			return err
		}
		list.Items = append(list.Items, items...)
	}
	slices.SortStableFunc(list.Items, func(a, b ListItem) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	list.Items = list.Items[:min(len(list.Items), homeItems)]
	built.View.List = list
	return nil
}

// Index is the pattern of a collection's index page: the entry pattern without its final {slug}, so
// that "/blog/{slug}" lists at "/blog". A pattern that does not end with {slug}, or has nothing
// before it, has no index.
func (p Pattern) Index() (Pattern, bool) {
	n := len(p.segments)
	if n < 2 || p.segments[n-1] != "{slug}" {
		return Pattern{}, false
	}
	return Pattern{segments: p.segments[:n-1]}, true
}

// pageOf splits "/blog/page/3" into "/blog" and 3; a path without a page number is page 1. Page 1
// has one address only, so "/blog/page/1" is not a page.
func pageOf(path string) (string, int) {
	base, number, found := strings.Cut(path, "/page/")
	if !found {
		return path, 1
	}
	n, err := strconv.Atoi(number)
	if err != nil || n < 2 || n > maxIndexPage || strconv.Itoa(n) != number {
		return path, 1
	}
	return base, n
}

// addressOf is the reverse of pageOf.
func addressOf(base string, number int) string {
	if number == 1 {
		return base
	}
	return base + "/page/" + strconv.Itoa(number)
}

// paginate links a page of a list to its neighbours. The list holds one item more than a page when there
// is a next one; the last page a list may have links to none.
func (l *ListView) paginate(base string, number, size, last int) {
	if number > 1 {
		l.PreviousURL = addressOf(base, number-1)
	}
	if len(l.Items) > size {
		l.Items = l.Items[:size]
		if number < last {
			l.NextURL = addressOf(base, number+1)
		}
	}
}

// index fills the view with the page of a collection's index that the path names; false when the
// path names none.
func (b *Builder) index(ctx context.Context, built *Built, languages content.Locales, c content.Collection, pattern Pattern, path string, mode Mode) (bool, error) {
	at, ok := pattern.Index()
	template, served := b.Manifest.IndexTemplate(c.Handle)
	if !ok || !served {
		return false, nil
	}
	base, number := pageOf(path)
	params, ok := at.Route(languages, base)
	if !ok {
		return false, nil
	}
	locale := params["locale"]
	built.Tags.Add("collection:" + c.Handle)
	// One more than a page tells whether there is a next one.
	items, err := b.items(ctx, c.Handle, pattern, languages, locale, (number-1)*indexItems, indexItems+1, indexOrder(c), mode)
	if err != nil {
		return false, err
	}
	if number > 1 && len(items) == 0 {
		return false, nil
	}
	list := &ListView{Title: c.Name, URL: path, Items: items}
	if languages.Has(locale) {
		// From any page the other languages open at their first one: their pages do not hold the same entries.
		first := inEveryLanguage(languages, func(in string) string { return at.PathIn(languages, content.Entry{Locale: in}) })
		built.View.Languages = languageLinks(languages, first, locale)
		if number == 1 {
			built.Alternates = first
		}
	}
	list.paginate(base, number, indexItems, maxIndexPage)
	built.View.Template, built.View.Locale, built.View.List = template, locale, list
	return true, nil
}

// latest orders a list by the last change, newest first.
const latest = "-updated_at"

// indexOrder is how a collection's index is ordered: the order its editors gave for a collection sorted
// by hand or as a tree (the default of its sort mode, ADR 0078), the newest change first otherwise.
func indexOrder(c content.Collection) string {
	if c.Sort == content.SortManual || c.Sort == content.SortAsTree {
		return ""
	}
	return latest
}

// items reads the entries of a list in the order given (the collection's own when empty).
func (b *Builder) items(ctx context.Context, collection string, pattern Pattern, languages content.Locales, locale string, offset, limit int, sort string, mode Mode) ([]ListItem, error) {
	filter, _ := json.Marshal(map[string]any{"locale": map[string]string{"eq": locale}}) // always encodes
	page, err := b.Content.Entries(ctx, collection, content.QueryParams{
		Filter: string(filter), Sort: sort, PageSize: limit, Offset: offset, Published: mode == Public,
	})
	if err != nil {
		return nil, err
	}
	items := make([]ListItem, 0, len(page.Entries))
	for _, e := range page.Entries {
		items = append(items, itemOf(languages, pattern, e))
	}
	return items, nil
}

// titleOf is the entry's "title" field, or its slug.
func titleOf(e content.Entry) string {
	var fields struct {
		Title string `json:"title"`
	}
	_ = json.Unmarshal(e.Data, &fields) // a title that is not a string leaves the slug
	if fields.Title != "" {
		return fields.Title
	}
	return e.Slug
}
