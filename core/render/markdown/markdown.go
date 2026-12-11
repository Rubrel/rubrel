// Package markdown writes the Markdown of a block document (ADR 0022, ADR 0038): what an agent reads
// when it asks for a page with Accept: text/markdown. Go renders it from the stored JSON, whatever the
// theme's engine, so a templ or headless site never needs Node for it.
//
// The output is CommonMark. It follows the editor's export (toMarkdown) and is checked against it on
// a shared corpus (testdata/markdown); where the two differ, this one is the safer, and the corpus
// records why.
package markdown

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/blocks"
)

// maxDepth bounds the walk: deeper nodes are left out rather than risking the stack on a hostile tree.
const maxDepth = 64

// Node is a ProseMirror node as stored (ADR 0037).
type Node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []Node         `json:"content,omitempty"`
	Marks   []Mark         `json:"marks,omitempty"`
	Text    string         `json:"text,omitempty"`
}

// Mark is an inline mark (bold, link…).
type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// Writer turns block documents into Markdown with the blocks of a registry.
type Writer struct{ Blocks *blocks.Registry }

// Fields writes the Markdown of an entry: every block document among its top-level fields, in the
// order they are stored. A block document is an object whose type is "doc".
func (w Writer) Fields(raw json.RawMessage) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return "", errNotObject
	}
	var parts []string
	for dec.More() {
		if _, err := dec.Token(); err != nil {
			return "", err
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return "", err
		}
		var doc Node
		if json.Unmarshal(value, &doc) != nil || doc.Type != "doc" {
			continue
		}
		parts = appendNonEmpty(parts, w.Document(doc))
	}
	return strings.Join(parts, "\n\n"), nil
}

// Document writes the Markdown of one document.
func (w Writer) Document(doc Node) string {
	return strings.TrimSpace(w.blocks(doc.Content, 0))
}

func (w Writer) blocks(nodes []Node, depth int) string {
	var parts []string
	for _, n := range nodes {
		parts = appendNonEmpty(parts, w.block(n, depth+1))
	}
	return strings.Join(parts, "\n\n")
}

func (w Writer) block(n Node, depth int) string {
	if depth > maxDepth {
		return ""
	}
	switch n.Type {
	case "paragraph":
		return inline(n.Content)
	case "heading":
		text := inline(n.Content)
		if text == "" {
			return ""
		}
		level := min(max(intAttr(n.Attrs, "level", 1), 1), 6)
		return strings.Repeat("#", level) + " " + text
	case "blockquote":
		return prefixLines(w.blocks(n.Content, depth), "> ", ">")
	case "bulletList", "orderedList":
		return w.list(n, depth)
	case "codeBlock":
		return codeBlock(n)
	case "horizontalRule":
		return "---"
	}
	b, known := w.Blocks.Lookup(n.Type)
	if known && !b.Container {
		return leaf(b, n.Attrs)
	}
	// Layout reads in document order: a container is its children, one after another. An unknown
	// type (a block the theme no longer declares) is treated the same, so its text is not lost.
	return w.blocks(n.Content, depth)
}

// list writes items on consecutive lines, as the editor does; an item's other blocks are indented
// under its marker.
func (w Writer) list(n Node, depth int) string {
	number := min(max(intAttr(n.Attrs, "start", 1), 0), 999_999_999)
	var items []string
	for _, item := range n.Content {
		body := w.itemBlocks(item.Content, depth+1)
		if body == "" {
			continue
		}
		marker := "- "
		if n.Type == "orderedList" {
			marker = strconv.Itoa(number) + ". "
			number++
		}
		indent := strings.Repeat(" ", len(marker))
		items = append(items, marker+strings.TrimPrefix(prefixLines(body, indent, ""), indent))
	}
	return strings.Join(items, "\n")
}

// itemBlocks joins a list item's blocks. A nested list or quote follows its paragraph on the next
// line, as the editor writes it; both may interrupt a paragraph in CommonMark, except an ordered list
// that does not start at 1, which gets a blank line.
func (w Writer) itemBlocks(nodes []Node, depth int) string {
	var out strings.Builder
	for _, n := range nodes {
		text := w.block(n, depth+1)
		if text == "" {
			continue
		}
		if out.Len() > 0 {
			if interrupts(n) {
				out.WriteString("\n")
			} else {
				out.WriteString("\n\n")
			}
		}
		out.WriteString(text)
	}
	return out.String()
}

func interrupts(n Node) bool {
	switch n.Type {
	case "bulletList", "blockquote":
		return true
	case "orderedList":
		return intAttr(n.Attrs, "start", 1) == 1
	}
	return false
}

func codeBlock(n Node) string {
	var text strings.Builder
	for _, c := range n.Content {
		text.WriteString(c.Text)
	}
	code := strings.TrimSuffix(text.String(), "\n")
	if code == "" {
		return ""
	}
	fence := strings.Repeat("`", max(3, longestRun(code, '`')+1))
	language, _ := n.Attrs["language"].(string)
	if !languagePattern.MatchString(language) {
		language = ""
	}
	return fence + language + "\n" + code + "\n" + fence
}

var languagePattern = regexp.MustCompile(`^[A-Za-z0-9_+.#-]{1,40}$`)

// leaf writes a leaf block through the Markdown roles of its props, as the editor's leafMarkdown does.
func leaf(b blocks.Block, attrs map[string]any) string {
	var parts []string
	var label, url string
	for _, p := range b.Markdown {
		value, _ := attrs[p.Name].(string)
		value = trim(value)
		if value == "" {
			continue
		}
		switch p.Role {
		case blocks.RoleHeading:
			parts = append(parts, "## "+escapeProp(value))
		case blocks.RoleParagraph:
			parts = append(parts, escapeProp(value))
		case blocks.RoleLinkLabel:
			label = value
		case blocks.RoleLinkURL:
			url = SafeURL(value)
		}
	}
	if label != "" && url != "" {
		parts = append(parts, "["+escapeProp(label)+"](<"+encodeDestination(url)+">)")
	}
	return strings.Join(parts, "\n\n")
}

func prefixLines(text, prefix, blank string) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line == "" {
			lines[i] = blank
		} else {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}

func appendNonEmpty(parts []string, s string) []string {
	if s == "" {
		return parts
	}
	return append(parts, s)
}

func intAttr(attrs map[string]any, key string, fallback int) int {
	if v, ok := attrs[key].(float64); ok && v > -1e9 && v < 1e9 && v == float64(int(v)) {
		return int(v)
	}
	return fallback
}

func longestRun(s string, c byte) int {
	longest, run := 0, 0
	for i := range len(s) {
		if s[i] == c {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return longest
}
