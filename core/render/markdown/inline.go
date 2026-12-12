package markdown

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var errNotObject = errors.New("entry fields must be a JSON object")

// Marks from outermost to innermost. A code span is innermost because nothing inside it is parsed.
var markOrder = []string{"link", "bold", "italic", "strike", "underline", "code"}

var delimiters = map[string][2]string{
	"bold":      {"**", "**"},
	"italic":    {"*", "*"},
	"strike":    {"~~", "~~"},
	"underline": {"<u>", "</u>"},
}

// span is a run of text with one set of marks; adjacent text nodes with the same marks are one span.
type span struct {
	text  string
	marks []Mark // in markOrder, at most one of each type, unsafe links dropped
}

// inline writes a paragraph's or a heading's content. Marks stay open across spans that share them,
// so "bold, then bold italic" is **a*b*** and not **a****b***.
func inline(nodes []Node) string {
	var out strings.Builder
	var open []Mark
	pending := "" // trailing spaces of the last span, written after its marks close
	closeTo := func(keep int) {
		for i := len(open) - 1; i >= keep; i-- {
			out.WriteString(closing(open[i]))
		}
		open = open[:keep]
	}
	for _, s := range spans(nodes) {
		if s.text == "\n" { // a hard break ends every mark
			closeTo(0)
			pending = ""
			out.WriteString("  \n")
			continue
		}
		if slices.ContainsFunc(s.marks, isCode) {
			closeTo(kept(open, s.marks))
			out.WriteString(pending)
			pending = ""
			openMarks(&out, &open, s.marks)
			out.WriteString(codeSpan(s.text))
			closeTo(len(open) - 1) // the code span itself
			continue
		}
		lead, core, trail := splitSpace(s.text)
		if core == "" { // spaces alone close what they lack but open nothing
			closeTo(kept(open, s.marks))
			out.WriteString(pending + s.text)
			pending = ""
			continue
		}
		closeTo(kept(open, s.marks))
		out.WriteString(pending + lead)
		openMarks(&out, &open, s.marks)
		out.WriteString(escapeText(core))
		pending = trail
	}
	closeTo(0)
	out.WriteString(pending)
	return escapeLineStarts(strings.TrimRight(strings.TrimSuffix(out.String(), "  \n"), " "))
}

// kept is how many of the open marks the next span still has: the longest prefix of open marks it
// shares, so closing never has to reopen something underneath.
func kept(open, next []Mark) int {
	for i, m := range open {
		if m.Type == "code" || !slices.ContainsFunc(next, func(n Mark) bool { return sameMark(m, n) }) {
			return i
		}
	}
	return len(open)
}

func openMarks(out *strings.Builder, open *[]Mark, marks []Mark) {
	for _, m := range marks {
		if slices.ContainsFunc(*open, func(o Mark) bool { return sameMark(o, m) }) {
			continue
		}
		*open = append(*open, m)
		if m.Type == "link" {
			out.WriteString("[")
		} else if m.Type != "code" {
			out.WriteString(delimiters[m.Type][0])
		}
	}
}

func closing(m Mark) string {
	switch m.Type {
	case "link":
		href, _ := m.Attrs["href"].(string)
		return "](" + destination(href) + ")"
	case "code":
		return ""
	}
	return delimiters[m.Type][1]
}

func isCode(m Mark) bool { return m.Type == "code" }

func sameMark(a, b Mark) bool {
	if a.Type != b.Type {
		return false
	}
	if a.Type != "link" {
		return true
	}
	return a.Attrs["href"] == b.Attrs["href"]
}

// spans flattens the inline nodes: text with normalized marks, and "\n" for a hard break.
func spans(nodes []Node) []span {
	var out []span
	for _, n := range nodes {
		var s span
		switch n.Type {
		case "text":
			s = span{text: strings.ReplaceAll(n.Text, "\n", " "), marks: normalize(n.Marks)}
		case "hardBreak":
			s = span{text: "\n"}
		default:
			continue
		}
		if s.text == "" {
			continue
		}
		if last := len(out) - 1; last >= 0 && s.text != "\n" && out[last].text != "\n" && slices.EqualFunc(out[last].marks, s.marks, sameMark) {
			out[last].text += s.text
			continue
		}
		out = append(out, s)
	}
	return out
}

func normalize(marks []Mark) []Mark {
	var out []Mark
	for _, t := range markOrder {
		i := slices.IndexFunc(marks, func(m Mark) bool { return m.Type == t })
		if i < 0 {
			continue
		}
		if href, _ := marks[i].Attrs["href"].(string); t == "link" && SafeURL(href) == "" {
			continue // an unsafe link keeps its text and loses the link
		}
		out = append(out, marks[i])
	}
	return out
}

func splitSpace(s string) (lead, core, trail string) {
	core = strings.TrimLeft(s, " \t")
	lead = s[:len(s)-len(core)]
	trimmed := strings.TrimRight(core, " \t")
	return lead, trimmed, core[len(trimmed):]
}

// codeSpan wraps text in a backtick run longer than any inside it.
func codeSpan(text string) string {
	fence := strings.Repeat("`", longestRun(text, '`')+1)
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") ||
		(strings.HasPrefix(text, " ") && strings.HasSuffix(text, " ") && strings.TrimSpace(text) != "") {
		text = " " + text + " "
	}
	return fence + text + fence
}

// escapeText escapes what would change meaning inside a line, as the editor's export does: Markdown
// punctuation with a backslash, and &, < and > as entities so no HTML gets through.
var textEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "~", `\~`,
	"&", "&amp;", "<", "&lt;", ">", "&gt;",
)

func escapeText(s string) string { return textEscaper.Replace(s) }

// escapeLineStarts escapes what would turn a line into a heading, a list item or a rule; it applies at
// the start of the text and after each hard break.
func escapeLineStarts(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		line = strings.TrimLeft(line, " \t")
		switch {
		case blockStart.MatchString(line):
			line = `\` + line
		case orderedStart.MatchString(line):
			m := orderedStart.FindStringSubmatchIndex(line)
			line = line[:m[3]] + `\` + line[m[3]:]
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

var (
	// "# x", "- x", "+ x", and lines made only of = or - (setext underlines and rules).
	blockStart   = regexp.MustCompile(`^(#{1,6}(\s|$)|[-+](\s|$)|=+\s*$|-+\s*$)`)
	orderedStart = regexp.MustCompile(`^(\d{1,9})[.)](\s|$)`)
)

// escapeProp escapes a leaf block's prop as the editor's leafMarkdown does.
var propEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`, "#", `\#`, "|", `\|`,
)

func escapeProp(s string) string { return propEscaper.Replace(s) }

// SafeURL returns the URL when it is a web, mail, relative or fragment link, and "" otherwise: a
// "javascript:" or "data:" value never becomes a live link. The rules are the editor's safeUrl.
func SafeURL(value string) string {
	url := trim(value)
	if !allowedURL.MatchString(url) {
		return ""
	}
	return url
}

var allowedURL = regexp.MustCompile(`(?i)^(https?://|mailto:|/([^/]|$)|#)`)

// destination writes a link destination: bare when it is plain, between < and > otherwise.
func destination(href string) string {
	url := SafeURL(href)
	if strings.ContainsFunc(url, func(r rune) bool { return strings.ContainsRune("<>()", r) || isJSSpace(r) || unicode.IsControl(r) }) {
		return "<" + encodeDestination(url) + ">"
	}
	return url
}

// encodeDestination percent-encodes what cannot stay between < and >, as encodeURIComponent would.
func encodeDestination(url string) string {
	var b strings.Builder
	for _, r := range url {
		if r == '<' || r == '>' || isJSSpace(r) || unicode.IsControl(r) {
			for _, c := range []byte(string(r)) {
				fmt.Fprintf(&b, "%%%02X", c)
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// trim removes the characters JavaScript's String.prototype.trim removes.
func trim(s string) string { return strings.TrimFunc(s, isJSSpace) }

func isJSSpace(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' }
