package seo

import (
	"context"
	"encoding/xml"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/render/pagecache"
)

const (
	// maxURLs is how many entries one sitemap file lists, under the 50,000 addresses of the
	// protocol, with room for the home and index pages.
	maxURLs = 45_000
	// llmsItems is how many entries of each collection llms.txt names, the most recent first.
	llmsItems = 100
	// cacheControl lets crawlers and shared caches keep these files a few minutes: they hold public
	// content only and no nonce.
	cacheControl = "public, max-age=300"

	textType = "text/plain; charset=utf-8"
	xmlType  = "application/xml; charset=utf-8"
)

// Public serves what crawlers and agents read besides the pages: robots.txt, the sitemap and
// llms.txt. It reads published content only.
type Public struct {
	Service *Service
	// Manifest is the theme's: it says which home and index pages exist.
	Manifest *render.Manifest
	// SiteURL is the public address of the site, without a final slash. Without it there is no
	// sitemap, which needs absolute addresses; the request's Host is never used instead.
	SiteURL string
	// Cache holds the files (ADR 0012); nil builds them on every request.
	Cache *pagecache.Cache
	// PerFile is how many entries a sitemap file lists; 0 means the default, for tests.
	PerFile int
	// Blocked lists the User-Agent tokens of the agents the administrator blocks (ADR 0085): robots.txt
	// refuses them the site, as the server does. nil lists none.
	Blocked func(ctx context.Context) ([]string, error)
}

var errNoFile = errors.New("no such file")

// Routes serves the files of this package and hands every other path to the site.
func (p *Public) Routes(site http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		build, contentType, ok := p.route(r.URL.Path)
		if !ok || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			site.ServeHTTP(w, r)
			return
		}
		p.serve(w, r, contentType, build)
	})
}

type builder func(ctx context.Context) ([]byte, []string, error)

func (p *Public) route(path string) (builder, string, bool) {
	switch path {
	case "/robots.txt":
		return p.robots, textType, true
	case "/llms.txt":
		return p.llms, textType, true
	case "/sitemap.xml":
		return func(ctx context.Context) ([]byte, []string, error) { return p.sitemap(ctx, 0) }, xmlType, true
	}
	name, ok := strings.CutPrefix(path, "/sitemaps/")
	number, isXML := strings.CutSuffix(name, ".xml")
	n, err := strconv.Atoi(number)
	if !ok || !isXML || err != nil || n < 1 || strconv.Itoa(n) != number {
		return nil, "", false
	}
	return func(ctx context.Context) ([]byte, []string, error) { return p.sitemap(ctx, n) }, xmlType, true
}

func (p *Public) serve(w http.ResponseWriter, r *http.Request, contentType string, build builder) {
	load := func(ctx context.Context) (pagecache.Item, error) {
		body, tags, err := build(ctx)
		return pagecache.Item{Status: http.StatusOK, ContentType: contentType, Body: body, Tags: tags}, err
	}
	var item pagecache.Item
	var err error
	state := pagecache.Miss
	key := "file|" + r.URL.Path
	if p.Cache != nil {
		item, state = p.Cache.Get(key)
	}
	switch {
	case state == pagecache.Fresh:
	case p.Cache != nil:
		item, err = p.Cache.Build(r.Context(), key, load)
	default:
		item, err = load(r.Context())
	}
	switch {
	case errors.Is(err, errNoFile):
		http.Error(w, "not found", http.StatusNotFound)
	case err != nil:
		slog.ErrorContext(r.Context(), "file failed to build", "path", r.URL.Path, "error", err)
		http.Error(w, "unavailable", http.StatusInternalServerError)
	default:
		w.Header().Set("Content-Type", item.ContentType)
		w.Header().Set("Cache-Control", cacheControl)
		_, _ = w.Write(item.Body)
	}
}

const robotsComment = `# Content Signals (https://contentsignals.org) state how this content may be used:
# search: building a search index and showing links and short excerpts.
# ai-input: giving the content to an AI model to answer a question.
# ai-train: training or fine-tuning AI models.
# yes grants, no refuses, and a signal left out states no preference.
`

func (p *Public) robots(ctx context.Context) ([]byte, []string, error) {
	settings, err := p.Service.Settings(ctx)
	if err != nil {
		return nil, nil, err
	}
	var b strings.Builder
	var signals []string
	for _, s := range [][2]string{{"search", settings.Signals.Search}, {"ai-input", settings.Signals.AIInput}, {"ai-train", settings.Signals.AITrain}} {
		if s[1] != "" {
			signals = append(signals, s[0]+"="+s[1])
		}
	}
	if len(signals) > 0 {
		b.WriteString(robotsComment)
	}
	b.WriteString("User-agent: *\n")
	if len(signals) > 0 {
		b.WriteString("Content-Signal: " + strings.Join(signals, ", ") + "\n")
	}
	b.WriteString("Allow: /\nDisallow: /admin/\nDisallow: /api/\nDisallow: /mcp\nDisallow: /preview/\nDisallow: /search\n")
	if p.Blocked != nil {
		blocked, err := p.Blocked(ctx)
		if err != nil {
			return nil, nil, err
		}
		for _, token := range blocked {
			b.WriteString("\nUser-agent: " + token + "\nDisallow: /\n")
		}
	}
	if p.SiteURL != "" {
		b.WriteString("\nSitemap: " + p.SiteURL + "/sitemap.xml\n")
	}
	return []byte(b.String()), []string{Tag}, nil
}

// routed is a collection with pages.
type routed struct {
	content.Collection
	pattern render.Pattern
}

// routes lists the collections that have pages, their handles, and the tags of a file listing them.
func (p *Public) routes(ctx context.Context) (map[string]routed, []string, []string, error) {
	collections, err := p.Service.Store.Collections(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	out, handles, tags := map[string]routed{}, []string{}, []string{Tag, render.TagCollections}
	for _, c := range collections {
		pattern, ok := render.ParsePattern(c.URLPattern)
		if !ok {
			continue
		}
		out[c.Handle] = routed{c, pattern}
		handles = append(handles, c.Handle)
		tags = append(tags, "collection:"+c.Handle)
	}
	return out, handles, tags, nil
}

// address is the path of a listed entry, false when it has no page.
func address(collections map[string]routed, page Page) (string, bool) {
	c, ok := collections[page.Collection]
	if !ok || (!c.pattern.Localized() && page.Locale != content.DefaultLocale) {
		return "", false
	}
	return c.pattern.Path(content.Entry{Locale: page.Locale, Slug: page.Slug}), true
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type urlSet struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapIndex struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 sitemapindex"`
	Files   []sitemapURL `xml:"sitemap"`
}

func document(v any) ([]byte, error) {
	out, err := xml.Marshal(v)
	return append([]byte(xml.Header), out...), err
}

// sitemap builds /sitemap.xml (number 0): every address, or, past one file's worth, the index of the
// numbered files.
func (p *Public) sitemap(ctx context.Context, number int) ([]byte, []string, error) {
	if p.SiteURL == "" {
		return nil, nil, errNoFile
	}
	collections, handles, tags, err := p.routes(ctx)
	if err != nil {
		return nil, nil, err
	}
	total, err := p.Service.Store.CountPages(ctx, handles)
	if err != nil {
		return nil, nil, err
	}
	perFile := p.PerFile
	if perFile <= 0 {
		perFile = maxURLs
	}
	files := max(1, (total+perFile-1)/perFile)
	var body []byte
	switch {
	case number > files || (number > 0 && files == 1):
		return nil, nil, errNoFile
	case number == 0 && files > 1:
		body, err = p.fileIndex(files)
	default:
		body, err = p.urlFile(ctx, collections, handles, max(number, 1), perFile)
	}
	return body, tags, err
}

// fileIndex lists the numbered sitemap files.
func (p *Public) fileIndex(files int) ([]byte, error) {
	index := sitemapIndex{}
	for i := 1; i <= files; i++ {
		index.Files = append(index.Files, sitemapURL{Loc: p.SiteURL + "/sitemaps/" + strconv.Itoa(i) + ".xml"})
	}
	return document(index)
}

// urlFile is one sitemap file of addresses; the first also has the home and index pages.
func (p *Public) urlFile(ctx context.Context, collections map[string]routed, handles []string, number, perFile int) ([]byte, error) {
	set := urlSet{URLs: []sitemapURL{}}
	seen := map[string]bool{}
	add := func(path string, modified time.Time) {
		if seen[path] {
			return
		}
		seen[path] = true
		u := sitemapURL{Loc: p.SiteURL + path}
		if !modified.IsZero() {
			u.LastMod = modified.UTC().Format(time.RFC3339)
		}
		set.URLs = append(set.URLs, u)
	}
	if number == 1 {
		if err := p.listPages(ctx, collections, handles, add); err != nil {
			return nil, err
		}
	}
	pages, err := p.Service.Store.Pages(ctx, handles, (number-1)*perFile, perFile)
	if err != nil {
		return nil, err
	}
	for _, page := range pages {
		if path, ok := address(collections, page); ok {
			add(path, page.ModifiedAt)
		}
	}
	return document(set)
}

// listPages adds the home page and the index pages.
func (p *Public) listPages(ctx context.Context, collections map[string]routed, handles []string, add func(string, time.Time)) error {
	if p.Manifest.Serves("home") {
		add("/", time.Time{})
	}
	listings, err := p.Service.Store.Listings(ctx, handles)
	if err != nil {
		return err
	}
	for _, l := range listings {
		c := collections[l.Collection]
		index, ok := c.pattern.Index()
		_, served := p.Manifest.IndexTemplate(l.Collection)
		if ok && served && (index.Localized() || l.Locale == content.DefaultLocale) {
			add(index.Path(content.Entry{Locale: l.Locale}), time.Time{})
		}
	}
	return nil
}

// llms builds llms.txt (https://llmstxt.org): the site's name, what it is, and its pages by
// collection.
func (p *Public) llms(ctx context.Context) ([]byte, []string, error) {
	settings, err := p.Service.Settings(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !settings.LLMsTxt {
		return nil, nil, errNoFile
	}
	collections, handles, tags, err := p.routes(ctx)
	if err != nil {
		return nil, nil, err
	}
	title := settings.Title
	if title == "" {
		title = p.Manifest.Name
	}
	var b strings.Builder
	b.WriteString("# " + markdown.Text(title) + "\n")
	if settings.Description != "" {
		b.WriteString("\n> " + markdown.Text(settings.Description) + "\n")
	}
	if settings.Details != "" {
		b.WriteString("\n" + strings.TrimSpace(settings.Details) + "\n")
	}
	b.WriteString("\nEvery page is also served as Markdown to a request with `Accept: text/markdown`.\n")
	for _, handle := range handles {
		if err := p.section(ctx, &b, collections, handle); err != nil {
			return nil, nil, err
		}
	}
	return []byte(b.String()), tags, nil
}

func (p *Public) section(ctx context.Context, b *strings.Builder, collections map[string]routed, handle string) error {
	pages, err := p.Service.Store.Pages(ctx, []string{handle}, 0, llmsItems)
	if err != nil {
		return err
	}
	heading := false
	for _, page := range pages {
		path, ok := address(collections, page)
		if !ok {
			continue
		}
		if !heading {
			b.WriteString("\n## " + markdown.Text(collections[handle].Name) + "\n\n")
			heading = true
		}
		title := page.SEO.Title
		if title == "" {
			title = page.Title
		}
		if title == "" {
			title = page.Slug
		}
		b.WriteString("- " + markdown.Link(title, p.SiteURL+path))
		if page.SEO.Description != "" {
			b.WriteString(": " + markdown.Text(page.SEO.Description))
		}
		b.WriteString("\n")
	}
	return nil
}
