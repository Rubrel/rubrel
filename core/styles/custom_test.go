package styles

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Spec: ADR-0042 (custom values): the rule of a custom value, on the corpus the TypeScript twin reads.
func TestCustomRulesMatchTheCorpus(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/styles/custom.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Feature, Breakpoint, Value, Class, CSS string
		Media                                  bool
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	c := loadDemo(t)
	for _, tc := range cases {
		got, ok := c.CustomRule(Feature(tc.Feature), tc.Breakpoint, tc.Value, tc.Media)
		if ok != (tc.Class != "") || got.Class != tc.Class || got.CSS != tc.CSS {
			t.Errorf("%s %s %q: got %+v (%v), want %s %s", tc.Feature, tc.Breakpoint, tc.Value, got, ok, tc.Class, tc.CSS)
		}
	}
	if len(cases) < 8 {
		t.Errorf("the corpus holds %d cases", len(cases))
	}
}

func TestCustomClassSeparatesWhatDiffers(t *testing.T) {
	a := CustomClass("", "color:#fff", "base")
	for _, other := range []string{CustomClass(" a", "color:#fff", "base"), CustomClass("", "color:#fff", "md"), CustomClass("", "color:#000", "base")} {
		if other == a {
			t.Errorf("%s collides", other)
		}
	}
}

func FuzzCustomRule(f *testing.F) {
	f.Add("dimensions.minHeight", "md", "20rem")
	f.Add("color.text", "base", "#abc")
	f.Add("shadow", "base", "red; background:url(x)")
	c, err := Parse("styles.json", []byte(minimal+`, "custom": {"dimensions": true, "color": true, "spacing": true}}`), nil)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, feature, breakpoint, value string) {
		if r, ok := c.CustomRule(Feature(feature), breakpoint, value, true); ok {
			for _, bad := range []string{"url", ";;", "expression", "<", "\\", "@import"} {
				if strings.Contains(r.CSS, bad) {
					t.Fatalf("%q produced %q", value, r.CSS)
				}
			}
		}
	})
}
