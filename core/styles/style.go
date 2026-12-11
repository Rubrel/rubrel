package styles

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Base is the breakpoint with no minimum width. A plain stored value is short for {"base": value}.
const Base = "base"

// Style is a block's stored style (the "style" attribute, or a theme default), flattened by feature.
// Each feature maps breakpoint names to raw values; unknown names are kept, as storage must keep them.
type Style map[Feature]map[string]string

// UnmarshalJSON flattens the nested object of urn:rubrel:schema:block-style.
func (s *Style) UnmarshalJSON(data []byte) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return err
	}
	*s = Style{}
	return s.read("", object)
}

func (s Style) read(prefix string, object map[string]json.RawMessage) error {
	for _, key := range sortedKeys(object) {
		path := join(prefix, key)
		raw := object[key]
		if _, leaf := styleRules[Feature(path)]; leaf {
			values, err := readValue(raw)
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			s[Feature(path)] = values
			continue
		}
		var nested map[string]json.RawMessage
		if _, group := groups[path]; !group || json.Unmarshal(raw, &nested) != nil {
			return fmt.Errorf("%s is not a style feature", path)
		}
		if err := s.read(path, nested); err != nil {
			return err
		}
	}
	return nil
}

func readValue(raw json.RawMessage) (map[string]string, error) {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return map[string]string{Base: single}, nil
	}
	var perBreakpoint map[string]string
	if err := json.Unmarshal(raw, &perBreakpoint); err != nil || len(perBreakpoint) == 0 {
		return nil, fmt.Errorf("a value is a string or an object of breakpoint names to strings")
	}
	return perBreakpoint, nil
}

// MarshalJSON writes the nested form back, with plain values where only base is set.
func (s Style) MarshalJSON() ([]byte, error) {
	root := map[string]any{}
	for f, values := range s {
		parts := strings.Split(string(f), ".")
		node := root
		for _, p := range parts[:len(parts)-1] {
			child, ok := node[p].(map[string]any)
			if !ok {
				child = map[string]any{}
				node[p] = child
			}
			node = child
		}
		var value any = values
		if v, ok := values[Base]; ok && len(values) == 1 {
			value = v
		}
		node[parts[len(parts)-1]] = value
	}
	return json.Marshal(root)
}

// rule describes what values a stored feature takes.
type rule struct {
	scale    string   // token scale in styles.json, or "" for a fixed keyword list
	keywords []string // fixed values, when the feature has no scale
	custom   string   // custom group in styles.json ("spacing"…), or "" when custom values never apply
	color    bool     // custom values are colours rather than lengths
}

var widthKeywords = []string{"25%", "50%", "75%", "100%"}

// styleRules lists the features a stored style may hold; anchor, classes and alignment are separate
// attributes (ADR 0042).
var styleRules = map[Feature]rule{
	"spacing.padding.top": {scale: "spacing", custom: "spacing"}, "spacing.padding.right": {scale: "spacing", custom: "spacing"},
	"spacing.padding.bottom": {scale: "spacing", custom: "spacing"}, "spacing.padding.left": {scale: "spacing", custom: "spacing"},
	"spacing.margin.top": {scale: "spacing", custom: "spacing"}, "spacing.margin.right": {scale: "spacing", custom: "spacing"},
	"spacing.margin.bottom": {scale: "spacing", custom: "spacing"}, "spacing.margin.left": {scale: "spacing", custom: "spacing"},
	"spacing.blockGap":      {scale: "spacing", custom: "spacing"},
	"dimensions.minHeight":  {scale: "spacing", custom: "dimensions"},
	"dimensions.width":      {keywords: widthKeywords, custom: "dimensions"},
	"typography.fontSize":   {scale: "fontSize", custom: "typography"},
	"typography.lineHeight": {scale: "lineHeight"},
	"typography.fontFamily": {scale: "fontFamily"},
	"typography.letterCase": {keywords: []string{"none", "upper", "lower", "capitalize"}},
	"color.text":            {scale: "color", custom: "color", color: true},
	"color.background":      {scale: "color", custom: "color", color: true},
	"color.link":            {scale: "color", custom: "color", color: true},
	"border.width":          {scale: "borderWidth", custom: "border"},
	"border.style":          {keywords: []string{"solid", "dashed", "dotted"}},
	"border.color":          {scale: "color", custom: "border", color: true},
	"border.radius":         {scale: "radius", custom: "border"},
	"shadow":                {scale: "shadow"},
}

// Origin says who wrote a style, which decides whether custom values need the theme's permission.
type Origin int

const (
	// FromTheme is a default or a block style in styles.json: custom values are always allowed.
	FromTheme Origin = iota
	// FromContent is a block's stored style: custom values need the theme's "custom" switch.
	FromContent
)

// Problem is one rule a style breaks, at a path inside the style object.
type Problem struct {
	Path    string
	Message string
}

// Check verifies a style against the theme: the block supports each feature, tokens and keywords
// exist, breakpoints exist and the feature is responsive, and custom values are allowed. It is the
// membership layer of ADR 0042; callers apply it only to values a request changes.
func (c *Config) Check(block string, style Style, origin Origin) []Problem {
	supports := c.SupportsOf(block)
	var problems []Problem
	for _, f := range Features {
		values, ok := style[f]
		if !ok {
			continue
		}
		path := "/" + strings.ReplaceAll(string(f), ".", "/")
		if !supports.Has(f) {
			problems = append(problems, Problem{path, fmt.Sprintf("block %s does not support %s", block, f)})
			continue
		}
		for _, bp := range sortedKeys(values) {
			if msg := c.checkBreakpoint(f, bp); msg != "" {
				problems = append(problems, Problem{path + "/" + bp, msg})
				continue
			}
			if msg := c.checkValue(f, values[bp], origin); msg != "" {
				problems = append(problems, Problem{path + "/" + bp, msg})
			}
		}
	}
	return problems
}

func (c *Config) checkBreakpoint(f Feature, bp string) string {
	if bp == Base {
		return ""
	}
	if _, ok := c.Breakpoint(bp); !ok {
		return fmt.Sprintf("unknown breakpoint %q", bp)
	}
	if !c.IsResponsive(f) {
		return fmt.Sprintf("%s does not take values per breakpoint in this theme", f)
	}
	return ""
}

func (c *Config) checkValue(f Feature, raw string, origin Origin) string {
	r := styleRules[f]
	if slices.Contains(r.keywords, raw) {
		return ""
	}
	v, err := ParseValue(raw)
	if err != nil {
		return err.Error()
	}
	if v.Kind == Token {
		if r.scale != "" && c.Tokens.Scale(r.scale).Has(v.Name) {
			return ""
		}
		return fmt.Sprintf("%q is not a %s value of this theme", raw, f)
	}
	if r.custom == "" || v.Kind == Color != r.color {
		return fmt.Sprintf("%s takes no custom value like %q", f, raw)
	}
	if origin == FromContent && !c.Custom.allows(r.custom) {
		return fmt.Sprintf("this theme allows no custom %s values", r.custom)
	}
	return c.checkMaxLength(v)
}

func (c *Config) checkMaxLength(v Value) string {
	limit, err := ParseValue(c.Custom.MaxLength)
	if err != nil {
		return ""
	}
	max, okMax := limit.Pixels()
	px, ok := v.Pixels()
	if okMax && ok && (px > max || -px > max) {
		return fmt.Sprintf("%s is larger than this theme's limit of %s", v, c.Custom.MaxLength)
	}
	return ""
}

func (c Custom) allows(group string) bool {
	switch group {
	case "spacing":
		return c.Spacing
	case "dimensions":
		return c.Dimensions
	case "typography":
		return c.Typography
	case "color":
		return c.Color
	case "border":
		return c.Border
	}
	return false
}
