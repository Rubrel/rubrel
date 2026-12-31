package styles

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/blocks/schemas"
)

// Block supports (x-rubrel.supports) and the membership check of stored styles (ADR 0042).

func TestEveryCoreBlockDeclaresValidSupports(t *testing.T) {
	blocks := registeredBlocks(t)
	for _, name := range []string{"section", "group", "columns", "column", "buttons", "button", "table", "details", "callout", "spacer", "hero"} {
		if _, ok := blocks[name]; !ok {
			t.Errorf("block %s is not registered", name)
		}
	}
	if got := blocks["section"].List(); got[0] != "spacing.padding.top" || !blocks["section"].Has("align.full") {
		t.Errorf("section supports %v", got)
	}
	if blocks["section"].Has("spacing.margin.left") {
		t.Error(`"margin": ["top", "bottom"] leaves the sides out`)
	}
}

func TestParseSupports(t *testing.T) {
	s, err := ParseSupports(json.RawMessage(`{"color": {"text": true}, "border": true, "className": false}`))
	if err != nil {
		t.Fatal(err)
	}
	want := "color.text border.width border.style border.color border.radius"
	if got := fmtList(s.List()); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if none, _ := ParseSupports(nil); !none.Has("className") || len(none) != 1 {
		t.Error("without supports a block takes additional CSS classes only")
	}
	for _, bad := range []string{`{"glow": true}`, `{"spacing": {"padding": "yes"}}`, `{"margin": ["middle"]}`, `{"spacing": ["sideways"]}`} {
		if _, err := ParseSupports(json.RawMessage(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func fmtList(features []Feature) string {
	parts := make([]string, len(features))
	for i, f := range features {
		parts[i] = string(f)
	}
	return strings.Join(parts, " ")
}

func TestBlockSupportsNeedsANamedBlock(t *testing.T) {
	if _, _, err := BlockSupports([]byte(`{"x-rubrel": {}}`)); err == nil {
		t.Error("a schema without a name is refused")
	}
	if _, _, err := BlockSupports([]byte(`[`)); err == nil {
		t.Error("malformed JSON is refused")
	}
	if _, _, err := BlockSupports([]byte(`{"x-rubrel": {"name": "x", "supports": {"glow": true}}}`)); err == nil {
		t.Error("an unknown feature is refused")
	}
}

func TestReadBlocksRefusesTwoBlocksWithOneName(t *testing.T) {
	blocks := map[string]Supports{"group": {}}
	if err := ReadBlocks(schemas.FS, ".", blocks); err == nil || !strings.Contains(err.Error(), "declared twice") {
		t.Errorf("got %v", err)
	}
}

func decodeStyle(t *testing.T, raw string) Style {
	t.Helper()
	var s Style
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStyleRoundTrip(t *testing.T) {
	raw := `{"color":{"text":"ink"},"spacing":{"padding":{"top":{"base":"space-4","md":"space-8"}}}}`
	s := decodeStyle(t, raw)
	if s["spacing.padding.top"]["md"] != "space-8" || s["color.text"][Base] != "ink" {
		t.Fatalf("flattened %v", s)
	}
	out, err := json.Marshal(s)
	if err != nil || string(out) != raw {
		t.Errorf("round trip %s, %v", out, err)
	}
	for _, bad := range []string{`{"glow": "x"}`, `{"spacing": "x"}`, `{"shadow": 3}`, `{"shadow": {}}`, `[]`} {
		var s Style
		if err := json.Unmarshal([]byte(bad), &s); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestCheckStoredStyles(t *testing.T) {
	c := loadDemo(t)
	ok := decodeStyle(t, `{"spacing": {"padding": {"top": {"base": "space-4", "lg": "space-9"}}}, "color": {"background": "paper"},
		"dimensions": {"minHeight": "24rem"}, "border": {"style": "dashed"}}`)
	if problems := c.Check("group", ok, FromContent); len(problems) != 0 {
		t.Errorf("valid style refused: %v", problems)
	}
	cases := map[string]struct{ block, style, path string }{
		"unsupported":        {"spacer", `{"color": {"text": "ink"}}`, "/color/text"},
		"unknown token":      {"group", `{"color": {"text": "teal"}}`, "/color/text/base"},
		"token of a scale":   {"group", `{"color": {"text": "space-4"}}`, "/color/text/base"},
		"unknown breakpoint": {"group", `{"spacing": {"padding": {"top": {"xl": "space-4"}}}}`, "/spacing/padding/top/xl"},
		"not responsive":     {"group", `{"color": {"text": {"md": "ink"}}}`, "/color/text/md"},
		"custom off":         {"group", `{"color": {"text": "#123456"}}`, "/color/text/base"},
		"wrong custom kind":  {"group", `{"spacing": {"padding": {"top": "#123"}}}`, "/spacing/padding/top/base"},
		"keyword only":       {"group", `{"border": {"style": "groove"}}`, "/border/style/base"},
		"never custom":       {"group", `{"shadow": "4px"}`, "/shadow/base"},
		"over the limit":     {"group", `{"dimensions": {"minHeight": "200rem"}}`, "/dimensions/minHeight/base"},
		"malformed":          {"group", `{"dimensions": {"minHeight": "1e3px"}}`, "/dimensions/minHeight/base"},
	}
	for name, cs := range cases {
		problems := c.Check(cs.block, decodeStyle(t, cs.style), FromContent)
		if len(problems) != 1 || problems[0].Path != cs.path {
			t.Errorf("%s: got %v, want one problem at %s", name, problems, cs.path)
		}
	}
	theme := decodeStyle(t, `{"spacing": {"padding": {"top": "20px"}}}`)
	if problems := c.Check("group", theme, FromTheme); len(problems) != 0 {
		t.Errorf("theme defaults may use custom values: %v", problems)
	}
	if problems := c.Check("group", theme, FromContent); len(problems) != 1 {
		t.Errorf("content needs the theme's custom switch: %v", problems)
	}
}

func TestCustomSwitches(t *testing.T) {
	all := Custom{Spacing: true, Dimensions: true, Typography: true, Color: true, Border: true}
	for _, g := range []string{"spacing", "dimensions", "typography", "color", "border"} {
		if !all.allows(g) || (Custom{}).allows(g) {
			t.Errorf("switch %s", g)
		}
	}
	if all.allows("shadow") {
		t.Error("shadows never take custom values")
	}
}

func TestBlockSupportsChecksTokenProps(t *testing.T) {
	ok := `{"x-rubrel": {"name": "spacer"}, "properties": {"height": {"type": "string", "x-rubrel-token": "spacing"}}}`
	if _, _, err := BlockSupports([]byte(ok)); err != nil {
		t.Fatalf("a spacing token prop is valid: %v", err)
	}
	for name, schema := range map[string]string{
		"unknown scale": `{"x-rubrel": {"name": "x"}, "properties": {"h": {"type": "string", "x-rubrel-token": "weight"}}}`,
		"not a string":  `{"x-rubrel": {"name": "x"}, "properties": {"h": {"type": "number", "x-rubrel-token": "spacing"}}}`,
		"with an enum":  `{"x-rubrel": {"name": "x"}, "properties": {"h": {"type": "string", "enum": ["a"], "x-rubrel-token": "spacing"}}}`,
	} {
		if _, _, err := BlockSupports([]byte(schema)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
