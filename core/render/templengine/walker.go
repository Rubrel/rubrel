package templengine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/markdown"
)

//go:generate go tool templ generate
//go:generate go test -count=1 -run ^TestGenerateProps$ . -args -generate

// maxDepth is how deep the walker goes: deeper nodes are left out, as in the other engines.
const maxDepth = 64

// Block is a block type the walker renders.
type Block struct {
	Name   string
	Title  string
	Render func(in Input) templ.Component
}

// Input is what a block's Render gets: the block's attrs, the style Go resolved for it (its classes
// and HTML id, printed on its root element as they are), and its rendered children.
type Input struct {
	Node     *Node
	Attrs    map[string]any
	Style    Style
	Children templ.Component

	walker *Walker
	depth  int
}

// Nodes renders nodes inside the block, such as the inline content of a table cell.
func (in Input) Nodes(nodes []*Node) templ.Component {
	return list(in.walker.children(nodes, in.depth+1))
}

// Walker renders block documents. A theme's templates receive one.
type Walker struct {
	blocks map[string]Block
}

// Blocks renders a document's content.
func (w *Walker) Blocks(doc *Node) templ.Component {
	return list(w.children(doc.Content, 0))
}

func (w *Walker) children(nodes []*Node, depth int) []templ.Component {
	if depth > maxDepth {
		return nil
	}
	out := make([]templ.Component, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, w.block(n, depth+1))
	}
	return out
}

func (w *Walker) block(n *Node, depth int) templ.Component {
	kids := func() []templ.Component { return w.children(n.Content, depth) }
	switch n.Type {
	case "text":
		return text(n)
	case "paragraph":
		return paragraph(n.Style(), alignment(n), kids())
	case "blockquote":
		return blockquote(n.Style(), kids())
	case "bulletList":
		return bulletList(n.Style(), kids())
	case "listItem":
		return listItem(kids())
	case "hardBreak":
		return lineBreak()
	case "horizontalRule":
		return rule()
	case "heading":
		return heading(n.Style(), int(math.Min(math.Max(number(n.Attrs["level"], 1), 1), 6)), alignment(n), kids())
	case "orderedList":
		start := number(n.Attrs["start"], 1)
		if start != math.Trunc(start) {
			start = 1
		}
		return orderedList(n.Style(), int(start), kids())
	case "codeBlock":
		language, _ := n.Attrs["language"].(string)
		return codeBlock(n.Style(), language, kids())
	}
	b, ok := w.blocks[n.Type]
	if !ok {
		// An unknown type (a block the theme no longer declares) keeps its children.
		return list(kids())
	}
	return failures(n, b.Render(Input{Node: n, Attrs: n.Attrs, Style: n.Style(), Children: list(kids()), walker: w, depth: depth}))
}

// alignment is the text alignment of a paragraph or heading, "" for none or an unknown value: the
// theme's stylesheet reads it from data-align.
func alignment(n *Node) string {
	switch v, _ := n.Attrs["textAlign"].(string); v {
	case "left", "center", "right":
		return v
	}
	return ""
}

// number reads a numeric attr the way JavaScript's Number() does for the values a document holds.
func number(v any, def float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil && f != 0 {
			return f
		}
	}
	return def
}

// failures reports a block that fails to render with its id and type (ADR 0038), whether it returns an
// error or panics. The innermost block is the one reported.
func failures(n *Node, c templ.Component) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
			var already *render.BlockError
			if err != nil && !errors.As(err, &already) {
				id, _ := n.Attrs["id"].(string)
				err = &render.BlockError{BlockID: id, BlockType: n.Type, Cause: err}
			}
		}()
		return c.Render(ctx, w)
	})
}

// Marks from the outermost element to the innermost, as the editor nests them.
var markOrder = []struct{ mark, tag string }{
	{"link", "a"}, {"bold", "strong"}, {"italic", "em"}, {"strike", "s"}, {"underline", "u"}, {"code", "code"},
}

// text renders a text node with its marks. An unsafe link keeps its text and loses the link.
func text(n *Node) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		var open, closing []string
		for _, m := range markOrder {
			if tag, ok := openTag(n, m.mark, m.tag); ok {
				open = append(open, tag)
				closing = append([]string{"</" + m.tag + ">"}, closing...)
			}
		}
		for _, part := range append(append(open, templ.EscapeString(n.Text)), closing...) {
			if _, err := io.WriteString(w, part); err != nil {
				return err
			}
		}
		return nil
	})
}

// openTag is the opening tag of a mark the node has; a link with an unsafe URL is not there.
func openTag(n *Node, mark, tag string) (string, bool) {
	m := findMark(n, mark)
	if m == nil {
		return "", false
	}
	if mark != "link" {
		return "<" + tag + ">", true
	}
	href, _ := m.Attrs["href"].(string)
	safe := markdown.SafeURL(href)
	if safe == "" {
		return "", false
	}
	return `<a href="` + templ.EscapeString(safe) + `">`, true
}

func findMark(n *Node, kind string) *Mark {
	for i := range n.Marks {
		if n.Marks[i].Type == kind {
			return &n.Marks[i]
		}
	}
	return nil
}
