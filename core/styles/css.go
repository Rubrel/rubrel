package styles

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

// LayerOrder is the cascade layer statement that opens the generated stylesheet (ADR 0042): the
// theme's own CSS sits lowest, a block's own presets beat its block style, which beats the theme's
// defaults, and custom values win. Rules for additional CSS classes are placed by the theme.
const LayerOrder = "@layer rubrel.theme, rubrel.defaults, rubrel.variants, rubrel.presets, rubrel.custom;"

// URLPrefix is where the generated stylesheet is served: URLPrefix + Stylesheet.Name. The name carries
// a hash of the content, so the URL is immutable.
const URLPrefix = "/_rubrel/theme/"

// URL is the path the stylesheet is served at.
func (s Stylesheet) URL() string { return URLPrefix + s.Name }

// Stylesheet is the generated CSS of a theme and the content-hashed file name it is served under.
type Stylesheet struct {
	Name string
	CSS  []byte
}

// preset says how one feature renders: the class stem, the properties it sets, and a selector
// suffix (links are styled through the block's descendants).
type preset struct {
	stem   string
	props  []string
	suffix string
}

var presets = map[Feature]preset{
	"spacing.padding.top":    {"padding-top", []string{"padding-block-start"}, ""},
	"spacing.padding.right":  {"padding-right", []string{"padding-inline-end"}, ""},
	"spacing.padding.bottom": {"padding-bottom", []string{"padding-block-end"}, ""},
	"spacing.padding.left":   {"padding-left", []string{"padding-inline-start"}, ""},
	"spacing.margin.top":     {"margin-top", []string{"margin-block-start"}, ""},
	"spacing.margin.right":   {"margin-right", []string{"margin-inline-end"}, ""},
	"spacing.margin.bottom":  {"margin-bottom", []string{"margin-block-end"}, ""},
	"spacing.margin.left":    {"margin-left", []string{"margin-inline-start"}, ""},
	"spacing.blockGap":       {"gap", []string{"gap", "--rubrel-block-gap"}, ""},
	"dimensions.minHeight":   {"min-height", []string{"min-block-size"}, ""},
	"dimensions.width":       {"width", []string{"inline-size"}, ""},
	"typography.fontSize":    {"font-size", []string{"font-size"}, ""},
	"typography.lineHeight":  {"line-height", []string{"line-height"}, ""},
	"typography.fontFamily":  {"font-family", []string{"font-family"}, ""},
	"typography.letterCase":  {"case", []string{"text-transform"}, ""},
	"color.text":             {"color", []string{"color"}, ""},
	"color.background":       {"bg", []string{"background-color"}, ""},
	"color.link":             {"link", []string{"color"}, " a"},
	"border.width":           {"border-width", []string{"border-width"}, ""},
	"border.style":           {"border-style", []string{"border-style"}, ""},
	"border.color":           {"border-color", []string{"border-color"}, ""},
	"border.radius":          {"radius", []string{"border-radius"}, ""},
	"shadow":                 {"shadow", []string{"box-shadow"}, ""},
}

// keywordCSS maps fixed keywords to CSS where they differ.
var keywordCSS = map[string]string{"upper": "uppercase", "lower": "lowercase"}

var camelHump = regexp.MustCompile(`[A-Z]`)

// kebab turns a scale key into the segment of its custom properties ("fontSize" → "font-size").
func kebab(s string) string {
	return camelHump.ReplaceAllStringFunc(s, func(m string) string { return "-" + strings.ToLower(m) })
}

// TokenProperty is the custom property holding a token ("--rubrel-spacing-space-4").
func TokenProperty(scale, name string) string { return "--rubrel-" + kebab(scale) + "-" + name }

// PresetClass is the class a preset value renders as, at a breakpoint ("" or Base for none):
// "rubrel-padding-top-space-4", "rubrel-md-padding-top-space-8", "rubrel-width-50".
func PresetClass(f Feature, breakpoint, value string) string {
	name := strings.TrimSuffix(value, "%")
	if breakpoint == "" || breakpoint == Base {
		return "rubrel-" + presets[f].stem + "-" + name
	}
	return "rubrel-" + breakpoint + "-" + presets[f].stem + "-" + name
}

// cssValue writes a valid stored value of a feature as CSS.
func cssValue(f Feature, raw string) string {
	r := styleRules[f]
	for _, k := range r.keywords {
		if k == raw {
			if css, ok := keywordCSS[raw]; ok {
				return css
			}
			return raw
		}
	}
	v, _ := ParseValue(raw)
	if v.Kind == Token {
		return "var(" + TokenProperty(r.scale, v.Name) + ")"
	}
	return v.CSS()
}

// Generate writes the theme's stylesheet: token custom properties and block defaults, block styles,
// and one class per preset value and breakpoint. It is deterministic, so its hash names the file.
func Generate(c *Config) Stylesheet {
	var b strings.Builder
	b.WriteString(LayerOrder + "\n")
	b.WriteString("@layer rubrel.defaults {\n")
	c.writeRoot(&b)
	for _, name := range sortedKeys(c.Blocks) {
		if style := c.Blocks[name].Style; style != nil {
			c.writeStyle(&b, ".rubrel-block-"+name, *style)
		}
	}
	b.WriteString("}\n@layer rubrel.variants {\n")
	for _, name := range sortedKeys(c.Blocks) {
		for _, v := range c.Blocks[name].Styles {
			if v.Style != nil {
				c.writeStyle(&b, ".rubrel-block-"+name+".rubrel-style-"+v.Name, *v.Style)
			}
		}
	}
	b.WriteString("}\n@layer rubrel.presets {\n")
	c.writePresets(&b, Base)
	b.WriteString(".rubrel-align-wide{max-inline-size:var(--rubrel-wide-size);margin-inline:auto}\n")
	b.WriteString(".rubrel-align-full{max-inline-size:none}\n")
	for _, bp := range c.Breakpoints {
		fmt.Fprintf(&b, "@media (min-width:%s){\n", bp.MinWidth)
		c.writePresets(&b, bp.Name)
		b.WriteString("}\n")
	}
	b.WriteString("}\n")
	css := []byte(b.String())
	sum := sha256.Sum256(css)
	return Stylesheet{Name: "styles." + hex.EncodeToString(sum[:6]) + ".css", CSS: css}
}

func (c *Config) writeRoot(b *strings.Builder) {
	b.WriteString(":root{")
	for _, s := range c.Tokens.scales() {
		for _, t := range *s.scale {
			fmt.Fprintf(b, "%s:%s;", TokenProperty(s.key, t.Name), t.Value)
		}
	}
	fmt.Fprintf(b, "--rubrel-content-size:%s;--rubrel-wide-size:%s}\n", c.Layout.Content, c.Layout.Wide)
}

// writePresets writes one rule per preset value of every feature, for one breakpoint. Only
// responsive features get rules at a breakpoint other than base.
func (c *Config) writePresets(b *strings.Builder, breakpoint string) {
	for _, f := range Features {
		p, ok := presets[f]
		if !ok || breakpoint != Base && !c.IsResponsive(f) {
			continue
		}
		for _, value := range c.presetValues(f) {
			declarations := make([]string, len(p.props))
			for i, prop := range p.props {
				declarations[i] = prop + ":" + cssValue(f, value)
			}
			fmt.Fprintf(b, ".%s%s{%s}\n", PresetClass(f, breakpoint, value), p.suffix, strings.Join(declarations, ";"))
		}
	}
}

// presetValues lists the values a feature offers as presets: its keywords or its scale's tokens.
func (c *Config) presetValues(f Feature) []string {
	r := styleRules[f]
	if r.scale == "" {
		return r.keywords
	}
	scale := c.Tokens.Scale(r.scale)
	values := make([]string, len(scale))
	for i, t := range scale {
		values[i] = t.Name
	}
	return values
}

// writeStyle writes a theme default or block style as rules on a selector, base first, then each
// breakpoint in ascending order inside its media query.
func (c *Config) writeStyle(b *strings.Builder, selector string, style Style) {
	writeRules(b, selector, style, Base)
	for _, bp := range c.Breakpoints {
		var inner strings.Builder
		writeRules(&inner, selector, style, bp.Name)
		if inner.Len() > 0 {
			fmt.Fprintf(b, "@media (min-width:%s){\n%s}\n", bp.MinWidth, inner.String())
		}
	}
}

func writeRules(b *strings.Builder, selector string, style Style, breakpoint string) {
	bySuffix := map[string][]string{}
	var suffixes []string
	for _, f := range Features {
		raw, ok := style[f][breakpoint]
		if !ok {
			continue
		}
		p := presets[f]
		if _, seen := bySuffix[p.suffix]; !seen {
			suffixes = append(suffixes, p.suffix)
		}
		for _, prop := range p.props {
			bySuffix[p.suffix] = append(bySuffix[p.suffix], prop+":"+cssValue(f, raw))
		}
	}
	for _, suffix := range suffixes {
		fmt.Fprintf(b, "%s%s{%s}\n", selector, suffix, strings.Join(bySuffix[suffix], ";"))
	}
}
