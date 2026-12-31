package render

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// The Markdown of the pages that are not an entry (ADR 0022, ADR 0051): the lists and the 404.

const notFoundMarkdown = "# Not found\n\nThis page does not exist.\n"

// entryMarkdown is the entry's title and its block documents.
func (s *Site) entryMarkdown(e *EntryView) (string, error) {
	body, err := s.Markdown.Fields(e.Fields)
	if err != nil {
		return "", err
	}
	var parts []string
	var fields struct {
		Title string `json:"title"`
	}
	_ = json.Unmarshal(e.Fields, &fields) // a title that is not a string leaves it out, as in the HTML page
	if fields.Title != "" {
		parts = append(parts, "# "+markdown.Text(fields.Title))
	}
	if body != "" {
		parts = append(parts, body)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return strings.Join(parts, "\n\n") + "\n", nil
}

// aiMarkdown says which parts of the text above a model wrote. A description for search engines is not in it.
func aiMarkdown(byAI []string) string {
	shown := slices.DeleteFunc(slices.Clone(byAI), func(on string) bool { return strings.HasPrefix(on, content.SEOField+".") })
	if len(shown) == 0 {
		return ""
	}
	return "\n" + markdown.Text("Written in part by AI: "+strings.Join(shown, ", ")+".") + "\n"
}

// listMarkdown is a home or index page: its title, its description, and a link per entry.
func (s *Site) listMarkdown(l *ListView) string {
	var b strings.Builder
	title := l.Title
	if title == "" {
		title = "Home"
	}
	b.WriteString("# " + markdown.Text(title) + "\n")
	if l.Description != "" {
		b.WriteString("\n" + markdown.Text(l.Description) + "\n")
	}
	if len(l.Items) > 0 {
		b.WriteString("\n")
	}
	for _, item := range l.Items {
		s.linkMarkdown(&b, item)
	}
	if l.PreviousURL != "" {
		b.WriteString("\n" + markdown.Link("Newer entries", s.address(l.PreviousURL)) + "\n")
	}
	if l.NextURL != "" {
		b.WriteString("\n" + markdown.Link("Older entries", s.address(l.NextURL)) + "\n")
	}
	return b.String()
}
