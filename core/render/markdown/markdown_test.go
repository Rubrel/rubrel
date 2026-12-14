package markdown

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/blocks"
)

// Spec: ADR-0022, ADR-0038.

func TestFieldsWritesEveryDocumentInStoredOrder(t *testing.T) {
	w := demoWriter(t)
	got, err := w.Fields(json.RawMessage(`{"intro": {"type": "doc", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "first"}]}]},
		"title": "not a document", "count": 3, "other": {"type": "paragraph"}, "empty": {"type": "doc"},
		"body": {"type": "doc", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "second"}]}]}}`))
	if err != nil || got != "first\n\nsecond" {
		t.Errorf("%q, %v", got, err)
	}
	for _, bad := range []string{`[]`, `"x"`, ``, `{"a": }`, `{"a"`} {
		if _, err := w.Fields(json.RawMessage(bad)); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func para(text string) Node {
	return Node{Type: "paragraph", Content: []Node{{Type: "text", Text: text}}}
}

func TestWalkerEdges(t *testing.T) {
	w := demoWriter(t)
	deep := para("deep")
	for range maxDepth + 5 {
		deep = Node{Type: "blockquote", Content: []Node{deep}}
	}
	cases := map[string]struct {
		nodes []Node
		want  string
	}{
		"too deep is left out":         {[]Node{deep, para("shallow")}, "shallow"},
		"unknown block keeps its text": {[]Node{{Type: "gallery", Content: []Node{para("kept")}}}, "kept"},
		"unknown inline is skipped":    {[]Node{{Type: "paragraph", Content: []Node{{Type: "emoji"}, {Type: "text", Text: "x"}}}}, "x"},
		"empty heading":                {[]Node{{Type: "heading"}}, ""},
		"heading level is clamped":     {[]Node{{Type: "heading", Attrs: map[string]any{"level": 9.0}, Content: []Node{{Type: "text", Text: "h"}}}}, "###### h"},
		"odd list start":               {[]Node{{Type: "orderedList", Attrs: map[string]any{"start": 1.5}, Content: []Node{{Type: "listItem", Content: []Node{para("a")}}}}}, "1. a"},
		"huge list start":              {[]Node{{Type: "orderedList", Attrs: map[string]any{"start": 1e300}, Content: []Node{{Type: "listItem", Content: []Node{para("a")}}}}}, "1. a"},
		"ordered list after a paragraph in an item": {[]Node{{Type: "bulletList", Content: []Node{{Type: "listItem", Content: []Node{para("a"),
			{Type: "orderedList", Attrs: map[string]any{"start": 4.0}, Content: []Node{{Type: "listItem", Content: []Node{para("b")}}}}}}}}}, "- a\n\n  4. b"},
		"code span padding":     {[]Node{{Type: "paragraph", Content: []Node{{Type: "text", Text: "`x", Marks: []Mark{{Type: "code"}}}, {Type: "text", Text: " "}, {Type: "text", Text: " y ", Marks: []Mark{{Type: "code"}}}}}}, "`` `x `` `  y  `"},
		"marks on spaces only":  {[]Node{{Type: "paragraph", Content: []Node{{Type: "text", Text: "a"}, {Type: "text", Text: " ", Marks: []Mark{{Type: "bold"}}}, {Type: "text", Text: "b"}}}}, "a b"},
		"hard break at the end": {[]Node{{Type: "paragraph", Content: []Node{{Type: "text", Text: "a", Marks: []Mark{{Type: "italic"}}}, {Type: "hardBreak"}}}}, "*a*"},
		"two links side by side": {[]Node{{Type: "paragraph", Content: []Node{
			{Type: "text", Text: "a", Marks: []Mark{{Type: "link", Attrs: map[string]any{"href": "/a"}}}},
			{Type: "text", Text: "b", Marks: []Mark{{Type: "link", Attrs: map[string]any{"href": "/b"}}}}}}}, "[a](/a)[b](/b)"},
		"code block language with a space": {[]Node{{Type: "codeBlock", Attrs: map[string]any{"language": "go run"}, Content: []Node{{Type: "text", Text: "x\n"}}}}, "```\nx\n```"},
		"leaf block without roles":         {[]Node{{Type: "section"}}, ""},
	}
	for name, c := range cases {
		if got := w.Document(Node{Type: "doc", Content: c.nodes}); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestSafeURL(t *testing.T) {
	for in, want := range map[string]string{
		" https://a.test ": "https://a.test", "HTTP://A": "HTTP://A", "mailto:x@y": "mailto:x@y", "/a": "/a", "/": "/", "#top": "#top",
		"//evil.test": "", "javascript:alert(1)": "", "data:text/html,x": "", "": "", "a/b": "", "\uFEFFhttps://a": "https://a",
	} {
		if got := SafeURL(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func FuzzDocument(f *testing.F) {
	f.Add(`{"type": "doc", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "a*b", "marks": [{"type": "bold"}]}]}]}`)
	f.Add(`{"type": "doc", "content": [{"type": "bulletList", "content": [{"type": "listItem", "content": [{"type": "codeBlock", "content": [{"type": "text", "text": "` + "```" + `"}]}]}]}]}`)
	f.Add(`{"type": "doc", "content": [{"type": "hero", "attrs": {"headline": "#", "ctaLabel": "x", "ctaUrl": "/<a>"}}]}`)
	w := demoWriter(f)
	f.Fuzz(func(t *testing.T, raw string) {
		var doc Node
		if json.Unmarshal([]byte(raw), &doc) != nil {
			return
		}
		got := w.Document(doc)
		if got != w.Document(doc) {
			t.Fatal("not deterministic")
		}
		if utf8.ValidString(raw) && !utf8.ValidString(got) {
			t.Fatalf("invalid UTF-8 from %q", raw)
		}
		if strings.Contains(strings.ToLower(got), "](javascript:") && !strings.Contains(strings.ToLower(raw), "javascript:") {
			t.Fatalf("a link appeared from nowhere: %q", got)
		}
	})
}

// Spec: ADR-0040, ADR-0022. A rich prop is inline Markdown, under a heading marker when it is one.
func TestRichPartFollowsItsRole(t *testing.T) {
	value := []any{map[string]any{"type": "text", "text": "a *b*"}}
	for role, want := range map[string]string{blocks.RoleHeading: `## a \*b\*`, blocks.RoleParagraph: `a \*b\*`} {
		if got := richPart(role, value); got != want {
			t.Errorf("%s: %q, want %q", role, got, want)
		}
	}
	if got := richPart(blocks.RoleHeading, []any{}); got != "" {
		t.Errorf("empty text has no heading: %q", got)
	}
}

// Spec: ADR-0022, ADR-0051: the titles and links of the list pages.
func TestTextAndLink(t *testing.T) {
	for got, want := range map[string]string{
		Text("# a  <b>\n[c]"):                `\# a &lt;b&gt; \[c\]`,
		Link("a\n[b]", "/x"):                 `[a \[b\]](/x)`,
		Link("a", "/x y"):                    "[a](</x%20y>)",
		Link("click", "javascript:alert(1)"): "click",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
