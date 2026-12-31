package render

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/content"
)

// What Go writes in the head for search engines and shared links (F-SEO-01, ADR 0051). Every
// absolute address comes from the configured site URL, never from the request: a page is cached and
// shared, so a forged Host header must not reach it.

// pageHead is what a resolved view adds to the engine's head.
type pageHead struct {
	// title replaces the engine's when set.
	title, description, canonical string
	noindex                       bool
	// players is whether the page holds embeds a visitor may start.
	players bool
	// byAI names what a model wrote in the page.
	byAI []string
	// alternates are the page in each language, with absolute addresses.
	alternates []Alternate
	// xDefault is the alternate of the default language, "" without one.
	xDefault string
	// data is the page's JSON-LD.
	data map[string]any
}

// absolute is the address of a path on the site, "" without a configured site URL.
func (b *Builder) absolute(path string) string {
	if b.SiteURL == "" {
		return ""
	}
	return b.SiteURL + (&url.URL{Path: path}).EscapedPath()
}

// headOf reads the head of a view.
func (b *Builder) headOf(ctx context.Context, built Built) pageHead {
	h := b.pageHeadOf(ctx, built)
	// Only a page that is its own canonical address is one of a set of languages.
	if h.noindex || h.canonical == "" || h.canonical != b.absolute(currentURL(built.View)) {
		return h
	}
	for _, a := range built.Alternates {
		address := b.absolute(a.URL)
		h.alternates = append(h.alternates, Alternate{Locale: a.Locale, URL: address})
		if a.Locale == built.View.Site.DefaultLocale {
			h.xDefault = address
		}
	}
	return h
}

func (b *Builder) pageHeadOf(ctx context.Context, built Built) pageHead {
	v := built.View
	switch {
	case v.Entry != nil:
		return b.entryHead(ctx, built)
	case v.List != nil:
		return b.listHead(v)
	case v.Search != nil:
		return pageHead{noindex: true}
	}
	return pageHead{}
}

// EntryMeta is what an entry's page says of itself to search engines and shared links.
type EntryMeta struct{ Title, Description string }

// EntryPage tells which page an EntryMeta is for.
type EntryPage struct{ ID, Collection, Locale, Slug, URL string }

func (b *Builder) entryHead(ctx context.Context, built Built) pageHead {
	v := built.View
	e := v.Entry
	seo := content.SEOOf(e.Fields)
	if b.EntryMeta != nil {
		m := b.EntryMeta(ctx, EntryMeta{seo.Title, seo.Description}, EntryPage{e.ID, e.Collection, e.Locale, e.Slug, e.URL})
		seo.Title, seo.Description = m.Title, m.Description
	}
	h := pageHead{title: seo.Title, description: seo.Description, noindex: seo.NoIndex, canonical: b.absolute(e.URL)}
	switch {
	case v.List != nil && v.List.URL != e.URL:
		// A later page of a term lists other entries: it is no copy of the first, nor of another address.
		h.canonical = b.absolute(v.List.URL)
	case strings.HasPrefix(seo.Canonical, "https://"):
		h.canonical = seo.Canonical
	case seo.Canonical != "" && b.SiteURL != "":
		h.canonical = b.SiteURL + seo.Canonical
	case seo.Canonical != "":
		h.canonical = seo.Canonical
	}
	name := seo.Title
	if name == "" {
		name = titleOf(content.Entry{Data: e.Fields, Slug: e.Slug})
	}
	kind := "WebPage"
	if built.Sort == content.SortByDate {
		kind = "Article"
	}
	h.data = map[string]any{"@type": kind, "headline": name, "name": name, "inLanguage": e.Locale,
		"dateModified": e.UpdatedAt.UTC().Format(time.RFC3339)}
	if h.byAI = built.ByAI; len(h.byAI) > 0 {
		h.data["digitalSourceType"] = aiSource
	}
	return h.withData(h.canonical, seo.Description)
}

// aiSource is the term of schema.org, from IPTC, for a work with parts a model wrote (ADR 0099).
const aiSource = "https://schema.org/CompositeWithTrainedAlgorithmicMediaDigitalSource"

func (b *Builder) listHead(v View) pageHead {
	l := v.List
	h := pageHead{title: l.Title, description: l.Description, canonical: b.absolute(l.URL), data: map[string]any{"@type": "CollectionPage", "name": l.Title}}
	if l.URL == "/" {
		h.data["@type"] = "WebSite"
	}
	if l.Title == "" {
		h.data = nil // nothing to say: the engine's title stays
		return h
	}
	return h.withData(h.canonical, l.Description)
}

func (h pageHead) withData(address, description string) pageHead {
	h.data["@context"] = "https://schema.org"
	if address != "" {
		h.data["url"] = address
	}
	if description != "" {
		h.data["description"] = description
	}
	return h
}

// write adds the head's elements; the engine's meta elements of the same name give way to them.
func (h pageHead) write(b *strings.Builder, p Head, nonce string) {
	title := p.Title
	if h.title != "" {
		title = h.title
	}
	b.WriteString("<title>" + html.EscapeString(title) + "</title>")
	meta := func(attribute, name, value string) {
		if value != "" {
			b.WriteString(`<meta ` + attribute + `="` + html.EscapeString(name) + `" content="` + html.EscapeString(value) + `">`)
		}
	}
	description := h.description
	for _, m := range p.Meta {
		switch {
		case m.Name == "description" && description != "":
		case m.Name == "description":
			description = m.Content
		default:
			meta("name", m.Name, m.Content)
		}
	}
	meta("name", "description", description)
	if h.noindex {
		meta("name", "robots", "noindex")
	}
	meta("name", "ai-generated", strings.Join(h.byAI, " "))
	if h.canonical != "" {
		b.WriteString(`<link rel="canonical" href="` + html.EscapeString(h.canonical) + `">`)
		meta("property", "og:url", h.canonical)
	}
	alternate := func(locale, address string) {
		b.WriteString(`<link rel="alternate" hreflang="` + html.EscapeString(locale) + `" href="` + html.EscapeString(address) + `">`)
	}
	for _, a := range h.alternates {
		alternate(a.Locale, a.URL)
	}
	if h.xDefault != "" {
		alternate("x-default", h.xDefault)
	}
	if h.data == nil {
		return
	}
	meta("property", "og:title", title)
	meta("property", "og:description", description)
	meta("property", "og:type", ogType(h.data["@type"]))
	// Marshal escapes <, > and &, so no value can close the element.
	data, _ := json.Marshal(h.data) // strings only: it always encodes
	b.WriteString(`<script type="application/ld+json" nonce="` + html.EscapeString(nonce) + `">` + string(data) + `</script>`)
}

func ogType(kind any) string {
	if kind == "Article" {
		return "article"
	}
	return "website"
}

// Redirector says where a path without a page now is: "" when nowhere.
type Redirector interface {
	Redirect(ctx context.Context, path string) (to string, status int, err error)
}

// redirected is the answer for a path that moved, false when it did not.
func (s *Site) redirected(ctx context.Context, path string) (to string, status int, err error) {
	if s.Redirects == nil || s.Mode != Public {
		return "", http.StatusNotFound, nil
	}
	return s.Redirects.Redirect(ctx, path)
}
