package styles

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Spec: ADR-0042 (milestone 11), docs/specs/Block-styles.md section 5. The resolver reads the same
// cases as its TypeScript twin (admin/src/editor/styles/resolve.test.ts).

func TestResolveMatchesTheSharedCorpus(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/styles/resolve.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			Name    string         `json:"name"`
			Block   string         `json:"block"`
			Attrs   map[string]any `json:"attrs"`
			Classes []string       `json:"classes"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	c := loadDemo(t)
	for _, tc := range corpus.Cases {
		got := c.Resolve(tc.Block, tc.Attrs).Classes
		if len(got) == 0 && len(tc.Classes) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.Classes) {
			t.Errorf("%s:\n got %v\nwant %v", tc.Name, got, tc.Classes)
		}
	}
}

func TestResolveKeepsTheRulesOfCustomValuesOnce(t *testing.T) {
	c := loadDemo(t)
	attrs := map[string]any{"style": map[string]any{"dimensions": map[string]any{"minHeight": map[string]any{"base": "24rem", "md": "24rem"}}}}
	got := c.Resolve("group", attrs)
	if len(got.Classes) != 2 || len(got.Rules) != 2 {
		t.Fatalf("a base and a breakpoint rule are two classes: %+v", got)
	}
	for i, rule := range got.Rules {
		if !strings.HasPrefix(rule.CSS, "@layer rubrel.custom{") || !strings.Contains(rule.CSS, "min-block-size:24rem") {
			t.Errorf("rule %d: %s", i, rule.CSS)
		}
		if got.Rules[0].Class > got.Rules[len(got.Rules)-1].Class {
			t.Error("rules are sorted by class")
		}
	}
	if !strings.Contains(got.Rules[0].CSS+got.Rules[1].CSS, "@media (min-width:48rem)") {
		t.Error("the breakpoint's rule sits in its media query")
	}
}

func TestResolveNeverWritesAStoredStringAsCSS(t *testing.T) {
	c := loadDemo(t)
	hostile := map[string]any{"style": map[string]any{
		"dimensions": map[string]any{"minHeight": "24rem}</style><script>alert(1)</script>", "width": "calc(100%)"},
		"color":      map[string]any{"background": "#fff;background:url(x)"},
	}}
	got := c.Resolve("group", hostile)
	if len(got.Classes) != 0 || len(got.Rules) != 0 {
		t.Errorf("hostile values resolve to nothing: %+v", got)
	}
}

func TestResolveChecksTheAnchorAgain(t *testing.T) {
	c := loadDemo(t)
	for anchor, want := range map[string]string{"offer": "offer", "Offer": "", "1st": "", "a b": "", `a"><x`: "", "": ""} {
		if got := c.Resolve("section", map[string]any{"anchor": anchor}).ID; got != want {
			t.Errorf("anchor %q: %q, want %q", anchor, got, want)
		}
	}
	if got := c.Resolve("section", map[string]any{"anchor": 3}).ID; got != "" {
		t.Errorf("a number is no anchor: %q", got)
	}
}

func TestResolveAppliesRenames(t *testing.T) {
	c := loadDemo(t)
	c.Renamed = Renamed{Breakpoints: map[string]string{"tablet": "md"}, Tokens: map[string]string{"space-old": "space-4"}}
	attrs := map[string]any{"style": map[string]any{"spacing": map[string]any{"padding": map[string]any{"top": map[string]any{"base": "space-old", "tablet": "space-old"}}}}}
	want := []string{"rubrel-padding-top-space-4", "rubrel-md-padding-top-space-4"}
	if got := c.Resolve("section", attrs).Classes; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBlockClassIsForBlocksTheThemeStyles(t *testing.T) {
	c := loadDemo(t)
	for block, want := range map[string]string{"hero": "rubrel-block-hero", "section": "rubrel-block-section", "button": "rubrel-block-button", "paragraph": "", "nobody": ""} {
		if got := c.BlockClass(block); got != want {
			t.Errorf("%s: %q, want %q", block, got, want)
		}
	}
}

func TestValuesGiveHeadlessClientsTheCSSInForce(t *testing.T) {
	c := loadDemo(t)
	stored := map[string]any{"style": map[string]any{
		"spacing":    map[string]any{"padding": map[string]any{"top": map[string]any{"base": "space-4", "md": "space-8"}}, "blockGap": "space-6"},
		"dimensions": map[string]any{"minHeight": "24rem", "width": "50%"},
		"color":      map[string]any{"link": "cinnabar", "text": "space-4"},
		"typography": map[string]any{"letterCase": "upper"},
	}}
	got := c.Values(stored["style"])
	want := map[string]map[string]string{
		"padding-block-start": {"base": "1rem", "md": "3rem"},
		"gap":                 {"base": "1.5rem"},
		"min-block-size":      {"base": "24rem"},
		"inline-size":         {"base": "50%"},
		"link-color":          {"base": "#b8361a"},
		"text-transform":      {"base": "uppercase"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestResolveReadsOnlyWhatIsAStyle(t *testing.T) {
	c := loadDemo(t)
	for name, attrs := range map[string]map[string]any{
		"nil":            nil,
		"style a string": {"style": "space-4"},
		"empty object":   {"style": map[string]any{"spacing": map[string]any{"padding": map[string]any{"top": map[string]any{}}}}},
		"number value":   {"style": map[string]any{"spacing": map[string]any{"blockGap": 4.0}}},
		"variant number": {"variant": 3.0, "align": 3.0, "className": 3.0},
	} {
		if got := c.Resolve("section", attrs); len(got.Classes) != 0 || got.ID != "" {
			t.Errorf("%s: %+v", name, got)
		}
		if got := c.Values(attrs["style"]); len(got) != 0 {
			t.Errorf("%s values: %v", name, got)
		}
	}
}

// A value the theme does not take has no CSS value: a token it lacks, a keyword of another feature,
// a custom value its limits refuse.
func TestValuesLeaveOutWhatTheThemeDoesNotTake(t *testing.T) {
	c := loadDemo(t)
	got := c.Values(map[string]any{
		"spacing":    map[string]any{"blockGap": "space-404", "padding": map[string]any{"top": "9999rem"}},
		"typography": map[string]any{"letterCase": "wide", "fontSize": "no-such-size"},
	})
	if len(got) != 0 {
		t.Errorf("%v", got)
	}
	if c.isPreset("no-such-feature", "x") {
		t.Error("an unknown feature has no presets")
	}
}
