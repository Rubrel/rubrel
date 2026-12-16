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
	// termItems is how many entries a term page lists.
	termItems = 50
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

// termList lists the entries tagged with the term the view shows, or with a term below it: a page of
// "News" shows what is tagged "Local news". It adds the tag of every collection it read, so that
// publishing an entry there renews the page.
func (b *Builder) termList(ctx context.Context, built *Built, languages content.Locales, term content.Collection, shown content.Entry, mode Mode) error {
	source, ok := b.Content.(TermSource)
	if !ok {
		return nil
	}
	fields, err := source.ReferenceFields(ctx, term.Handle)
	if err != nil {
		return err
	}
	e := built.View.Entry
	roots, err := b.termTranslations(ctx, languages, shown, &built.Tags)
	if err != nil {
		return err
	}
	family, err := b.termFamily(ctx, term.Handle, roots, fields, mode, &built.Tags)
	if err != nil {
		return err
	}
	list := &ListView{Title: titleOf(content.Entry{Data: e.Fields, Slug: e.Slug}), URL: e.URL, Items: []ListItem{}}
	collections, err := b.Content.Collections(ctx)
	if err != nil {
		return err
	}
	for _, c := range collections {
		pattern, routed := ParsePattern(c.URLPattern)
		conditions := termConditions(fields, c.Handle, term.Handle, family)
		if !routed || len(conditions) == 0 {
			continue
		}
		built.Tags.Add("collection:" + c.Handle)
		items, err := b.taggedItems(ctx, c.Handle, pattern, languages, built.View.Locale, conditions, mode)
		if err != nil {
			return err
		}
		list.Items = append(list.Items, items...)
	}
	slices.SortStableFunc(list.Items, func(a, b ListItem) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	list.Items = list.Items[:min(len(list.Items), termItems)]
	built.View.List = list
	return nil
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

func (b *Builder) taggedItems(ctx context.Context, collection string, pattern Pattern, languages content.Locales, locale string, conditions []map[string]any, mode Mode) ([]ListItem, error) {
	filter, _ := json.Marshal(map[string]any{"or": conditions, "locale": map[string]string{"eq": locale}}) // always encodes
	page, err := b.Content.Entries(ctx, collection, content.QueryParams{
		Filter: string(filter), Sort: "-updated_at", PageSize: termItems, Published: mode == Public,
	})
	if err != nil {
		return nil, err
	}
	items := make([]ListItem, 0, len(page.Entries))
	for _, e := range page.Entries {
		items = append(items, ListItem{Title: titleOf(e), URL: pattern.PathIn(languages, e), Description: content.SEOOf(e.Data).Description, UpdatedAt: e.UpdatedAt})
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
