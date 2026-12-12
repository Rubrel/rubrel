// Package golden is the cross-rendering test kit of ADR 0007 and ADR 0038: a corpus of views, a
// normalizer that makes the HTML of two engines comparable, and the goldens the React engine writes
// and every other engine must match.
package golden

import (
	"bytes"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Normalize parses an HTML fragment and writes it back in one canonical form, one node per line, so
// that two engines that print the same document differently still compare equal and a real
// difference shows as a line diff. It:
//   - drops comments, including React's text separators;
//   - sorts attributes and class tokens;
//   - writes an attribute with an empty value as its bare name (hidden="" and hidden are the same);
//   - writes void elements without a closing slash;
//   - drops whitespace between elements and collapses it inside text, except in <pre>;
//   - decodes entities, then escapes text and attribute values the same way.
func Normalize(fragment []byte) (string, error) {
	body := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(bytes.NewReader(fragment), body)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	for _, n := range merged(nodes) {
		write(&out, n, 0, false)
	}
	return out.String(), nil
}

// merged joins the text nodes that touch once comments are dropped: React writes "a<!-- -->b" for two
// adjacent strings, which another engine writes as "ab".
func merged(nodes []*html.Node) []*html.Node {
	var out []*html.Node
	for _, n := range nodes {
		switch {
		case n.Type == html.CommentNode:
		case n.Type == html.TextNode && len(out) > 0 && out[len(out)-1].Type == html.TextNode:
			joined := *out[len(out)-1]
			joined.Data += n.Data
			out[len(out)-1] = &joined
		default:
			out = append(out, n)
		}
	}
	return out
}

func write(out *strings.Builder, n *html.Node, depth int, inPre bool) {
	indent := strings.Repeat("  ", depth)
	switch n.Type {
	case html.TextNode:
		text := n.Data
		if !inPre {
			text = strings.Join(strings.Fields(text), " ")
			if text == "" {
				return
			}
		}
		out.WriteString(indent + strconv.Quote(escapeText(text)) + "\n")
	case html.ElementNode:
		out.WriteString(indent + startTag(n) + "\n")
		if isVoid(n.Data) {
			return
		}
		pre := inPre || n.DataAtom == atom.Pre
		for _, c := range merged(children(n)) {
			write(out, c, depth+1, pre)
		}
		out.WriteString(indent + "</" + n.Data + ">\n")
	}
	// Comments, doctypes and anything else carry no content.
}

func children(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}

func startTag(n *html.Node) string {
	attrs := slices.Clone(n.Attr)
	for i, a := range attrs {
		if a.Key == "class" {
			tokens := strings.Fields(a.Val)
			sort.Strings(tokens)
			attrs[i].Val = strings.Join(tokens, " ")
		}
	}
	sort.Slice(attrs, func(i, j int) bool { return attrs[i].Key < attrs[j].Key })
	var b strings.Builder
	b.WriteString("<" + n.Data)
	for _, a := range attrs {
		b.WriteString(" " + a.Key)
		if a.Val != "" {
			b.WriteString(`="` + escapeAttr(a.Val) + `"`)
		}
	}
	b.WriteString(">")
	return b.String()
}

var voids = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

func isVoid(tag string) bool { return voids[tag] }

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
)

func escapeText(s string) string { return textEscaper.Replace(s) }
func escapeAttr(s string) string { return attrEscaper.Replace(s) }

// Diff reports the lines that differ between two normalized documents, as a unified-style diff with
// a few lines of context. It returns "" when they are equal.
func Diff(want, got string) string {
	if want == got {
		return ""
	}
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	lcs := lcsTable(a, b)
	var lines []string
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			lines = append(lines, "  "+a[i])
			i++
			j++
		case j < len(b) && (i == len(a) || lcs[i][j+1] >= lcs[i+1][j]):
			lines = append(lines, "+ "+b[j])
			j++
		default:
			lines = append(lines, "- "+a[i])
			i++
		}
	}
	return context(lines, 3)
}

// lcsTable holds the length of the longest common subsequence of a[i:] and b[j:]. Documents are
// small, so the whole table is fine.
func lcsTable(a, b []string) [][]int {
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	return lcs
}

// context keeps the changed lines and `n` lines around them.
func context(lines []string, n int) string {
	keep := make([]bool, len(lines))
	for i, l := range lines {
		if strings.HasPrefix(l, "+ ") || strings.HasPrefix(l, "- ") {
			for k := max(0, i-n); k <= min(len(lines)-1, i+n); k++ {
				keep[k] = true
			}
		}
	}
	var b strings.Builder
	skipped := false
	for i, l := range lines {
		if !keep[i] {
			skipped = true
			continue
		}
		if skipped {
			b.WriteString("  ...\n")
			skipped = false
		}
		b.WriteString(l + "\n")
	}
	return fmt.Sprintf("--- golden (React)\n+++ engine\n%s", b.String())
}
