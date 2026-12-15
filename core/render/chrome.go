package render

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/richtext"
)

// The menus and global content a template asks for (F-CONT-07, ADR 0055). Only their published
// copies are shown, in every mode: a preview shows one draft in the site as it is.

// MenuItem is one link of a menu, ready to print.
type MenuItem struct {
	Label string `json:"label"`
	// URL is "" for a heading: an item whose page is offline but that has items under it.
	URL string `json:"url,omitempty"`
	// Current marks the link to the page being shown.
	Current  bool       `json:"current,omitempty"`
	Children []MenuItem `json:"children,omitempty"`
}

// storedItem is one item of a menu as its entry holds it (core/content/menu.schema.json).
type storedItem struct {
	Label    string       `json:"label"`
	URL      string       `json:"url"`
	Entry    string       `json:"entry"`
	Children []storedItem `json:"children"`
}

// MenuQuery says which menu to resolve, and for whom.
type MenuQuery struct {
	Menu, Locale string
	// Current is the address of the page being shown, "" for none.
	Current string
	// MayLink, when set, says whether entries of a collection may be shown to the reader.
	MayLink func(collection string) bool
}

// Menu resolves a published menu: links to entries take the address and title of their published
// copy, and those with no page are left out. It is false when there is no such menu, or nothing of
// it is published. Every object read is recorded in tags.
func Menu(ctx context.Context, reader Content, q MenuQuery, tags *Tags) ([]MenuItem, bool, error) {
	collections, err := reader.Collections(ctx)
	if err != nil {
		return nil, false, err
	}
	data, ok, err := single(ctx, reader, collections, content.KindMenu, q.Menu, q.Locale, tags)
	if err != nil || !ok {
		return nil, false, err
	}
	var stored struct {
		Items []storedItem `json:"items"`
	}
	if err := json.Unmarshal(data.Data, &stored); err != nil {
		return nil, false, fmt.Errorf("menu %s: %w", q.Menu, err)
	}
	pages, err := linkedPages(ctx, reader, collections, linkedIDs(stored.Items), q.MayLink, tags)
	if err != nil {
		return nil, false, err
	}
	return menuItems(stored.Items, pages, q.Current), true, nil
}

// single reads the published entry of a global or a menu in a locale, else in the default one.
func single(ctx context.Context, reader Content, collections []content.Collection, kind content.Kind, handle, locale string, tags *Tags) (content.Entry, bool, error) {
	// Recorded even when there is nothing yet: creating or publishing it must purge the page.
	tags.Add("collection:" + handle)
	tags.Add(TagCollections)
	if !slices.ContainsFunc(collections, func(c content.Collection) bool { return c.Handle == handle && c.Kind == kind }) {
		return content.Entry{}, false, nil
	}
	for _, in := range slices.Compact([]string{locale, content.DefaultLocale}) {
		tags.Add(lookupTag(handle, map[string]string{"locale": in, "slug": handle}))
		filter, _ := json.Marshal(map[string]any{"locale": map[string]string{"eq": in}}) // always encodes
		page, err := reader.Entries(ctx, handle, content.QueryParams{Filter: string(filter), PageSize: 1, Published: true})
		if err != nil {
			return content.Entry{}, false, err
		}
		if len(page.Entries) > 0 {
			tags.Add("entry:" + page.Entries[0].ID)
			return page.Entries[0], true, nil
		}
	}
	return content.Entry{}, false, nil
}

func linkedIDs(items []storedItem) []string {
	var out []string
	for _, item := range items {
		if item.Entry != "" {
			out = append(out, item.Entry)
		}
		out = append(out, linkedIDs(item.Children)...)
	}
	return out
}

type linkedPage struct{ title, url string }

// linkedPages finds the pages of the linked entries, collection by collection.
func linkedPages(ctx context.Context, reader Content, collections []content.Collection, ids []string, mayLink func(string) bool, tags *Tags) (map[string]linkedPage, error) {
	found := map[string]linkedPage{}
	for _, id := range ids {
		tags.Add("entry:" + id)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for _, c := range collections {
		pattern, ok := ParsePattern(c.URLPattern)
		if !ok || (mayLink != nil && !mayLink(c.Handle)) {
			continue
		}
		if err := publishedPages(ctx, reader, c.Handle, pattern, ids, found); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// publishedPages adds to found the pages of those ids that are published entries of one collection.
func publishedPages(ctx context.Context, reader Content, collection string, pattern Pattern, ids []string, found map[string]linkedPage) error {
	for chunk := range slices.Chunk(ids, content.MaxPageSize) {
		filter, _ := json.Marshal(map[string]any{"id": map[string]any{"in": chunk}}) // always encodes
		page, err := reader.Entries(ctx, collection, content.QueryParams{Filter: string(filter), PageSize: len(chunk), Published: true})
		if err != nil {
			return err
		}
		for _, e := range page.Entries {
			// Without {locale} in the pattern, only the default locale has a page.
			if pattern.Localized() || e.Locale == content.DefaultLocale {
				found[e.ID] = linkedPage{title: titleOf(e), url: pattern.Path(e)}
			}
		}
	}
	return nil
}

// menuItems turns stored items into links. An item that leads nowhere stays as a heading when it
// has items under it, and is left out otherwise.
func menuItems(stored []storedItem, pages map[string]linkedPage, current string) []MenuItem {
	var out []MenuItem
	for _, s := range stored {
		item := MenuItem{Label: s.Label, Children: menuItems(s.Children, pages, current)}
		if s.Entry != "" {
			page := pages[s.Entry]
			item.URL = page.url
			if item.Label == "" {
				item.Label = page.title
			}
		} else {
			// Checked on write too; a stored address is never trusted on the way out.
			item.URL, _ = richtext.SafeURL(s.URL)
		}
		item.Current = current != "" && item.URL == current
		if item.Label != "" && (item.URL != "" || len(item.Children) > 0) {
			out = append(out, item)
		}
	}
	return out
}

// chrome adds to a view the menus and global content its template declares.
func (b *Builder) chrome(ctx context.Context, built *Built) error {
	declared := b.Manifest.Templates[built.View.Template]
	for _, name := range declared.Menus {
		items, ok, err := Menu(ctx, b.Content, MenuQuery{Menu: name, Locale: built.View.Locale, Current: currentURL(built.View)}, &built.Tags)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if built.View.Menus == nil {
			built.View.Menus = map[string][]MenuItem{}
		}
		built.View.Menus[name] = items
	}
	return b.globals(ctx, built, declared.Globals)
}

func (b *Builder) globals(ctx context.Context, built *Built, names []string) error {
	if len(names) == 0 {
		return nil
	}
	collections, err := b.Content.Collections(ctx)
	if err != nil {
		return err
	}
	for _, name := range names {
		entry, ok, err := single(ctx, b.Content, collections, content.KindGlobal, name, built.View.Locale, &built.Tags)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		fields, err := b.resolveFields(ctx, built, entryView(entry, "").Fields)
		if err != nil {
			return fmt.Errorf("global %s: %w", name, err)
		}
		if built.View.Globals == nil {
			built.View.Globals = map[string]json.RawMessage{}
		}
		built.View.Globals[name] = fields
	}
	return nil
}

func currentURL(v View) string {
	switch {
	case v.Entry != nil:
		return v.Entry.URL
	case v.List != nil:
		return v.List.URL
	case v.Search != nil:
		return v.Search.Action
	}
	return ""
}
