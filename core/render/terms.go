package render

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/rubrel/rubrel/core/content"
)

// The page of a term (F-CONT-06, ADR 0082): a term is an entry of a classification, so its page is an
// entry page; what it adds is the list of the entries that point to it.

const (
	// termPageItems is how many entries one page of a term lists.
	termPageItems = 50
	// maxMergedTermPage is the last page of a term whose entries come from several collections: they are read
	// from the start of each one to be put in order, so a later page costs more. One collection has
	// maxIndexPage pages, as its index.
	maxMergedTermPage = 20
	// maxTermFamily bounds the terms whose entries a page gathers: the term and its first descendants.
	// The filter grammar allows 20 conditions (ADR 0011).
	maxTermFamily = 20
	// maxTermPages bounds the reads that find the descendants of a term: 100 terms a page.
	maxTermPages = 5
)

// TermSource tells which fields attach terms to content. The content service is one; a Content that is
// not has no term pages, and a classification then shows as any entry.
type TermSource interface {
	ReferenceFields(ctx context.Context, target string) ([]content.ReferenceField, error)
}

// termByPath fills the view with a later page of a term, "/topics/news/page/2". The entry that owns the
// first page's address owns the later ones.
func (b *Builder) termByPath(ctx context.Context, built *Built, languages content.Locales, collections []content.Collection, r Request) (bool, error) {
	base, number := pageOf(r.Path)
	if number == 1 {
		return false, nil
	}
	// A copy: an entry without that page leaves nothing of itself behind but its tags.
	later := *built
	later.View.Styles = b.stylesView()
	r.Path, r.page = base, number
	found, err := b.entryByPath(ctx, &later, languages, collections, r)
	if err == nil && found {
		*built = later
	}
	return found, err
}

// tagged is a collection whose entries may carry a term, and what tells which do.
type tagged struct {
	collection string
	pattern    Pattern
	conditions []map[string]any
}

// termList lists the entries tagged with the term the view shows, or with a term below it: a page of
// "News" shows what is tagged "Local news". It adds the tag of every collection it read, so that
// publishing an entry there renews the page.
//
// It is false when the list has no such page.
func (b *Builder) termList(ctx context.Context, built *Built, languages content.Locales, term content.Collection, shown content.Entry, number int, mode Mode) (bool, error) {
	source, ok := b.Content.(TermSource)
	if !ok {
		return number == 1, nil
	}
	fields, err := source.ReferenceFields(ctx, term.Handle)
	if err != nil {
		return false, err
	}
	roots, err := b.termTranslations(ctx, languages, shown, &built.Tags)
	if err != nil {
		return false, err
	}
	family, err := b.termFamily(ctx, term.Handle, roots, fields, mode, &built.Tags)
	if err != nil {
		return false, err
	}
	collections, err := b.Content.Collections(ctx)
	if err != nil {
		return false, err
	}
	var sources []tagged
	for _, c := range collections {
		pattern, routed := ParsePattern(c.URLPattern)
		conditions := termConditions(fields, c.Handle, term.Handle, family)
		if routed && len(conditions) > 0 {
			built.Tags.Add("collection:" + c.Handle)
			sources = append(sources, tagged{c.Handle, pattern, conditions})
		}
	}
	items, last, err := b.termItems(ctx, sources, languages, built.View.Locale, number, mode)
	if err != nil || (number > 1 && len(items) == 0) {
		return false, err
	}
	e := built.View.Entry
	list := &ListView{Title: titleOf(content.Entry{Data: e.Fields, Slug: e.Slug}), URL: addressOf(e.URL, number), Items: items}
	list.paginate(e.URL, number, termPageItems, last)
	built.View.List = list
	return true, nil
}

// termItems reads one page of what is tagged, newest change first, and one item more when there is a next
// page. last is the last page there may be.
func (b *Builder) termItems(ctx context.Context, sources []tagged, languages content.Locales, locale string, number int, mode Mode) (items []ListItem, last int, err error) {
	skip := (number - 1) * termPageItems
	if len(sources) == 1 {
		items, err = b.taggedItems(ctx, sources[0], languages, locale, skip, termPageItems+1, mode)
		return items, maxIndexPage, err
	}
	items = []ListItem{}
	if number > maxMergedTermPage {
		return items, maxMergedTermPage, nil
	}
	for _, s := range sources {
		found, err := b.taggedItems(ctx, s, languages, locale, 0, skip+termPageItems+1, mode)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, found...)
	}
	slices.SortStableFunc(items, func(a, b ListItem) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	items = items[min(len(items), skip):min(len(items), skip+termPageItems+1)]
	return items, maxMergedTermPage, nil
}

// termConditions are the filters that keep the entries of a collection that carry one of the terms. The
// "parent" field of a classification is what makes it a tree, not a tag.
func termConditions(fields []content.ReferenceField, collection, term string, family []string) []map[string]any {
	var conditions []map[string]any
	for _, f := range fields {
		if f.Collection == collection && (collection != term || f.Key != content.ParentField) {
			conditions = append(conditions, termFilter(f, family))
		}
	}
	return conditions
}

// termFilter is the filter that keeps the entries holding one of the terms in a reference field.
func termFilter(f content.ReferenceField, terms []string) map[string]any {
	if !f.Multiple {
		return map[string]any{f.Key: map[string]any{"in": terms}}
	}
	either := make([]map[string]any, len(terms))
	for i, id := range terms {
		either[i] = map[string]any{f.Key: map[string]any{"contains": id}}
	}
	return map[string]any{"or": either}
}

// taggedItems reads limit entries of a collection that carry the term, after the first offset ones.
func (b *Builder) taggedItems(ctx context.Context, s tagged, languages content.Locales, locale string, offset, limit int, mode Mode) ([]ListItem, error) {
	filter, _ := json.Marshal(map[string]any{"or": s.conditions, "locale": map[string]string{"eq": locale}}) // always encodes
	items := make([]ListItem, 0, min(limit, content.MaxPageSize))
	for len(items) < limit {
		size := min(limit-len(items), content.MaxPageSize)
		page, err := b.Content.Entries(ctx, s.collection, content.QueryParams{
			Filter: string(filter), Sort: latest, PageSize: size, Offset: offset + len(items), Published: mode == Public,
		})
		if err != nil {
			return nil, err
		}
		for _, e := range page.Entries {
			items = append(items, itemOf(languages, s.pattern, e))
		}
		if len(page.Entries) < size {
			break
		}
	}
	return items, nil
}

// termTranslations is the term and the other languages of it: a shared reference field points to the
// term in one of them, and the page lists the entries of its own language.
func (b *Builder) termTranslations(ctx context.Context, languages content.Locales, term content.Entry, tags *Tags) ([]string, error) {
	ids := []string{term.ID}
	source, ok := b.Content.(Languages)
	if !ok || !languages.Multiple() {
		return ids, nil
	}
	group := cmp.Or(term.Group, term.ID)
	tags.Add(translationsTag(group))
	found, err := source.PublishedTranslations(ctx, []string{group})
	for _, t := range found {
		if t.ID != term.ID {
			ids = append(ids, t.ID)
		}
	}
	return ids, err
}

// termFamily is the term and, in a tree, its descendants, the term first, at most maxTermFamily. The
// classification is read once, breadth first from the term.
func (b *Builder) termFamily(ctx context.Context, collection string, roots []string, fields []content.ReferenceField, mode Mode, tags *Tags) ([]string, error) {
	if !slices.Contains(fields, content.ReferenceField{Collection: collection, Key: content.ParentField}) {
		return roots[:min(len(roots), maxTermFamily)], nil
	}
	tags.Add("collection:" + collection)
	parents, order, err := b.parentsOf(ctx, collection, mode)
	if err != nil {
		return nil, err
	}
	family := roots[:min(len(roots), maxTermFamily)]
	for i := 0; i < len(family) && len(family) < maxTermFamily; i++ {
		for _, child := range order {
			if parents[child] == family[i] && !slices.Contains(family, child) && len(family) < maxTermFamily {
				family = append(family, child)
			}
		}
	}
	return family, nil
}

// parentsOf reads the parent of every term, in a stable order, at most maxTermPages pages of them.
func (b *Builder) parentsOf(ctx context.Context, collection string, mode Mode) (parents map[string]string, order []string, err error) {
	parents = map[string]string{}
	after := ""
	for range maxTermPages {
		got, err := b.Content.Entries(ctx, collection, content.QueryParams{
			Fields: content.ParentField, PageSize: content.MaxPageSize, After: after, Sort: "slug", Published: mode == Public,
		})
		if err != nil {
			return nil, nil, err
		}
		for _, e := range got.Entries {
			var data struct {
				Parent string `json:"parent"`
			}
			_ = json.Unmarshal(e.Data, &data) // a parent that is not an ID names nobody
			parents[e.ID] = data.Parent
			order = append(order, e.ID)
		}
		if after = got.Next; after == "" {
			break
		}
	}
	return parents, order, nil
}
