package templengine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/rubrel/rubrel/core/render"
)

// Spec: ADR-0007, ADR-0038. The output against the React goldens is tested with the demo theme
// (themes/demo/templ); these tests cover the engine's own rules and its errors.

func body(w *Walker, v render.View) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, out io.Writer) error {
		for _, d := range DocumentsOf(v) {
			if err := w.Blocks(d).Render(ctx, out); err != nil {
				return err
			}
		}
		return nil
	})
}

func engineWith(t *testing.T, blocks ...Block) *Engine {
	t.Helper()
	e, err := New(Theme{Name: "t", Version: "1", Blocks: blocks, Templates: map[string]Template{"entry": {Body: body}}})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func entry(fields string) render.View {
	return render.View{Template: "entry", Entry: &render.EntryView{Fields: json.RawMessage(fields)}}
}

func renderBody(t *testing.T, e *Engine, fields string) string {
	t.Helper()
	page, err := e.Render(t.Context(), entry(fields))
	if err != nil {
		t.Fatal(err)
	}
	return string(page.Body)
}

func TestHeadAndTitle(t *testing.T) {
	e := engineWith(t)
	page, err := e.Render(t.Context(), entry(`{"title": "Hello", "body": {"type": "doc"}}`))
	if err != nil || page.Head.Title != "Hello" || page.Status != 0 {
		t.Errorf("%+v %v", page, err)
	}
	if page, _ := e.Render(t.Context(), entry(`{"title": 3}`)); page.Head.Title != "" {
		t.Errorf("a title that is not a string: %q", page.Head.Title)
	}
	if page, _ := e.Render(t.Context(), render.View{Template: "entry"}); page.Head.Title != "" {
		t.Error("no entry, no title")
	}
	custom, _ := New(Theme{Templates: map[string]Template{"home": {Body: body, Head: func(render.View) render.Head { return render.Head{Title: "Home"} }}}})
	if page, _ := custom.Render(t.Context(), render.View{Template: "home"}); page.Head.Title != "Home" {
		t.Errorf("a template's head: %+v", page.Head)
	}
}

func TestNoTemplateIsAnError(t *testing.T) {
	_, err := engineWith(t).Render(t.Context(), render.View{Template: "nope"})
	if !errors.Is(err, render.ErrNoTemplate) {
		t.Errorf("%v", err)
	}
}

func TestNewRefusesABlockWithoutARenderFunction(t *testing.T) {
	if _, err := New(Theme{Blocks: []Block{{Name: "x"}}}); err == nil {
		t.Error("a block needs Render")
	}
	if _, err := New(Theme{Blocks: []Block{{Render: func(Input) templ.Component { return nil }}}}); err == nil {
		t.Error("a block needs a name")
	}
}

func TestAThemeBlockReplacesACoreBlock(t *testing.T) {
	custom := Block{Name: "section", Render: func(in Input) templ.Component {
		c := in.Children
		return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
			_, _ = io.WriteString(w, "<aside>")
			if err := c.Render(ctx, w); err != nil {
				return err
			}
			_, err := io.WriteString(w, "</aside>")
			return err
		})
	}}
	got := renderBody(t, engineWith(t, custom), `{"b": {"type": "doc", "content": [{"type": "section", "content": [{"type": "paragraph"}]}]}}`)
	if got != "<aside><p></p></aside>" {
		t.Errorf("%s", got)
	}
}

func failingBlock(render func() error) Block {
	return Block{Name: "boom", Render: func(Input) templ.Component {
		return templ.ComponentFunc(func(context.Context, io.Writer) error { return render() })
	}}
}

func TestABlockThatFailsIsReportedWithItsIDAndType(t *testing.T) {
	cause := errors.New("bad data")
	e := engineWith(t, failingBlock(func() error { return cause }))
	_, err := e.Render(t.Context(), entry(`{"b": {"type": "doc", "content": [{"type": "section", "content": [{"type": "boom", "attrs": {"id": "b1"}}]}]}}`))
	var be *render.BlockError
	if !errors.As(err, &be) || be.BlockID != "b1" || be.BlockType != "boom" || !errors.Is(err, cause) {
		t.Fatalf("%v", err)
	}
	if strings.Count(err.Error(), "failed to render") != 1 {
		t.Errorf("the innermost block alone is reported: %v", err)
	}
}

func TestABlockThatPanicsIsAnError(t *testing.T) {
	e := engineWith(t, failingBlock(func() error { panic("oops") }))
	_, err := e.Render(t.Context(), entry(`{"b": {"type": "doc", "content": [{"type": "boom"}]}}`))
	var be *render.BlockError
	if !errors.As(err, &be) || !strings.Contains(err.Error(), "oops") {
		t.Errorf("%v", err)
	}
}

func TestUnknownBlocksKeepTheirChildren(t *testing.T) {
	got := renderBody(t, engineWith(t), `{"b": {"type": "doc", "content": [{"type": "retired", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "kept"}]}]}, {"type": "retired"}]}}`)
	if got != "<p>kept</p>" {
		t.Errorf("%s", got)
	}
}

func TestTextMarksNestInOrderAndUnsafeLinksLoseTheLink(t *testing.T) {
	marks := func(href string) string {
		return `{"b": {"type": "doc", "content": [{"type": "text", "text": "x<y", "marks": [{"type": "code"}, {"type": "link", "attrs": {"href": ` + href + `}}, {"type": "bold"}, {"type": "italic"}, {"type": "strike"}, {"type": "underline"}]}]}}`
	}
	e := engineWith(t)
	if got := renderBody(t, e, marks(`"https://a.test/?q=1&r=2"`)); got != `<a href="https://a.test/?q=1&amp;r=2"><strong><em><s><u><code>x&lt;y</code></u></s></em></strong></a>` {
		t.Errorf("%s", got)
	}
	if got := renderBody(t, e, marks(`"javascript:alert(1)"`)); got != `<strong><em><s><u><code>x&lt;y</code></u></s></em></strong>` {
		t.Errorf("an unsafe link: %s", got)
	}
	if got := renderBody(t, e, marks(`7`)); strings.Contains(got, "<a") {
		t.Errorf("a link whose href is not a string: %s", got)
	}
}

func TestHeadingListAndCodeAttributes(t *testing.T) {
	e := engineWith(t)
	cases := map[string]string{
		`{"type": "heading", "attrs": {"level": 3}}`:                                              "<h3></h3>",
		`{"type": "heading", "attrs": {"level": 9}}`:                                              "<h6></h6>",
		`{"type": "heading", "attrs": {"level": 0}}`:                                              "<h1></h1>",
		`{"type": "heading", "attrs": {"level": "4"}}`:                                            "<h4></h4>",
		`{"type": "heading"}`:                                                                     "<h1></h1>",
		`{"type": "orderedList", "attrs": {"start": 5}}`:                                          `<ol start="5"></ol>`,
		`{"type": "orderedList", "attrs": {"start": 1}}`:                                          "<ol></ol>",
		`{"type": "orderedList", "attrs": {"start": 1.5}}`:                                        "<ol></ol>",
		`{"type": "codeBlock", "attrs": {"language": "go"}}`:                                      `<pre><code class="language-go"></code></pre>`,
		`{"type": "codeBlock", "attrs": {"language": ""}}`:                                        "<pre><code></code></pre>",
		`{"type": "hardBreak"}`:                                                                   "<br>",
		`{"type": "horizontalRule"}`:                                                              "<hr>",
		`{"type": "section", "attrs": {"x": 1}, "classes": ["rubrel-align-wide"], "id": "intro"}`: `<div data-block="section" data-label="Section" class="rubrel-block rubrel-block-section rubrel-align-wide" id="intro"></div>`,
		`{"type": "columns", "attrs": {"stackOnMobile": false}}`:                                  `<div data-stack-on-mobile="false" data-block="columns" data-label="Columns" class="rubrel-block rubrel-block-columns"></div>`,
		`{"type": "group", "attrs": {"padding": null}}`:                                           `<div data-block="group" data-label="Group" class="rubrel-block rubrel-block-group"></div>`,
	}
	for node, want := range cases {
		if got := renderBody(t, e, `{"b": {"type": "doc", "content": [`+node+`]}}`); got != want {
			t.Errorf("%s\n got %s\nwant %s", node, got, want)
		}
	}
}

func TestDepthIsBounded(t *testing.T) {
	node := `{"type": "paragraph", "content": [{"type": "text", "text": "deep"}]}`
	for range 70 {
		node = `{"type": "blockquote", "content": [` + node + `]}`
	}
	got := renderBody(t, engineWith(t), `{"b": {"type": "doc", "content": [`+node+`]}}`)
	if strings.Contains(got, "deep") || strings.Count(got, "<blockquote>") != 65 {
		t.Errorf("%d blockquotes, text kept: %v", strings.Count(got, "<blockquote>"), strings.Contains(got, "deep"))
	}
}

func TestDocuments(t *testing.T) {
	docs, err := Documents(json.RawMessage(`{"title": "t", "a": {"type": "doc"}, "n": null, "list": [1], "o": {"type": "other"}, "s": "doc", "b": {"type": "doc", "content": []}}`))
	if err != nil || len(docs) != 2 {
		t.Errorf("%v %v", docs, err)
	}
	if docs, err := Documents(nil); docs != nil || err != nil {
		t.Errorf("no fields: %v %v", docs, err)
	}
	if _, err := Documents(json.RawMessage(`[1]`)); err == nil {
		t.Error("fields must be an object")
	}
	if _, err := Documents(json.RawMessage(`{"a": `)); err == nil {
		t.Error("truncated fields")
	}
	if got := DocumentsOf(render.View{}); got != nil {
		t.Error("no entry, no documents")
	}
	if got := DocumentsOf(entry(`[1]`)); got != nil {
		t.Error("broken fields give no documents")
	}
}

func TestDecoders(t *testing.T) {
	attrs := map[string]any{"s": "x", "b": true, "i": 3.0, "f": 1.5, "frac": 1.5}
	if DecodeString(attrs, "s", "d") != "x" || DecodeString(attrs, "b", "d") != "d" || DecodeString(nil, "s", "d") != "d" {
		t.Error("string")
	}
	if !DecodeBool(attrs, "b", false) || DecodeBool(attrs, "s", false) {
		t.Error("bool")
	}
	if DecodeInt(attrs, "i", 9) != 3 || DecodeInt(attrs, "frac", 9) != 9 || DecodeInt(attrs, "s", 9) != 9 {
		t.Error("int")
	}
	if DecodeFloat(attrs, "f", 0) != 1.5 || DecodeFloat(attrs, "s", 2) != 2 {
		t.Error("float")
	}
}

func TestCoreBlocksAreTheLayoutBlocksAndTheElementBlocks(t *testing.T) {
	var names []string
	for _, b := range CoreBlocks() {
		names = append(names, b.Name)
	}
	if strings.Join(names, ",") != "column,columns,group,section,buttons,table,details,callout,button,spacer,image,file,gallery,video,audio,embed" {
		t.Errorf("%v", names)
	}
}

func TestAWriteErrorStopsTheText(t *testing.T) {
	n := &Node{Type: "text", Text: "x", Marks: []Mark{{Type: "bold"}}}
	for limit := 0; limit < 3; limit++ {
		if err := text(n).Render(t.Context(), &failAfter{limit: limit}); err == nil {
			t.Errorf("a failing writer after %d writes must fail the render", limit)
		}
	}
	var buf bytes.Buffer
	if err := text(n).Render(t.Context(), &buf); err != nil || buf.String() != "<strong>x</strong>" {
		t.Errorf("%q %v", buf.String(), err)
	}
}

// failAfter accepts `limit` writes, then fails.
type failAfter struct{ limit, n int }

func (f *failAfter) Write(p []byte) (int, error) {
	if f.n >= f.limit {
		return 0, errors.New("write failed")
	}
	f.n++
	return len(p), nil
}

// Spec: ADR-0042. Go resolves each block's classes and HTML id; the engine prints them on the block's
// root element, whatever the block.
func TestResolvedClassesAndIDsAreCarriedByEveryBlock(t *testing.T) {
	e := engineWith(t)
	cases := map[string]string{
		`{"type": "paragraph", "classes": ["a", "b"], "id": "p1"}`:                                                                                        `<p class="a b" id="p1"></p>`,
		`{"type": "heading", "attrs": {"level": 3}, "classes": ["a"]}`:                                                                                    `<h3 class="a"></h3>`,
		`{"type": "bulletList", "classes": ["a"]}`:                                                                                                        `<ul class="a"></ul>`,
		`{"type": "orderedList", "attrs": {"start": 3}, "classes": ["a"], "id": "l"}`:                                                                     `<ol class="a" id="l" start="3"></ol>`,
		`{"type": "orderedList", "classes": ["a"]}`:                                                                                                       `<ol class="a"></ol>`,
		`{"type": "blockquote", "classes": ["a"]}`:                                                                                                        `<blockquote class="a"></blockquote>`,
		`{"type": "codeBlock", "classes": ["a"]}`:                                                                                                         `<pre class="a"><code></code></pre>`,
		`{"type": "codeBlock", "attrs": {"language": "go"}, "classes": ["a"], "id": "c"}`:                                                                 `<pre class="a" id="c"><code class="language-go"></code></pre>`,
		`{"type": "group", "classes": ["rubrel-bg-ink"], "id": "g"}`:                                                                                      `<div data-block="group" data-label="Group" class="rubrel-block rubrel-block-group rubrel-bg-ink" id="g"></div>`,
		`{"type": "spacer", "attrs": {"id": "s1", "height": "space-4"}, "classes": ["a"], "id": "x"}`:                                                     `<div data-block="spacer" data-id="s1" class="rubrel-block rubrel-block-spacer a" id="x" data-height="space-4" aria-hidden="true"></div>`,
		`{"type": "spacer", "attrs": {"height": 3}}`:                                                                                                      `<div data-block="spacer" class="rubrel-block rubrel-block-spacer" data-height="3" aria-hidden="true"></div>`,
		`{"type": "details", "attrs": {"summary": " More ", "open": true}, "classes": ["a"], "content": [{"type": "paragraph"}]}`:                         `<details data-block="details" class="rubrel-block rubrel-block-details a" open><summary>More</summary><p></p></details>`,
		`{"type": "callout", "attrs": {"tone": "warning", "title": " Wait "}, "classes": ["a"], "id": "c", "content": [{"type": "paragraph"}]}`:           `<div data-block="callout" class="rubrel-block rubrel-block-callout a" id="c" data-tone="warning" role="note"><p class="rubrel-callout-title">Wait</p><p></p></div>`,
		`{"type": "callout", "content": [{"type": "paragraph"}]}`:                                                                                         `<div data-block="callout" class="rubrel-block rubrel-block-callout" data-tone="note" role="note"><p></p></div>`,
		`{"type": "button", "attrs": {"url": "https://example.test", "newTab": true, "variant": "outline"}, "content": [{"type": "text", "text": "Go"}]}`: `<div data-block="button" class="rubrel-block rubrel-block-button" data-variant="outline"><a href="https://example.test" target="_blank" rel="noopener noreferrer">Go</a></div>`,
		`{"type": "button", "attrs": {"url": "javascript:alert(1)", "newTab": true}, "content": [{"type": "text", "text": "Go"}]}`:                        `<div data-block="button" class="rubrel-block rubrel-block-button"><span>Go</span></div>`,
		`{"type": "table", "attrs": {"caption": " C "}, "classes": ["a"], "content": [{"type": "tableRow", "content": [{"type": "tableCell", "content": [{"type": "text", "text": "h"}]}]}, {"type": "tableRow", "content": [{"type": "tableCell"}, {"type": "tableCell", "content": [{"type": "text", "text": "b"}]}]}]}`: `<table data-block="table" class="rubrel-block rubrel-block-table a"><caption>C</caption> <thead><tr><th scope="col">h</th><th scope="col"></th></tr></thead> <tbody><tr><td></td><td>b</td></tr></tbody></table>`,
		`{"type": "table", "attrs": {"headerRow": false}, "content": []}`: `<table data-block="table" class="rubrel-block rubrel-block-table"><tbody></tbody></table>`,
	}
	for node, want := range cases {
		if got := renderBody(t, e, `{"b": {"type": "doc", "content": [`+node+`]}}`); got != want {
			t.Errorf("%s\n got %s\nwant %s", node, got, want)
		}
	}
}

func TestJSStringWritesScalarsAndAnythingElse(t *testing.T) {
	for in, want := range map[any]string{"a": "a", 1.5: "1.5", 3.0: "3", true: "true", nil: "", fmt.Sprint(1): "1"} {
		if got := jsString(in); got != want {
			t.Errorf("%v: %q, want %q", in, got, want)
		}
	}
	if got := jsString([]int{1}); got != "[1]" {
		t.Errorf("%q", got)
	}
}

// Spec: ADR-0040. Rich prop text is drawn from its stored form, as the React kit draws it.
func TestRichTextIsReadAndDrawnAsElements(t *testing.T) {
	cases := map[string]struct {
		value any
		want  string
	}{
		"a plain string": {"a <b>", "a &lt;b&gt;"},
		"marks, outermost first": {
			[]any{map[string]any{"type": "text", "text": "x", "marks": []any{map[string]any{"type": "italic"}, map[string]any{"type": "bold"}}}},
			"<strong><em>x</em></strong>",
		},
		"code":            {[]any{map[string]any{"type": "text", "text": "x", "marks": []any{map[string]any{"type": "code"}}}}, "<code>x</code>"},
		"a web link":      {linked("HTTPS://e.test/"), `<a href="HTTPS://e.test/" rel="noopener noreferrer">x</a>`},
		"a relative link": {linked("/docs"), `<a href="/docs">x</a>`},
		"an unsafe link":  {linked("javascript:alert(1)"), "x"},
		"something else":  {42.0, ""},
	}
	for name, c := range cases {
		var out bytes.Buffer
		if err := RichText(DecodeRich(map[string]any{"intro": c.value}, "intro")).Render(t.Context(), &out); err != nil {
			t.Fatal(err)
		}
		if out.String() != c.want {
			t.Errorf("%s: got %q, want %q", name, out.String(), c.want)
		}
	}
}

func linked(href string) []any {
	return []any{map[string]any{"type": "text", "text": "x", "marks": []any{map[string]any{"type": "link", "attrs": map[string]any{"href": href}}}}}
}
