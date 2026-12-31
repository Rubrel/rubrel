package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/rubrel/rubrel/core/content"
)

// Content is what the view builder reads: the content service's read side. Nothing else reaches the
// data, so every tag is recorded here (ADR 0012) and engines never query anything (ADR 0038).
type Content interface {
	Collections(ctx context.Context) ([]content.Collection, error)
	Entries(ctx context.Context, collection string, p content.QueryParams) (content.Page, error)
}

// ErrNotFound reports a path that matches no published entry and no template.
var ErrNotFound = errors.New("page not found")

// Tags are the cache tags of a page: one per object it read ("entry:<id>"), in a stable order.
type Tags struct{ set map[string]bool }

// Add records a tag.
func (t *Tags) Add(tag string) {
	if t.set == nil {
		t.set = map[string]bool{}
	}
	t.set[tag] = true
}

// List returns the tags, sorted.
func (t *Tags) List() []string {
	out := make([]string, 0, len(t.set))
	for tag := range t.set {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

// Built is a resolved view and the tags recorded while resolving it.
type Built struct {
	View View
	Tags Tags
	// Sort is how the entry's collection is ordered: an entry of a dated one is an article.
	Sort content.SortMode
	// Alternates are the page in each language, for search engines; none on a one-language site.
	Alternates []Alternate
	// ByAI names the fields and blocks of the entry a model wrote, unless the site does not tell (ADR 0099).
	ByAI []string
}

// Builder resolves the view of a request.
type Builder struct {
	Content  Content
	Manifest *Manifest
	// Styles is the theme's block style configuration (ADR 0042); nil for a theme without one, whose
	// blocks then carry no resolved classes.
	Styles *Styles
	// Assets are the theme's declared stylesheets and fonts (ADR 0047), linked by Go in every page's
	// head, whatever the engine; nil for a theme that declares none.
	Assets *Assets
	// Media resolves what image, file, video and audio blocks show (ADR 0049). Nil, they show nothing.
	Media MediaSource
	// Embeds says what videos hosted elsewhere show (ADR 0102). Nil, they show nothing.
	Embeds EmbedSource
	// MediaOrigins are the origins pages load those files from, besides their own: the content
	// security policy allows them.
	MediaOrigins []string
	// SiteURL is the public address of the site, without a final slash; "" leaves canonical and
	// other absolute addresses out.
	SiteURL string
	// Info, when set, names the site on its home page.
	Info func(ctx context.Context) (SiteInfo, error)
	// EntryMeta, when set, has the last word on the title and description of an entry's page. What it
	// returns is escaped like any other text, and cached with the page.
	EntryMeta func(ctx context.Context, m EntryMeta, page EntryPage) EntryMeta
}

// Request is what the view builder needs to know about a request.
type Request struct {
	Path  string
	Mode  Mode
	Nonce string
	// page is the page of a term's list that is asked for, from 2 on; the path is then the term's.
	page int
}

// Build resolves the view of a path: "/" is the home page, any other path the entry whose
// collection's URL pattern matches it, else a later page of a term or a page of a collection's index. In public mode only published entries are visible.
func (b *Builder) Build(ctx context.Context, r Request) (Built, error) {
	languages, err := languagesOf(ctx, b.Content)
	if err != nil {
		return Built{}, err
	}
	locale, rest := SplitLocale(languages, r.Path)
	built := Built{View: View{
		Theme: b.Manifest.Ref(), Locale: locale, Mode: r.Mode, Nonce: r.Nonce,
		Site: SiteView{DefaultLocale: languages.Default}, Styles: b.stylesView(),
	}}
	if rest == "/" {
		return built, b.home(ctx, &built, languages, r.Mode)
	}
	collections, err := b.Content.Collections(ctx)
	if err != nil {
		return built, err
	}
	built.Tags.Add(TagCollections)
	found, err := b.entryByPath(ctx, &built, languages, collections, r)
	if err == nil && !found {
		found, err = b.termByPath(ctx, &built, languages, collections, r)
	}
	// Entries come first: a page whose address is a collection's index replaces it.
	if err == nil && !found {
		found, err = b.indexByPath(ctx, &built, languages, collections, r)
	}
	if err == nil && !found {
		err = ErrNotFound
	}
	return built, err
}

// entryByPath fills the view with the entry the path names, in the first collection that has it.
func (b *Builder) entryByPath(ctx context.Context, built *Built, languages content.Locales, collections []content.Collection, r Request) (bool, error) {
	for _, c := range collections {
		pattern, ok := ParsePattern(c.URLPattern)
		if !ok {
			continue
		}
		params, ok := pattern.Route(languages, r.Path)
		if !ok {
			continue
		}
		// Every collection the path was looked up in, found or not: a new entry in an earlier one
		// would take the path.
		built.Tags.Add("collection:" + c.Handle)
		built.Tags.Add(lookupTag(c.Handle, params))
		entry, found, err := b.entryPage(ctx, built, languages, c, pattern, params, r.Mode)
		if err != nil {
			return false, err
		}
		if found {
			built.Sort = c.Sort
			return b.completeEntry(ctx, built, languages, c, pattern, entry, r)
		}
	}
	return false, nil
}

// completeEntry adds what a path says beyond its entry: the addresses of its translations and, for a term,
// the entries tagged with it. It is false for a page past the end of a term's list, and for a later page of
// an entry that has no list.
func (b *Builder) completeEntry(ctx context.Context, built *Built, languages content.Locales, c content.Collection, pattern Pattern, e content.Entry, r Request) (bool, error) {
	if r.page > 0 && !c.Classification {
		return false, nil
	}
	if err := b.translated(ctx, built, languages, pattern, e); err != nil || !c.Classification {
		return true, err
	}
	if r.page > 0 {
		// The other languages open at their first page: their later ones do not hold the same entries.
		built.Alternates = nil
	}
	return b.termList(ctx, built, languages, c, e, max(r.page, 1), r.Mode)
}

// indexByPath fills the view with the index page the path names.
func (b *Builder) indexByPath(ctx context.Context, built *Built, languages content.Locales, collections []content.Collection, r Request) (bool, error) {
	for _, c := range collections {
		pattern, ok := ParsePattern(c.URLPattern)
		if !ok {
			continue
		}
		found, err := b.index(ctx, built, languages, c, pattern, r.Path, r.Mode)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

// entryPage fills the view with the entry a path names in one collection. It is false when the
// collection has no such entry, as another collection may own a path of the same shape.
func (b *Builder) entryPage(ctx context.Context, built *Built, languages content.Locales, c content.Collection, pattern Pattern, params map[string]string, mode Mode) (content.Entry, bool, error) {
	entry, err := b.entry(ctx, c.Handle, params, mode)
	if errors.Is(err, ErrNotFound) {
		return entry, false, nil
	}
	if err != nil {
		return entry, false, err
	}
	template, ok := b.Manifest.EntryTemplate(c)
	if !ok {
		return entry, false, fmt.Errorf("%w: entry/%s or entry", ErrNoTemplate, c.Handle)
	}
	built.Tags.Add("entry:" + entry.ID)
	built.View.Template = template
	built.View.Locale = entry.Locale
	return entry, true, b.showEntry(ctx, built, languages, entry, pattern)
}

// ForEntry resolves the view of a known entry, whatever its status: the preview of a draft. The entry
// must belong to a collection with a URL pattern and an entry template, as a published one would.
func (b *Builder) ForEntry(ctx context.Context, e content.Entry, nonce string) (Built, error) {
	languages, err := languagesOf(ctx, b.Content)
	if err != nil {
		return Built{}, err
	}
	built := Built{View: View{
		Theme: b.Manifest.Ref(), Locale: e.Locale, Mode: Preview, Nonce: nonce,
		Site: SiteView{DefaultLocale: languages.Default}, Styles: b.stylesView(),
	}}
	collections, err := b.Content.Collections(ctx)
	if err != nil {
		return built, err
	}
	for _, c := range collections {
		if c.Handle != e.Collection {
			continue
		}
		pattern, ok := ParsePattern(c.URLPattern)
		if !ok {
			return built, fmt.Errorf("%w: the collection %s has no URL pattern, so it has no page", ErrNotFound, c.Handle)
		}
		template, ok := b.Manifest.EntryTemplate(c)
		if !ok {
			return built, fmt.Errorf("%w: entry/%s or entry", ErrNoTemplate, c.Handle)
		}
		built.View.Template = template
		if err := b.showEntry(ctx, &built, languages, e, pattern); err != nil {
			return built, err
		}
		if c.Classification {
			// What visitors find under the term: the drafts of other entries are not this preview's to show.
			_, err = b.termList(ctx, &built, languages, c, e, 1, Public)
		}
		return built, err
	}
	return built, fmt.Errorf("%w: no collection %s", ErrNotFound, e.Collection)
}

// TagSite is on every page that shows what the site says of itself: a change of the settings purges
// them. It is seo.Tag.
const TagSite = "seo"

// TagCollections is on every page resolved through the list of collections: a collection created
// or re-routed can change which one owns a path.
const TagCollections = "collections"

func lookupTag(collection string, params map[string]string) string {
	locale := params["locale"]
	if locale == "" {
		locale = content.DefaultLocale
	}
	return "lookup:" + collection + ":" + locale + ":" + params["slug"]
}

// ChangeTags are the tags to purge when content changed (ADR 0012): the entry's pages, the pages
// that looked for its slug and found another entry or none, and, for a collection-wide change, every
// page of the collection and every page that depended on the list of collections.
func ChangeTags(c content.Change) []string {
	var tags []string
	if c.EntryID != "" {
		tags = append(tags, "entry:"+c.EntryID)
	}
	if c.Group != "" && c.Group != c.EntryID {
		tags = append(tags, translationsTag(c.Group))
	}
	if c.Slug != "" {
		tags = append(tags, lookupTag(c.Collection, map[string]string{"slug": c.Slug, "locale": c.Locale}))
	}
	if c.EntryID == "" || c.Listing {
		tags = append(tags, "collection:"+c.Collection)
	}
	if c.EntryID == "" {
		tags = append(tags, TagCollections)
	}
	return tags
}

// entry finds the entry a matched path names: its published copy, or in preview the working copy.
func (b *Builder) entry(ctx context.Context, collection string, params map[string]string, mode Mode) (content.Entry, error) {
	filter := map[string]map[string]string{"slug": {"eq": params["slug"]}}
	locale := params["locale"]
	if locale == "" {
		locale = content.DefaultLocale
	}
	filter["locale"] = map[string]string{"eq": locale}
	raw, _ := json.Marshal(filter) // a map of strings always encodes
	// The public never sees a working copy (ADR 0044).
	page, err := b.Content.Entries(ctx, collection, content.QueryParams{Filter: string(raw), PageSize: 1, Published: mode == Public})
	switch {
	case errors.Is(err, content.ErrInvalidQuery):
		return content.Entry{}, ErrNotFound // a slug or locale outside the grammar names nothing
	case err != nil:
		return content.Entry{}, err
	case len(page.Entries) == 0:
		return content.Entry{}, ErrNotFound
	}
	return page.Entries[0], nil
}

// showEntry puts an entry in the view, with the styles of its blocks resolved (ADR 0042): the page's
// public and preview forms go through here, so they print the same classes and the same related entries.
func (b *Builder) showEntry(ctx context.Context, built *Built, languages content.Locales, e content.Entry, pattern Pattern) error {
	v := &built.View
	v.Entry = entryView(e, pattern.PathIn(languages, e))
	fields, err := b.resolveFields(ctx, built, v.Entry.Fields)
	if err != nil {
		return fmt.Errorf("entry %s: %w", e.ID, err)
	}
	v.Entry.Fields = fields
	if err := b.markAI(ctx, built, e); err != nil {
		return err
	}
	if err := b.related(ctx, built, languages, e); err != nil {
		return fmt.Errorf("entries related to %s: %w", e.ID, err)
	}
	return nil
}

// markAI tells what a model wrote in the entry. The site's settings are read only when there is something
// to tell.
func (b *Builder) markAI(ctx context.Context, built *Built, e content.Entry) error {
	marks := content.AIMarksOf(e.Data)
	if len(marks) == 0 {
		return nil
	}
	if b.Info != nil {
		built.Tags.Add(TagSite)
		if info, err := b.Info(ctx); err != nil || info.HideAI {
			return err
		}
	}
	for _, m := range marks {
		built.ByAI = append(built.ByAI, m.On)
	}
	return nil
}

// resolveFields resolves the styles and files of the blocks in some fields for the view.
func (b *Builder) resolveFields(ctx context.Context, built *Built, raw json.RawMessage) (json.RawMessage, error) {
	fields, custom, err := b.Styles.Resolve(raw)
	if err != nil {
		return nil, fmt.Errorf("resolve the styles: %w", err)
	}
	fields, assets, err := ResolveMedia(ctx, b.Media, built.View.Locale, fields)
	if err != nil {
		return nil, fmt.Errorf("resolve the files: %w", err)
	}
	fields, stills, tags, err := ResolveEmbeds(ctx, b.Embeds, b.Media, fields)
	if err != nil {
		return nil, fmt.Errorf("resolve the embeds: %w", err)
	}
	for _, tag := range tags {
		built.Tags.Add(tag)
	}
	for _, id := range append(assets, stills...) {
		built.Tags.Add("asset:" + id)
	}
	if built.View.Styles != nil {
		built.View.Styles.Custom = append(built.View.Styles.Custom, custom...)
	}
	return fields, nil
}

// fileSources are the img-src and media-src of a page's content security policy: the library's files. Players
// load nothing from elsewhere (ADR 0102).
func (b *Builder) fileSources() string {
	origins := strings.Join(append([]string{""}, b.MediaOrigins...), " ")
	return "img-src 'self' data:" + origins + "; media-src 'self'" + origins
}

// stylesView is what every page of the theme shares: its stylesheet.
func (b *Builder) stylesView() *StylesView {
	if b.Styles == nil {
		return nil
	}
	return &StylesView{Stylesheet: b.Styles.Sheet.URL()}
}

func entryView(e content.Entry, url string) *EntryView {
	fields := e.Data
	if len(fields) == 0 {
		fields = json.RawMessage("{}")
	}
	return &EntryView{
		ID: e.ID, Collection: e.Collection, Slug: e.Slug, Locale: e.Locale, Status: e.Status,
		SchemaVersion: e.SchemaVersion, URL: url, Fields: slices.Clone(fields),
		CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
