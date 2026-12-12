// Package richtext reads the rich text of a block prop (x-rubrel-inline "rich", ADR 0040): an array of
// ProseMirror text nodes with the marks bold, italic, code and link. The editor does the same in
// TypeScript (admin/src/theme/rich.ts); both are tested on testdata/corpus.json.
package richtext

import (
	"slices"
	"strings"
)

// Node is a run of text with its marks, outermost first.
type Node struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Marks []Mark `json:"marks,omitempty"`
}

// Mark is bold, italic, code or link; only a link has attributes.
type Mark struct {
	Type  string `json:"type"`
	Attrs *Attrs `json:"attrs,omitempty"`
}

// Attrs holds the address of a link.
type Attrs struct {
	Href string `json:"href"`
}

// order is the one order marks are stored and rendered in.
var order = []string{"link", "bold", "italic", "code"}

// Read turns a decoded JSON value into the one stored form, whatever it holds: text nodes only, known
// marks, safe links, equal neighbours merged, no empty node.
func Read(value any) []Node {
	items, _ := value.([]any)
	var nodes []Node
	for _, item := range items {
		raw, _ := item.(map[string]any)
		text, _ := raw["text"].(string)
		if raw["type"] != "text" || text == "" {
			continue
		}
		marks := readMarks(raw["marks"])
		if last := len(nodes) - 1; last >= 0 && slices.EqualFunc(nodes[last].Marks, marks, sameMark) {
			nodes[last].Text += text
			continue
		}
		nodes = append(nodes, Node{Type: "text", Text: text, Marks: marks})
	}
	return nodes
}

func readMark(value any) (Mark, bool) {
	raw, _ := value.(map[string]any)
	kind, _ := raw["type"].(string)
	if kind != "link" {
		return Mark{Type: kind}, slices.Contains(order, kind)
	}
	attrs, _ := raw["attrs"].(map[string]any)
	href, _ := attrs["href"].(string)
	href, ok := SafeURL(href)
	return Mark{Type: kind, Attrs: &Attrs{Href: href}}, ok
}

// readMarks keeps at most one mark of each type, in the stored order; code takes no other mark with it.
func readMarks(value any) []Mark {
	items, _ := value.([]any)
	found := map[string]Mark{}
	for _, item := range items {
		if mark, ok := readMark(item); ok {
			if _, seen := found[mark.Type]; !seen {
				found[mark.Type] = mark
			}
		}
	}
	if code, ok := found["code"]; ok {
		return []Mark{code}
	}
	var marks []Mark
	for _, kind := range order {
		if mark, ok := found[kind]; ok {
			marks = append(marks, mark)
		}
	}
	return marks
}

func sameMark(a, b Mark) bool {
	if a.Type != b.Type {
		return false
	}
	return a.Attrs == nil || *a.Attrs == *b.Attrs
}

// PlainText is the text of a value, marks dropped: for search, summaries and lengths.
func PlainText(value any) string {
	var text strings.Builder
	for _, node := range Read(value) {
		text.WriteString(node.Text)
	}
	return text.String()
}
