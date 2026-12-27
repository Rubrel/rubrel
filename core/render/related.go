package render

import (
	"context"
	"strings"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// The entries related to the one a page shows (F-RECH-03, ADR 0093).

// relatedItems is how many related entries a page shows.
const relatedItems = 6

// RelatedSource lists the published entries related to an entry, whatever the entry's own status. The
// content service is one; a Content that is not shows none.
type RelatedSource interface {
	PublishedRelated(ctx context.Context, e content.Entry, limit int) (content.RelatedList, error)
}

// related adds to the view the related entries that have a page. It asks for more than it shows: an
// editor may pin an entry of a collection without pages.
func (b *Builder) related(ctx context.Context, built *Built, languages content.Locales, e content.Entry) error {
	source, ok := b.Content.(RelatedSource)
	if !ok {
		return nil
	}
	list, err := source.PublishedRelated(ctx, e, content.MaxRelated)
	if err != nil {
		return err
	}
	// Shown or not: an offline pin comes with its publication, a deleted term stops counting.
	for _, id := range list.Sources {
		built.Tags.Add("entry:" + id)
	}
	for _, group := range list.Groups {
		built.Tags.Add(translationsTag(group))
	}
	if len(list.Entries) == 0 {
		return nil
	}
	collections, err := b.Content.Collections(ctx)
	if err != nil {
		return err
	}
	patterns := map[string]Pattern{}
	for _, c := range collections {
		if pattern, routed := ParsePattern(c.URLPattern); routed {
			patterns[c.Handle] = pattern
		}
	}
	for _, r := range list.Entries {
		pattern, routed := patterns[r.Entry.Collection]
		if !routed || !pattern.Serves(languages, r.Entry.Locale) {
			continue
		}
		built.Tags.Add("entry:" + r.Entry.ID)
		built.View.Related = append(built.View.Related, itemOf(languages, pattern, r.Entry))
		if len(built.View.Related) == relatedItems {
			break
		}
	}
	return nil
}

// itemOf is an entry in a list of links.
func itemOf(languages content.Locales, pattern Pattern, e content.Entry) ListItem {
	return ListItem{Title: titleOf(e), URL: pattern.PathIn(languages, e), Description: content.SEOOf(e.Data).Description, UpdatedAt: e.UpdatedAt}
}

// relatedMarkdown is the related entries as links, after the Markdown of an entry.
func (s *Site) relatedMarkdown(items []ListItem) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## Related\n\n")
	for _, item := range items {
		s.linkMarkdown(&b, item)
	}
	return b.String()
}

// linkMarkdown writes one entry of a list as a list item.
func (s *Site) linkMarkdown(b *strings.Builder, item ListItem) {
	b.WriteString("- " + markdown.Link(item.Title, s.address(item.URL)))
	if item.Description != "" {
		b.WriteString(": " + markdown.Text(item.Description))
	}
	b.WriteString("\n")
}

// address is a path of the site, absolute when the site knows its own address.
func (s *Site) address(path string) string {
	if absolute := s.Builder.absolute(path); absolute != "" {
		return absolute
	}
	return path
}
