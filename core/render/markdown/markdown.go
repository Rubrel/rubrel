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
	"cmp"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/richtext"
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
	// Media is where the view builder found the file of an image, file, video or audio block (ADR 0049).
	Media *struct {
		Src      string `json:"src"`
		Alt      string `json:"alt"`
		Filename string `json:"filename"`
	} `json:"media,omitempty"`
	// Embed is the page of an embed block's video (ADR 0102).
	Embed *struct {
		Page  string `json:"page"`
		Label string `json:"label"`
	} `json:"embed,omitempty"`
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
	if known && n.Embed != nil {
		return "[" + escapeProp(n.Embed.Label) + "](" + SafeURL(n.Embed.Page) + ")"
	}
	if known && n.Media != nil {
		return file(b, n)
	}
	if !known {
		// A block the theme no longer declares is read as layout, so its text is not lost.
		return w.blocks(n.Content, depth)
	}
	switch b.Content {
	case blocks.ContentNone:
		return leaf(b, n.Attrs, "")
	case blocks.ContentText:
		return leaf(b, n.Attrs, plainText(n.Content))
	case blocks.ContentTable:
		return join(leaf(b, n.Attrs, ""), table(n.Content, boolAttr(n.Attrs, "headerRow", true)))
	}
	// Layout reads in document order: a container is its children, one after another.
	return join(leaf(b, n.Attrs, ""), w.blocks(n.Content, depth))
}

// file writes an image, or a link to a download, a video or a recording, then the block's own text (caption or link label).
func file(b blocks.Block, n Node) string {
	text := func(key string) string {
		s, _ := n.Attrs[key].(string)
		return strings.TrimSpace(s)
	}
	link := func() string {
		return "[" + escapeProp(cmp.Or(text("label"), n.Media.Filename)) + "](" + SafeURL(n.Media.Src) + ")"
	}
	if n.Type == "file" {
		return link()
	}
	if n.Type != "image" { // a player: what it plays, then its caption
		return join(link(), leaf(b, n.Attrs, ""))
	}
	alt := ""
	if !boolAttr(n.Attrs, "decorative", false) {
		alt = cmp.Or(text("alt"), n.Media.Alt)
	}
	return join("!["+escapeProp(alt)+"]("+SafeURL(n.Media.Src)+")", leaf(b, n.Attrs, ""))
}

func join(parts ...string) string {
	var kept []string
	for _, p := range parts {
		kept = appendNonEmpty(kept, p)
	}
	return strings.Join(kept, "\n\n")
}

func plainText(nodes []Node) string {
	var b strings.Builder
	for _, n := range nodes {
		b.WriteString(n.Text)
	}
	return trim(b.String())
}

func boolAttr(attrs map[string]any, key string, fallback bool) bool {
	if v, ok := attrs[key].(bool); ok {
		return v
	}
	return fallback
}

// table writes a GFM table. GFM always has a header line: without a header row it is left empty. Rows
// with fewer cells than the widest are padded, as the editor does.
func table(rows []Node, headerRow bool) string {
	cells := make([][]string, 0, len(rows))
	width := 1
	for _, row := range rows {
		line := make([]string, 0, len(row.Content))
		for _, c := range row.Content {
			line = append(line, cell(inline(c.Content)))
		}
		width = max(width, len(line))
		cells = append(cells, line)
	}
	write := func(row []string) string {
		out := make([]string, width)
		for i := range out {
			if i < len(row) {
				out[i] = row[i]
			}
		}
		return "| " + strings.Join(out, " | ") + " |"
	}
	var head []string
	if headerRow && len(cells) > 0 {
		head, cells = cells[0], cells[1:]
	}
	rule := make([]string, width)
	for i := range rule {
		rule[i] = "---"
	}
	lines := []string{write(head), write(rule)}
	for _, row := range cells {
		lines = append(lines, write(row))
	}
	return strings.Join(lines, "\n")
}

var (
	cellBreak = regexp.MustCompile(` *(\\| {2})?\n *`)
)

// cell is one line: pipes are escaped, line breaks become <br>.
func cell(markdown string) string {
	markdown = strings.ReplaceAll(trim(markdown), "|", `\|`)
	return cellBreak.ReplaceAllString(markdown, "<br>")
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
func leaf(b blocks.Block, attrs map[string]any, label string) string {
	var parts []string
	var url string
	for _, p := range b.Markdown {
		if rich, ok := attrs[p.Name].([]any); ok {
			parts = appendNonEmpty(parts, richPart(p.Role, rich))
			continue
		}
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
		case blocks.RoleStrong:
			parts = append(parts, "**"+escapeProp(value)+"**")
		case blocks.RoleLinkLabel:
			label = value
		case blocks.RoleLinkURL:
			url = SafeURL(value)
		}
	}
	switch {
	case label == "":
	case url != "":
		parts = append(parts, "["+escapeProp(label)+"](<"+encodeDestination(url)+">)")
	case b.Content == blocks.ContentText:
		parts = append(parts, escapeProp(label)) // a block's own text is kept without a safe URL
	}
	return strings.Join(parts, "\n\n")
}

// richPart writes a rich prop (ADR 0040) as the editor's export does: inline Markdown, under a
// heading marker when that is the prop's role.
func richPart(role string, value []any) string {
	text := richtext.Markdown(value)
	if text != "" && role == blocks.RoleHeading {
		return "## " + text
	}
	return text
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
