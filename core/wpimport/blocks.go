package wpimport

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/rubrel/rubrel/core/richtext"
)

// Block is a node of Rubrel's block document, the JSON a blocks field holds: a block with its attributes
// and children, or a run of text with its marks.
type Block struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []Block        `json:"content,omitempty"`
	Text    string         `json:"text,omitempty"`
	Marks   []Mark         `json:"marks,omitempty"`
}

// Mark is bold, italic, code or a link.
type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// Document wraps blocks as the document of a blocks field.
func Document(blocks []Block) json.RawMessage {
	raw, _ := json.Marshal(Block{Type: "doc", Content: blocks}) // plain values always encode
	return raw
}

// Note is something the conversion could not carry over faithfully: what a person has to look at.
type Note struct {
	// Kind is "block" (a block with no equivalent), "shortcode", "html" (custom HTML kept as code),
	// "embed" (an address in the place of a player), "media" (a file that could not come), "script" (code
	// removed).
	Kind, Name string
}

// MediaRef is a file a document points to: by address, and by its ID in WordPress when a block says it.
type MediaRef struct {
	URL, ID string
}

// Asset is the Rubrel file standing for a MediaRef.
type Asset struct {
	ID string
	// Alt is the alternative text WordPress held for the file, used when the document gives none.
	Alt string
}

// Converter turns WordPress content, HTML with or without the comments that delimit blocks, into
// Rubrel blocks. It reads the content as data: the markup of WordPress and of Gutenberg is read, never
// copied. What has no equivalent stays visible, as a flagged placeholder, and is listed in Notes.
type Converter struct {
	// Media finds the asset of a file; nil means no file can be had, and images become placeholders.
	Media func(MediaRef) (Asset, bool)
	// Notes lists what a person must look at, in the order met.
	Notes []Note
}

// PlaceholderPrefix starts the text of every placeholder, so that they can be found.
const PlaceholderPrefix = "To rework:"

// maxSource bounds the HTML a placeholder keeps.
const maxSource = 20_000

// Convert converts content.
func (c *Converter) Convert(content string) []Block {
	content = captions(content)
	// The parser reads anything, and a string is a reader that cannot fail.
	nodes, _ := html.ParseFragment(strings.NewReader(content), &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div"})
	return c.flow(nodes)
}

var (
	captionShortcode = regexp.MustCompile(`(?is)\[caption[^\]]*\](.*?)\[/caption\]`)
	blockComment     = regexp.MustCompile(`^\s*wp:([a-z0-9_/-]+)\s*(\{.*\})?\s*(/)?\s*$`)
	closeComment     = regexp.MustCompile(`^\s*/wp:([a-z0-9_/-]+)\s*$`)
	blankLine        = regexp.MustCompile(`\n[ \t\r]*\n\s*`)
	spaces           = regexp.MustCompile(`[ \t\r\n\f]+`)
	shortcode        = regexp.MustCompile(`\[(/?)([A-Za-z_][\w-]*)((?:\s[^\]]*)?)\]`)
	onlyShortcodes   = regexp.MustCompile(`^\s*(?:\[/?[A-Za-z_][\w-]*(?:\s[^\]]*)?\]\s*)+$`)
	sizeSuffix       = regexp.MustCompile(`-\d+x\d+(\.[A-Za-z0-9]+)$`)
)

// captions turns the classic caption shortcode into a figure, so that its picture is an image with a
// caption and not a flagged shortcode.
func captions(s string) string {
	return captionShortcode.ReplaceAllString(s, "<figure>$1</figure>")
}

func (c *Converter) note(kind, name string) { c.Notes = append(c.Notes, Note{Kind: kind, Name: name}) }

func (c *Converter) placeholder(kind, name, source string) Block {
	c.note(kind, name)
	message := map[string]string{
		"block":     "the block %s was not converted.",
		"shortcode": "the shortcode %s was not converted.",
		"html":      "custom HTML (%s) was kept as code.",
		"embed":     "the embedded content %s was not converted.",
		"media":     "the file %s was not imported.",
	}[kind]
	b := Block{Type: "blockquote", Content: []Block{paragraph(text(PlaceholderPrefix + " " + fmt.Sprintf(message, name)))}}
	if source = strings.TrimSpace(source); source != "" {
		b.Content = append(b.Content, Block{Type: "codeBlock", Content: text(truncate(source, maxSource))})
	}
	return b
}

func text(s string, marks ...Mark) []Block {
	if s == "" {
		return nil
	}
	return []Block{{Type: "text", Text: s, Marks: marks}}
}

func paragraph(content []Block) Block { return Block{Type: "paragraph", Content: content} }

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func isTag(n *html.Node, tags ...atom.Atom) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, t := range tags {
		if n.DataAtom == t {
			return true
		}
	}
	return false
}

func outerHTML(nodes ...*html.Node) string {
	var b strings.Builder
	for _, n := range nodes {
		_ = html.Render(&b, n) // a strings.Builder does not fail
	}
	return b.String()
}

// flow converts a run of siblings: block comments, elements and loose text.
func (c *Converter) flow(nodes []*html.Node) []Block {
	var out, run []Block
	flush := func() {
		if p, ok := c.finish(run); ok {
			out = append(out, c.checkShortcodes(p)...)
		}
		run = nil
	}
	for i := 0; i < len(nodes); i++ {
		n := nodes[i]
		switch {
		case n.Type == html.CommentNode:
			blocks, end, ok := c.commentBlock(nodes, i, flush)
			if ok {
				out = append(out, blocks...)
				i = end
			}
		case n.Type == html.TextNode:
			paragraphsOf(n.Data, &run, flush)
		case n.Type == html.ElementNode && c.inlineOnly(n):
			c.inline(n, mods{}, &run)
		case n.Type == html.ElementNode:
			flush()
			out = append(out, c.element(n)...)
		}
	}
	flush()
	return out
}

// paragraphsOf adds loose text to the run (flush ends the paragraph it holds), ending the paragraph at each blank line.
func paragraphsOf(data string, run *[]Block, flush func()) {
	parts := blankLine.Split(data, -1)
	for j, part := range parts {
		*run = append(*run, text(collapse(part))...)
		if j < len(parts)-1 {
			flush()
		}
	}
}

// commentBlock converts the block a comment opens at nodes[i], calling flush before it; end is the index
// of the node that closes it. ok is false for a comment that opens no block.
func (c *Converter) commentBlock(nodes []*html.Node, i int, flush func()) (blocks []Block, end int, ok bool) {
	name, attrs, selfClosed, ok := openComment(nodes[i].Data)
	if !ok {
		return nil, i, false
	}
	end = i
	var inner []*html.Node
	if !selfClosed {
		end = matching(nodes, i, name)
		inner = nodes[i+1 : end]
	}
	flush()
	return c.wpBlock(name, attrs, inner), end, true
}

// openComment reads <!-- wp:name {"json":1} --> and its self-closing form.
func openComment(data string) (name string, attrs map[string]any, selfClosed, ok bool) {
	m := blockComment.FindStringSubmatch(data)
	if m == nil {
		return "", nil, false, false
	}
	if m[2] != "" {
		_ = json.Unmarshal([]byte(m[2]), &attrs) // attributes that are not an object are ignored
	}
	name = strings.TrimPrefix(m[1], "core/")
	return name, attrs, m[3] == "/", true
}

// matching finds the comment that closes the block opened at nodes[i], counting blocks of the same
// name inside it; len(nodes) when the content never closes it.
func matching(nodes []*html.Node, i int, name string) int {
	depth := 0
	for j := i + 1; j < len(nodes); j++ {
		if nodes[j].Type != html.CommentNode {
			continue
		}
		if m := closeComment.FindStringSubmatch(nodes[j].Data); m != nil && strings.TrimPrefix(m[1], "core/") == name {
			if depth == 0 {
				return j
			}
			depth--
		} else if n, _, self, ok := openComment(nodes[j].Data); ok && n == name && !self {
			depth++
		}
	}
	return len(nodes)
}

func collapse(s string) string { return spaces.ReplaceAllString(s, " ") }

// mods are the marks in force while reading inline content.
type mods struct {
	bold, italic, code bool
	href               string
}

func (m mods) marks() []Mark {
	if m.code {
		return []Mark{{Type: "code"}}
	}
	var out []Mark
	if m.href != "" {
		out = append(out, Mark{Type: "link", Attrs: map[string]any{"href": m.href}})
	}
	if m.bold {
		out = append(out, Mark{Type: "bold"})
	}
	if m.italic {
		out = append(out, Mark{Type: "italic"})
	}
	return out
}

var blockTags = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Ul: true, atom.Ol: true, atom.Li: true, atom.Blockquote: true, atom.Pre: true, atom.Hr: true, atom.Figure: true,
	atom.Table: true, atom.Img: true, atom.Iframe: true, atom.Video: true, atom.Audio: true, atom.Section: true,
	atom.Article: true, atom.Aside: true, atom.Header: true, atom.Footer: true, atom.Main: true, atom.Nav: true,
	atom.Details: true, atom.Form: true, atom.Script: true, atom.Style: true, atom.Object: true, atom.Embed: true,
	atom.Noscript: true, atom.Svg: true, atom.Dl: true, atom.Address: true, atom.Fieldset: true,
}

// inlineOnly says an element holds text and its marks, and no block.
func (c *Converter) inlineOnly(n *html.Node) bool {
	if blockTags[n.DataAtom] {
		return false
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if ch.Type == html.ElementNode && !c.inlineOnly(ch) {
			return false
		}
	}
	return true
}

// inline appends the text of n with its marks.
func (c *Converter) inline(n *html.Node, m mods, out *[]Block) {
	switch n.Type {
	case html.TextNode:
		*out = append(*out, text(collapse(n.Data), m.marks()...)...)
		return
	case html.ElementNode:
	default:
		return
	}
	switch n.DataAtom {
	case atom.Strong, atom.B:
		m.bold = true
	case atom.Em, atom.I, atom.Cite:
		m.italic = true
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		m.code = true
	case atom.A:
		if href, ok := richtext.SafeURL(attr(n, "href")); ok {
			m.href = href
		}
	case atom.Br:
		*out = append(*out, text(" ")...)
		return
	case atom.Sup, atom.Sub, atom.Del, atom.S, atom.Strike, atom.U, atom.Ins, atom.Mark, atom.Small, atom.Span, atom.Abbr, atom.Q, atom.Time, atom.Label, atom.Font, atom.Big, atom.Bdi, atom.Bdo, atom.Dfn, atom.Var, atom.Wbr:
		// Their text stays; Rubrel has no mark for them.
	default:
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		c.inline(ch, m, out)
	}
}

// finish merges the text nodes of a run that share their marks, trims it, and makes it a paragraph.
func (c *Converter) finish(run []Block) (Block, bool) {
	content := mergeText(run)
	if len(content) == 0 {
		return Block{}, false
	}
	content[0].Text = strings.TrimLeft(content[0].Text, " ")
	last := len(content) - 1
	content[last].Text = strings.TrimRight(content[last].Text, " ")
	content = trimEmpty(content)
	return paragraph(content), len(content) > 0
}

func trimEmpty(nodes []Block) []Block {
	out := nodes[:0:0]
	for _, n := range nodes {
		if n.Text != "" {
			out = append(out, n)
		}
	}
	return out
}

func sameMarks(a, b []Mark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Type != b[i].Type || fmt.Sprint(a[i].Attrs) != fmt.Sprint(b[i].Attrs) {
			return false
		}
	}
	return true
}

func mergeText(nodes []Block) []Block {
	var out []Block
	for _, n := range nodes {
		if last := len(out) - 1; last >= 0 && sameMarks(out[last].Marks, n.Marks) {
			out[last].Text += n.Text
			continue
		}
		out = append(out, n)
	}
	return out
}

// plain is the text of inline content.
func plain(nodes []Block) string {
	var b strings.Builder
	for _, n := range nodes {
		b.WriteString(n.Text)
	}
	return b.String()
}

// checkShortcodes flags the shortcodes a paragraph holds: a paragraph that is only shortcodes becomes a
// placeholder; one that holds text keeps it, with what looks like a shortcode listed.
func (c *Converter) checkShortcodes(p Block) []Block {
	s := plain(p.Content)
	if onlyShortcodes.MatchString(s) {
		return []Block{c.placeholder("shortcode", shortcode.FindStringSubmatch(s)[2], s)}
	}
	for _, m := range shortcode.FindAllStringSubmatch(s, -1) {
		// "[sic]" and "[1]" are text; a shortcode takes attributes or closes.
		if m[1] == "/" || strings.Contains(m[3], "=") {
			c.note("shortcode", m[2])
		}
	}
	return []Block{p}
}

// element converts one HTML element that is not inline.
func (c *Converter) element(n *html.Node) []Block {
	children := childNodes(n)
	switch n.DataAtom {
	case atom.P:
		return c.flow(children)
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		var run []Block
		for _, ch := range children {
			c.inline(ch, mods{}, &run)
		}
		if p, ok := c.finish(run); ok {
			level := int(n.Data[1] - '0')
			return []Block{{Type: "heading", Attrs: map[string]any{"level": level}, Content: p.Content}}
		}
		return nil
	case atom.Ul, atom.Ol:
		return c.list(n)
	case atom.Blockquote:
		if inner := c.flow(children); len(inner) > 0 {
			return []Block{{Type: "blockquote", Content: inner}}
		}
		return nil
	case atom.Pre:
		return codeBlock(n)
	case atom.Hr:
		return []Block{{Type: "horizontalRule"}}
	case atom.Img:
		return c.image(n, nil, "")
	case atom.Figure:
		return c.figure(n)
	case atom.Table:
		return c.table(n)
	case atom.Iframe:
		return []Block{c.embed(attr(n, "src"), "iframe")}
	case atom.Video, atom.Audio:
		return c.media(n)
	case atom.Script, atom.Style, atom.Svg:
		c.note("script", n.Data)
		return nil
	case atom.Noscript:
		return nil
	case atom.Form, atom.Object, atom.Embed:
		return []Block{c.placeholder("html", n.Data, outerHTML(n))}
	case atom.Details:
		return c.details(n, nil)
	default:
		return c.flow(children)
	}
}

func childNodes(n *html.Node) []*html.Node {
	var out []*html.Node
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		out = append(out, ch)
	}
	return out
}

func codeBlock(n *html.Node) []Block {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		if isTag(x, atom.Br) {
			b.WriteByte('\n')
		}
		for ch := x.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(n)
	s := strings.Trim(b.String(), "\n")
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return []Block{{Type: "codeBlock", Content: text(s)}}
}

func (c *Converter) list(n *html.Node) []Block {
	kind := "bulletList"
	if n.DataAtom == atom.Ol {
		kind = "orderedList"
	}
	var items []Block
	for _, li := range childNodes(n) {
		if !isTag(li, atom.Li) {
			continue
		}
		if content := c.listItem(li); content != nil {
			items = append(items, Block{Type: "listItem", Content: content})
		}
	}
	if len(items) == 0 {
		return nil
	}
	return []Block{{Type: kind, Content: items}}
}

// listItem reads the text of an item, then the lists inside it; nil for an item with nothing in it.
func (c *Converter) listItem(li *html.Node) []Block {
	var run, nested []Block
	for _, ch := range childNodes(li) {
		switch {
		case ch.Type == html.CommentNode:
		case ch.Type == html.ElementNode && isTag(ch, atom.Ul, atom.Ol):
			nested = append(nested, c.list(ch)...)
		case ch.Type == html.ElementNode && !c.inlineOnly(ch):
			if p, ok := c.finish(run); ok {
				nested = append([]Block{p}, nested...)
				run = nil
			}
			nested = append(nested, c.element(ch)...)
		default:
			c.inline(ch, mods{}, &run)
		}
	}
	if p, ok := c.finish(run); ok {
		return append([]Block{p}, nested...)
	}
	switch {
	case len(nested) == 0:
		return nil
	case nested[0].Type != "paragraph":
		// An item starts with a paragraph, even an empty one, before the list it holds.
		return append([]Block{paragraph(nil)}, nested...)
	}
	return nested
}

// image converts a picture. caption is the text WordPress shows under it; node is the <img>.
func (c *Converter) image(img *html.Node, ids map[string]any, caption string) []Block {
	src := attr(img, "src")
	if src == "" {
		src = attr(img, "data-src")
	}
	ref := MediaRef{URL: src}
	if id, ok := ids["id"].(float64); ok {
		ref.ID = strconv.Itoa(int(id))
	}
	if src == "" && ref.ID == "" {
		return nil
	}
	asset, ok := Asset{}, false
	if c.Media != nil {
		asset, ok = c.Media(ref)
	}
	if !ok {
		// The picture is not coming; what was written under it is kept.
		out := []Block{c.placeholder("media", cmp.Or(src, ref.ID), "")}
		if caption = strings.TrimSpace(collapse(caption)); caption != "" {
			out = append(out, paragraph(text(caption)))
		}
		return out
	}
	alt := strings.TrimSpace(cmp.Or(attr(img, "alt"), asset.Alt))
	attrs := map[string]any{"asset": asset.ID, "alt": truncate(alt, 1000), "decorative": alt == ""}
	if caption = strings.TrimSpace(collapse(caption)); caption != "" {
		attrs["caption"] = truncate(caption, 500)
	}
	return []Block{{Type: "image", Attrs: attrs}}
}

// figure is a picture with a caption, a table with one, or a wrapper.
func (c *Converter) figure(n *html.Node) []Block {
	var img *html.Node
	var caption strings.Builder
	var rest []*html.Node
	for _, ch := range childNodes(n) {
		switch {
		case isTag(ch, atom.Figcaption):
			caption.WriteString(textOf(ch))
		case ch.Type == html.TextNode && img != nil:
			caption.WriteString(ch.Data)
		case firstImg(ch) != nil && img == nil && !isTag(ch, atom.Table):
			img = firstImg(ch)
		default:
			rest = append(rest, ch)
		}
	}
	if img == nil {
		return c.flow(rest)
	}
	return append(c.image(img, nil, caption.String()), c.flow(rest)...)
}

func firstImg(n *html.Node) *html.Node {
	if isTag(n, atom.Img) {
		return n
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if found := firstImg(ch); found != nil {
			return found
		}
	}
	return nil
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(x *html.Node) {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		for ch := x.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	walk(n)
	return b.String()
}

func (c *Converter) table(n *html.Node) []Block {
	t := &tableReader{c: c}
	t.walk(n)
	if len(t.rows) == 0 {
		return nil
	}
	return []Block{{Type: "table", Attrs: map[string]any{"headerRow": t.header, "caption": truncate(t.caption, 300)}, Content: t.rows}}
}

// tableReader collects the rows of a table, wherever its sections put them.
type tableReader struct {
	c       *Converter
	rows    []Block
	header  bool
	caption string
}

func (t *tableReader) walk(x *html.Node) {
	for _, ch := range childNodes(x) {
		switch {
		case isTag(ch, atom.Caption):
			t.caption = strings.TrimSpace(collapse(textOf(ch)))
		case isTag(ch, atom.Thead):
			t.header = true
			t.walk(ch)
		case isTag(ch, atom.Tbody, atom.Tfoot):
			t.walk(ch)
		case isTag(ch, atom.Tr):
			t.row(ch)
		}
	}
}

func (t *tableReader) row(tr *html.Node) {
	var cells []Block
	allHeads := true
	for _, cell := range childNodes(tr) {
		if !isTag(cell, atom.Td, atom.Th) {
			continue
		}
		allHeads = allHeads && cell.DataAtom == atom.Th
		var run []Block
		for _, in := range childNodes(cell) {
			t.c.inline(in, mods{}, &run)
		}
		content := text(" ")
		if p, ok := t.c.finish(run); ok {
			content = p.Content
		}
		cells = append(cells, Block{Type: "tableCell", Content: content})
	}
	if len(cells) > 0 {
		t.header = t.header || (len(t.rows) == 0 && allHeads)
		t.rows = append(t.rows, Block{Type: "tableRow", Content: cells})
	}
}

func (c *Converter) embed(address, provider string) Block {
	href, ok := richtext.SafeURL(address)
	if !ok {
		return c.placeholder("embed", cmp.Or(provider, "embed"), address)
	}
	c.note("embed", cmp.Or(provider, "embed"))
	return paragraph(text(href, Mark{Type: "link", Attrs: map[string]any{"href": href}}))
}

// media converts a video or an audio element into a file of the library.
func (c *Converter) media(n *html.Node) []Block {
	src := attr(n, "src")
	for _, ch := range childNodes(n) {
		if isTag(ch, atom.Source) && src == "" {
			src = attr(ch, "src")
		}
	}
	return c.file(MediaRef{URL: src}, n.Data, "")
}

func (c *Converter) file(ref MediaRef, name, label string) []Block {
	if ref.URL == "" && ref.ID == "" {
		return nil
	}
	if c.Media != nil {
		if asset, ok := c.Media(ref); ok {
			return []Block{{Type: "file", Attrs: map[string]any{"asset": asset.ID, "label": truncate(strings.TrimSpace(label), 200)}}}
		}
	}
	return []Block{c.placeholder("media", cmp.Or(ref.URL, name), "")}
}

func (c *Converter) details(n *html.Node, attrs map[string]any) []Block {
	summary := ""
	var rest []*html.Node
	for _, ch := range childNodes(n) {
		if isTag(ch, atom.Summary) {
			summary = strings.TrimSpace(collapse(textOf(ch)))
			continue
		}
		rest = append(rest, ch)
	}
	open := slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "open" })
	if v, ok := attrs["showContent"].(bool); ok {
		open = v
	}
	return []Block{{Type: "details", Attrs: map[string]any{"summary": truncate(summary, 300), "open": open}, Content: c.flow(rest)}}
}

// wpBlock converts the block a comment opens. A block whose name is not known is kept as a placeholder.
func (c *Converter) wpBlock(name string, attrs map[string]any, inner []*html.Node) []Block {
	if strings.HasPrefix(name, "core-embed/") || name == "embed" {
		provider := cmp.Or(strings.TrimPrefix(name, "core-embed/"), "embed")
		if p, ok := attrs["providerNameSlug"].(string); ok {
			provider = p
		}
		address, _ := attrs["url"].(string)
		return []Block{c.embed(address, provider)}
	}
	switch name {
	case "paragraph", "heading", "list", "list-item", "quote", "pullquote", "verse", "code", "preformatted", "freeform", "classic", "separator", "table", "block-grid":
		return c.flow(inner)
	case "more", "nextpage", "spacer":
		return nil
	case "image":
		return c.wpImage(attrs, inner)
	case "gallery":
		return c.gallery(attrs, inner)
	case "file":
		return c.wpFile(inner)
	case "video", "audio":
		return c.flow(inner)
	case "group", "row", "stack", "cover", "media-text", "column", "columns", "buttons", "button", "details":
		return c.container(name, attrs, inner)
	case "html":
		return []Block{c.placeholder("html", "block", outerHTML(inner...))}
	case "shortcode":
		var b strings.Builder
		for _, n := range inner {
			b.WriteString(textOf(n))
		}
		s := strings.TrimSpace(b.String())
		return []Block{c.placeholder("shortcode", cmp.Or(shortcodeName(s), "shortcode"), s)}
	}
	return []Block{c.placeholder("block", name, outerHTML(inner...))}
}

func shortcodeName(s string) string {
	if m := shortcode.FindStringSubmatch(s); m != nil {
		return m[2]
	}
	return ""
}

// body is the children of the first element of a block's HTML, which is its wrapper, or the nodes as
// they are when there is none.
func body(inner []*html.Node) []*html.Node {
	for _, n := range inner {
		if n.Type == html.ElementNode {
			return childNodes(n)
		}
	}
	return inner
}

func (c *Converter) container(name string, attrs map[string]any, inner []*html.Node) []Block {
	switch name {
	case "details":
		for _, n := range inner {
			if isTag(n, atom.Details) {
				return c.details(n, attrs)
			}
		}
		return nil
	case "button":
		return c.button(inner)
	case "buttons":
		buttons := c.children("button", inner)
		if len(buttons) == 0 {
			return nil
		}
		return []Block{{Type: "buttons", Content: buttons}}
	case "column":
		content := c.flow(body(inner))
		if len(content) == 0 {
			content = []Block{paragraph(nil)}
		}
		return []Block{{Type: "column", Attrs: map[string]any{"width": columnWidth(attrs["width"])}, Content: content}}
	case "columns":
		return c.columns(c.children("column", inner))
	}
	// group, row, stack, cover, media-text: the blocks inside, together.
	content := c.flow(body(inner))
	if len(content) == 0 {
		return nil
	}
	return []Block{{Type: "group", Content: content}}
}

// children are the blocks of one type among what a container holds.
func (c *Converter) children(blockType string, inner []*html.Node) []Block {
	var out []Block
	for _, b := range c.flow(body(inner)) {
		if b.Type == blockType {
			out = append(out, b)
		}
	}
	return out
}

func (c *Converter) columns(columns []Block) []Block {
	switch {
	case len(columns) == 0:
		return nil
	case len(columns) == 1:
		return columns[0].Content
	case len(columns) > 4:
		// Rubrel's row holds four: the rest of them follow one another.
		var all []Block
		for _, col := range columns {
			all = append(all, col.Content...)
		}
		return []Block{{Type: "group", Content: all}}
	}
	return []Block{{Type: "columns", Attrs: map[string]any{"stackOnMobile": true}, Content: columns}}
}

// columnWidth maps a share of the row, "33.33%", to the nearest one Rubrel offers.
func columnWidth(v any) string {
	var pct float64
	switch w := v.(type) {
	case string:
		pct, _ = strconv.ParseFloat(strings.TrimSuffix(w, "%"), 64)
	case float64:
		pct = w
	}
	for _, o := range []struct {
		to  string
		pct float64
	}{{"1/4", 25}, {"1/3", 100.0 / 3}, {"1/2", 50}, {"2/3", 200.0 / 3}, {"3/4", 75}} {
		if math.Abs(pct-o.pct) < 2 {
			return o.to
		}
	}
	return "auto"
}

func (c *Converter) button(inner []*html.Node) []Block {
	var link *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if link == nil && isTag(n, atom.A) {
			link = n
		}
		for ch := n.FirstChild; ch != nil && link == nil; ch = ch.NextSibling {
			find(ch)
		}
	}
	for _, n := range inner {
		find(n)
	}
	if link == nil {
		return nil
	}
	href, ok := richtext.SafeURL(attr(link, "href"))
	label := strings.TrimSpace(collapse(textOf(link)))
	if !ok || label == "" {
		c.note("block", "button")
		return nil
	}
	attrs := map[string]any{"url": href, "newTab": attr(link, "target") == "_blank"}
	return []Block{{Type: "button", Attrs: attrs, Content: text(label)}}
}

func (c *Converter) wpImage(attrs map[string]any, inner []*html.Node) []Block {
	for _, n := range inner {
		if img := firstImg(n); img != nil {
			caption := ""
			for _, ch := range childNodes(n) {
				if isTag(ch, atom.Figcaption) {
					caption = textOf(ch)
				}
			}
			return c.image(img, attrs, caption)
		}
	}
	return nil
}

func (c *Converter) gallery(attrs map[string]any, inner []*html.Node) []Block {
	var images []Block
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if isTag(n, atom.Img) {
			images = append(images, c.image(n, nil, "")...)
			return
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			walk(ch)
		}
	}
	for _, n := range inner {
		walk(n)
	}
	var kept []Block
	for _, b := range images {
		if b.Type == "image" {
			kept = append(kept, b)
		}
	}
	if len(kept) == 0 {
		return images
	}
	return []Block{{Type: "gallery", Content: kept}}
}

func (c *Converter) wpFile(inner []*html.Node) []Block {
	var link *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if link == nil && isTag(n, atom.A) && !strings.Contains(attr(n, "class"), "wp-block-file__button") {
			link = n
		}
		for ch := n.FirstChild; ch != nil && link == nil; ch = ch.NextSibling {
			find(ch)
		}
	}
	for _, n := range inner {
		find(n)
	}
	if link == nil {
		return nil
	}
	return c.file(MediaRef{URL: attr(link, "href")}, "file", textOf(link))
}

// BaseName is a media address without the size WordPress adds to its copies, "photo-300x200.jpg" being
// "photo.jpg": the original is what a library keeps.
func BaseName(address string) string { return sizeSuffix.ReplaceAllString(address, "$1") }
