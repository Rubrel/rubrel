package styles

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// CustomRule is the rule one custom value renders as (ADR 0042, docs/specs/Block-styles.md section 5):
// a class named after its content, and the CSS that class stands for, in the theme's custom layer.
// Equal declarations at the same breakpoint share one class, so the page carries each rule once.
type CustomRule struct {
	Class string
	CSS   string
}

// CustomClass names the class of a custom rule: "rubrel-c-" and the FNV-1a hash (32 bits, eight hex
// digits) of the rule body and breakpoint. The TypeScript twin is customRule in styles/custom.ts;
// both read testdata/styles/custom.json.
func CustomClass(suffix, declarations, breakpoint string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(suffix + "{" + declarations + "}@" + breakpoint))
	return fmt.Sprintf("rubrel-c-%08x", h.Sum32())
}

// CustomRule builds the rule of a custom value of a feature at a breakpoint. It builds from the
// parsed value, never from the stored string, and reports false when the value is not a custom length
// or colour the feature takes, or the theme does not allow custom values for it. With media false the
// breakpoint's media query is left out (the editor's canvas applies one breakpoint at a time).
func (c *Config) CustomRule(f Feature, breakpoint, raw string, media bool) (CustomRule, bool) {
	r, ok := styleRules[f]
	v, err := ParseValue(raw)
	if !ok || err != nil || !v.IsCustom() || r.custom == "" || (v.Kind == Color) != r.color || !c.Custom.allows(r.custom) {
		return CustomRule{}, false
	}
	p := presets[f]
	declarations := make([]string, len(p.props))
	for i, prop := range p.props {
		declarations[i] = prop + ":" + v.CSS()
	}
	body := strings.Join(declarations, ";")
	class := CustomClass(p.suffix, body, breakpoint)
	rule := "." + class + p.suffix + "{" + body + "}"
	if bp, found := c.Breakpoint(breakpoint); media && found {
		rule = "@media (min-width:" + bp.MinWidth + "){" + rule + "}"
	}
	return CustomRule{Class: class, CSS: "@layer rubrel.custom{" + rule + "}"}, true
}
