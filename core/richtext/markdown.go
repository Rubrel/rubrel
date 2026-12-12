package richtext

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

var escaper = func() *strings.Replacer {
	var pairs []string
	for _, c := range "\\`*_[]<>#|" {
		pairs = append(pairs, string(c), "\\"+string(c))
	}
	return strings.NewReplacer(pairs...)
}()

func opening(m Mark) string {
	switch m.Type {
	case "link":
		return "["
	case "bold":
		return "**"
	default:
		return "*"
	}
}

func closing(m Mark) string {
	if m.Type != "link" {
		return opening(m)
	}
	return "](<" + target(m.Attrs.Href) + ">)"
}

// target percent-encodes what would end a <…> link target.
func target(href string) string {
	var out strings.Builder
	for _, r := range href {
		if r != '<' && r != '>' && !isSpace(r) {
			out.WriteRune(r)
			continue
		}
		for _, b := range utf8.AppendRune(nil, r) {
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

// codeSpan delimits code by more backticks than it holds, padded when it starts or ends with one.
func codeSpan(text string) string {
	runs := strings.FieldsFunc(text, func(r rune) bool { return r != '`' })
	fence := "`"
	for slices.Contains(runs, fence) {
		fence += "`"
	}
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		text = " " + text + " "
	}
	return fence + text + fence
}

// writer keeps the marks that are open across neighbouring nodes that share them, and the spaces waiting
// to be written outside the delimiters, or Markdown would not read them as delimiters.
type writer struct {
	out    strings.Builder
	open   []Mark
	spaces string
}

func (w *writer) closeFrom(index int) {
	for _, mark := range slices.Backward(w.open[index:]) {
		w.out.WriteString(closing(mark))
	}
	w.open = w.open[:index]
}

// openMarks closes what the next run does not share and opens what it adds.
func (w *writer) openMarks(marks []Mark, lead string) {
	keep := 0
	for keep < len(w.open) && keep < len(marks) && sameMark(w.open[keep], marks[keep]) {
		keep++
	}
	w.closeFrom(keep)
	w.out.WriteString(w.spaces + lead)
	for _, mark := range marks[keep:] {
		w.out.WriteString(opening(mark))
	}
	w.open = slices.Clone(marks)
}

func (w *writer) write(node Node) {
	body := strings.TrimFunc(node.Text, isSpace)
	if body == "" {
		w.spaces += node.Text
		return
	}
	start := strings.Index(node.Text, body)
	marks, text := node.Marks, escaper.Replace(body)
	// Code takes no other mark, and its text is not escaped.
	if len(marks) > 0 && marks[0].Type == "code" {
		marks, text = nil, codeSpan(body)
	}
	w.openMarks(marks, node.Text[:start])
	w.out.WriteString(text)
	w.spaces = node.Text[start+len(body):]
}

// Markdown writes a value as inline Markdown (ADR 0022).
func Markdown(value any) string {
	var w writer
	for _, node := range Read(value) {
		w.write(node)
	}
	w.closeFrom(0)
	return strings.TrimFunc(w.out.String()+w.spaces, isSpace)
}
