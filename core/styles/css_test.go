package styles

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The generated preset stylesheet (ADR 0042, ADR 0043): classes, cascade layers, breakpoints.

func TestGeneratedStylesheetIsTheCommittedOne(t *testing.T) {
	sheet := Generate(loadDemo(t))
	committed, err := os.ReadFile("../../themes/demo/generated/styles.css")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sheet.CSS, committed) {
		t.Error("themes/demo/generated/styles.css is stale: run make generate")
	}
	if !regexp.MustCompile(`^styles\.[0-9a-f]{12}\.css$`).MatchString(sheet.Name) {
		t.Errorf("file name %q", sheet.Name)
	}
	if again := Generate(loadDemo(t)); again.Name != sheet.Name {
		t.Error("generation is deterministic")
	}
}

func TestStylesheetRules(t *testing.T) {
	css := string(Generate(loadDemo(t)).CSS)
	if !strings.HasPrefix(css, LayerOrder+"\n") {
		t.Error("the layer order opens the file")
	}
	for _, rule := range []string{
		"--rubrel-spacing-space-4:1rem;",
		"--rubrel-font-family-display:\"Bodoni Moda\", serif;",
		"--rubrel-content-size:42rem;--rubrel-wide-size:72rem}",
		".rubrel-padding-top-space-4{padding-block-start:var(--rubrel-spacing-space-4)}",
		".rubrel-margin-left-space-2{margin-inline-start:var(--rubrel-spacing-space-2)}",
		".rubrel-gap-space-6{gap:var(--rubrel-spacing-space-6);--rubrel-block-gap:var(--rubrel-spacing-space-6)}",
		".rubrel-width-50{inline-size:50%}",
		".rubrel-case-upper{text-transform:uppercase}",
		".rubrel-link-cinnabar a{color:var(--rubrel-color-cinnabar)}",
		".rubrel-bg-paper{background-color:var(--rubrel-color-paper)}",
		".rubrel-border-style-dashed{border-style:dashed}",
		".rubrel-shadow-sm{box-shadow:var(--rubrel-shadow-sm)}",
		".rubrel-align-wide{max-inline-size:var(--rubrel-wide-size);margin-inline:auto}",
		".rubrel-md-padding-top-space-8{padding-block-start:var(--rubrel-spacing-space-8)}",
		".rubrel-lg-font-size-xl{font-size:var(--rubrel-font-size-xl)}",
		".rubrel-block-hero.rubrel-style-ink{color:var(--rubrel-color-paper);background-color:var(--rubrel-color-ink)}",
		".rubrel-block-button.rubrel-style-outline{color:var(--rubrel-color-ink);background-color:var(--rubrel-color-paper);border-width:var(--rubrel-border-width-thin);border-style:solid;border-color:var(--rubrel-color-ink)}",
	} {
		if !strings.Contains(css, rule) {
			t.Errorf("missing %s", rule)
		}
	}
	if strings.Contains(css, "rubrel-md-color-") || strings.Contains(css, "rubrel-md-shadow-") {
		t.Error("only responsive features get rules per breakpoint")
	}
	if strings.Contains(css, "style=") || strings.Contains(css, "!important") {
		t.Error("the sheet never relies on inline styles or !important")
	}
}

// Layers and order: defaults < variants < presets, and inside a layer each breakpoint follows base
// in ascending order, so the nearest breakpoint at or below the width wins.
func TestLayersAndBreakpointOrder(t *testing.T) {
	css := string(Generate(loadDemo(t)).CSS)
	order := []string{"@layer rubrel.defaults {", ".rubrel-block-section{", "@media (min-width:64rem){\n.rubrel-block-section{",
		"@layer rubrel.variants {", "@layer rubrel.presets {", ".rubrel-padding-top-space-2{",
		"@media (min-width:48rem){", ".rubrel-md-padding-top-space-2{", "@media (min-width:64rem){\n.rubrel-lg-padding-top-space-2{"}
	at := 0
	for _, part := range order {
		i := strings.Index(css[at:], part)
		if i < 0 {
			t.Fatalf("%q missing or out of order", part)
		}
		at += i + len(part)
	}
	if strings.Count(css, "{") != strings.Count(css, "}") {
		t.Error("unbalanced braces")
	}
}

func TestPresetClassNames(t *testing.T) {
	cases := map[string]string{
		PresetClass("spacing.padding.top", "", "space-4"):   "rubrel-padding-top-space-4",
		PresetClass("spacing.padding.top", Base, "space-4"): "rubrel-padding-top-space-4",
		PresetClass("dimensions.width", "md", "50%"):        "rubrel-md-width-50",
		PresetClass("color.background", "", "ink"):          "rubrel-bg-ink",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	if TokenProperty("borderWidth", "thin") != "--rubrel-border-width-thin" {
		t.Error("scale keys become kebab case")
	}
}

func TestCustomValuesInThemeDefaults(t *testing.T) {
	c, err := parseWith(t, `"blocks": {"group": {"style": {"spacing": {"padding": {"top": "20px"}}, "color": {"link": "#AA0000"}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	css := string(Generate(c).CSS)
	for _, rule := range []string{".rubrel-block-group{padding-block-start:20px}", ".rubrel-block-group a{color:#aa0000}"} {
		if !strings.Contains(css, rule) {
			t.Errorf("missing %s", rule)
		}
	}
	if c.Tokens.Scale("nothing") != nil {
		t.Error("unknown scale")
	}
}
