package styles

import (
	"slices"
	"strings"
)

// The resolver of ADR 0042 (docs/specs/Block-styles.md section 5): a block's stored attributes become
// the classes and the HTML id its element carries, and the rules of its custom values. It is the Go
// twin of resolveClasses in admin/src/editor/styles/resolve.ts: both read testdata/styles/resolve.json,
// so the lists stay identical. Nothing it returns comes from a stored string as it is: names are
// checked against their patterns again, and CSS is written from parsed values.

// Resolved is what the view builder takes from a block's style.
type Resolved struct {
	// Classes are the block's classes, in a fixed order: its block style, its presets, its alignment,
	// its own classes.
	Classes []string
	// ID is the block's HTML id (its anchor), when it is valid. Uniqueness in the entry is the
	// caller's: only it sees the whole document.
	ID string
	// Rules are the rules of the block's custom values, one per class, sorted by class.
	Rules []CustomRule
}

// Resolve resolves a block's stored attributes (style, variant, align, className, anchor) against the
// theme. An unknown token, breakpoint, block style or malformed name is dropped, never written.
func (c *Config) Resolve(block string, attrs map[string]any) Resolved {
	var out Resolved
	if variant, _ := attrs["variant"].(string); variant != "" && namePattern.MatchString(variant) && c.hasVariant(block, variant) {
		out.Classes = append(out.Classes, "rubrel-style-"+variant)
	}
	rules := map[string]CustomRule{}
	out.Classes = append(out.Classes, c.presetClasses(attrs["style"], rules)...)
	if align, _ := attrs["align"].(string); align == "wide" || align == "full" {
		out.Classes = append(out.Classes, "rubrel-align-"+align)
	}
	out.Classes = append(out.Classes, ownClasses(attrs["className"], out.Classes)...)
	if anchor, _ := attrs["anchor"].(string); anchorPattern.MatchString(anchor) {
		out.ID = anchor
	}
	for _, class := range sortedKeys(rules) {
		out.Rules = append(out.Rules, rules[class])
	}
	return out
}

func (c *Config) hasVariant(block, variant string) bool {
	return slices.ContainsFunc(c.Blocks[block].Styles, func(v Variant) bool { return v.Name == variant })
}

// BlockClass is the class a block's element needs for the theme's defaults and block styles to
// reach it (".rubrel-block-<name>" in the generated stylesheet), or "" when the theme styles no
// rule of the block. Elements that already carry it print it once.
func (c *Config) BlockClass(block string) string {
	b, ok := c.Blocks[block]
	if !ok || b.Style == nil && len(b.Styles) == 0 {
		return ""
	}
	return "rubrel-block-" + block
}

// presetClasses lists the classes of a stored style: features in the inspector's order, base first,
// then the breakpoints in the theme's ascending order. A breakpoint key counts only for a responsive
// feature and a breakpoint the theme has. Custom values add their rules to rules.
func (c *Config) presetClasses(stored any, rules map[string]CustomRule) []string {
	var classes []string
	for _, f := range c.storedFeatures(stored) {
		for _, bp := range c.allowedBreakpoints(f.feature) {
			value, ok := f.values[bp]
			if !ok {
				continue
			}
			class := c.valueClass(f.feature, bp, value, rules)
			if class != "" && !slices.Contains(classes, class) {
				classes = append(classes, class)
			}
		}
	}
	return classes
}

// valueClass is the class of one value: a preset's, or a custom value's, whose rule is kept.
func (c *Config) valueClass(f Feature, bp, value string, rules map[string]CustomRule) string {
	if c.isPreset(f, value) {
		return PresetClass(f, bp, value)
	}
	rule, ok := c.CustomRule(f, bp, value, bp != Base)
	if !ok {
		return ""
	}
	rules[rule.Class] = rule
	return rule.Class
}

// isPreset reports whether a stored value is a preset of this theme for the feature: a token of its
// scale or one of its keywords.
func (c *Config) isPreset(f Feature, value string) bool {
	r, ok := styleRules[f]
	switch {
	case !ok:
		return false
	case r.scale != "":
		return c.Tokens.Scale(r.scale).Has(value)
	}
	return slices.Contains(r.keywords, value)
}

// allowedBreakpoints lists, for a feature, the keys a value may sit under: base, and the theme's
// breakpoints when the feature is responsive.
func (c *Config) allowedBreakpoints(f Feature) []string {
	out := []string{Base}
	if c.IsResponsive(f) {
		for _, bp := range c.Breakpoints {
			out = append(out, bp.Name)
		}
	}
	return out
}

type storedFeature struct {
	feature Feature
	values  map[string]string
}

// storedFeatures reads a stored style leniently, in the inspector's order, with the theme's renames
// applied: what is not a style feature is left out, as pasted or hand-written JSON never reaches the
// resolver as it is.
func (c *Config) storedFeatures(stored any) []storedFeature {
	flat := map[Feature]map[string]string{}
	flatten(stored, "", flat)
	var out []storedFeature
	for _, f := range Features {
		values, ok := flat[f]
		if !ok {
			continue
		}
		renamed := make(map[string]string, len(values))
		for bp, value := range values {
			if to, ok := c.Renamed.Breakpoints[bp]; ok {
				bp = to
			}
			if to, ok := c.Renamed.Tokens[value]; ok {
				value = to
			}
			renamed[bp] = value
		}
		out = append(out, storedFeature{f, renamed})
	}
	return out
}

func flatten(raw any, prefix string, into map[Feature]map[string]string) {
	object, ok := raw.(map[string]any)
	if !ok {
		return
	}
	for key, value := range object {
		path := join(prefix, key)
		if _, leaf := styleRules[Feature(path)]; !leaf {
			flatten(value, path, into)
			continue
		}
		if values := leafValues(value); values != nil {
			into[Feature(path)] = values
		}
	}
}

// leafValues reads a value: a string is short for {base: value}; an object keeps its string members.
func leafValues(raw any) map[string]string {
	switch v := raw.(type) {
	case string:
		return map[string]string{Base: v}
	case map[string]any:
		out := map[string]string{}
		for bp, value := range v {
			if s, ok := value.(string); ok {
				out[bp] = s
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// ownClasses are the author's classes: the first four of the list, each checked again against the
// pattern, without the reserved prefix, once, and not already among taken.
func ownClasses(raw any, taken []string) []string {
	text, _ := raw.(string)
	names := strings.Fields(text)
	if len(names) > maxClassNames {
		names = names[:maxClassNames]
	}
	var out []string
	for _, name := range names {
		if classPattern.MatchString(name) && !strings.HasPrefix(name, reservedClassPrefix) &&
			!slices.Contains(out, name) && !slices.Contains(taken, name) {
			out = append(out, name)
		}
	}
	return out
}

// Values is the resolved form of a block's style for headless clients: each CSS property it sets and,
// per breakpoint, the CSS value in force there ("padding-block-start": {"base": "1rem", "md": "2rem"}).
// Tokens are given as the CSS they stand for.
func (c *Config) Values(stored any) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, f := range c.storedFeatures(stored) {
		if p, ok := presets[f.feature]; ok {
			c.addValues(out, f, p)
		}
	}
	return out
}

// addValues adds the CSS values of one stored feature, for each breakpoint the theme allows it at.
func (c *Config) addValues(out map[string]map[string]string, f storedFeature, p preset) {
	for _, bp := range c.allowedBreakpoints(f.feature) {
		raw, ok := f.values[bp]
		if !ok {
			continue
		}
		css, ok := c.literal(f.feature, raw)
		if !ok {
			continue
		}
		for _, prop := range publicProps(p) {
			if out[prop] == nil {
				out[prop] = map[string]string{}
			}
			out[prop][bp] = css
		}
	}
}

// publicProps are the CSS properties a preset sets that headless clients are told about: not the
// internal custom properties, and a link colour under its own name.
func publicProps(p preset) []string {
	var out []string
	for _, prop := range p.props {
		switch {
		case strings.HasPrefix(prop, "--"):
		case p.suffix != "":
			out = append(out, "link-"+prop)
		default:
			out = append(out, prop)
		}
	}
	return out
}

// literal writes a stored value as the CSS it stands for, or false when the theme does not take it.
func (c *Config) literal(f Feature, raw string) (string, bool) {
	r := styleRules[f]
	if slices.Contains(r.keywords, raw) {
		return cssValue(f, raw), true
	}
	v, err := ParseValue(raw)
	if err != nil {
		return "", false
	}
	if v.Kind == Token {
		for _, t := range c.Tokens.Scale(r.scale) {
			if t.Name == v.Name {
				return t.Value, true
			}
		}
		return "", false
	}
	if _, ok := c.CustomRule(f, Base, raw, false); !ok {
		return "", false
	}
	return v.CSS(), true
}
