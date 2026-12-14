package styles

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/validation"
)

var (
	//go:embed theme-styles.schema.json
	themeStylesSchema []byte
	//go:embed block-style.schema.json
	blockStyleSchema []byte

	// The schemas are part of the binary: a schema that does not compile is a build error, caught by
	// every test of this package.
	themeSchema = mustCompile(themeStylesSchema)
	styleSchema = mustCompile(blockStyleSchema)
)

func mustCompile(raw []byte) *validation.Schema {
	schema, err := validation.Compile(raw)
	if err != nil {
		panic(err)
	}
	return schema
}

// ThemeStylesSchema and BlockStyleSchema return the JSON Schemas of this package, for the editor,
// OpenAPI and MCP descriptions.
func ThemeStylesSchema() []byte { return bytes.Clone(themeStylesSchema) }

// BlockStyleSchema returns urn:rubrel:schema:block-style.
func BlockStyleSchema() []byte { return bytes.Clone(blockStyleSchema) }

// ConfigError lists every problem of a styles.json file, each with its JSON Pointer, so that a
// theme author can fix them all at once.
type ConfigError struct {
	File     string
	Problems []Problem
}

func (e *ConfigError) Error() string {
	lines := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		lines[i] = fmt.Sprintf("%s: %s: %s", e.File, pathOrRoot(p.Path), p.Message)
	}
	return strings.Join(lines, "\n")
}

func pathOrRoot(path string) string {
	if path == "" {
		return "/"
	}
	return path
}

// Load reads and checks a theme's style file. blocks gives the supports declared by every registered
// block schema (see BlockSupports). Any problem returns a *ConfigError naming the file and the path:
// a theme with an invalid style file must not start.
func Load(fsys fs.FS, name string, blocks map[string]Supports) (*Config, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("theme styles: %w", err)
	}
	return Parse(name, raw, blocks)
}

// Parse checks the content of a style file; name is used in error messages only.
func Parse(name string, raw []byte, blocks map[string]Supports) (*Config, error) {
	if problems := schemaProblems("", themeSchema.Validate(raw)); len(problems) > 0 {
		return nil, &ConfigError{File: name, Problems: problems}
	}
	if problems := blockStyleShapes(raw, styleSchema); len(problems) > 0 {
		return nil, &ConfigError{File: name, Problems: problems}
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		// Unreachable for a file the schema accepted; kept so a future schema change cannot panic.
		return nil, &ConfigError{File: name, Problems: []Problem{{"", err.Error()}}}
	}
	if c.Breakpoints == nil {
		c.Breakpoints = slices.Clone(DefaultBreakpoints)
	}
	var problems []Problem
	problems = append(problems, c.checkBreakpoints()...)
	problems = append(problems, c.checkTokens()...)
	problems = append(problems, c.checkPanels()...)
	problems = append(problems, c.checkBlocks(blocks)...)
	problems = append(problems, c.checkRenames()...)
	if len(problems) > 0 {
		return nil, &ConfigError{File: name, Problems: problems}
	}
	return &c, nil
}

func schemaProblems(prefix string, err error) []Problem {
	if err == nil {
		return nil
	}
	var invalid *validation.Error
	if !errors.As(err, &invalid) {
		return []Problem{{prefix, err.Error()}}
	}
	problems := make([]Problem, len(invalid.Fields))
	for i, f := range invalid.Fields {
		problems[i] = Problem{prefix + f.Path, f.Message}
	}
	return problems
}

// blockStyleShapes validates every style object of the file against urn:rubrel:schema:block-style.
func blockStyleShapes(raw []byte, schema *validation.Schema) []Problem {
	var doc struct {
		Blocks map[string]struct {
			Style  json.RawMessage `json:"style"`
			Styles []struct {
				Style json.RawMessage `json:"style"`
			} `json:"styles"`
		} `json:"blocks"`
	}
	_ = json.Unmarshal(raw, &doc) // the file passed the theme schema, so these members decode
	var problems []Problem
	for _, name := range sortedKeys(doc.Blocks) {
		block := doc.Blocks[name]
		if block.Style != nil {
			problems = append(problems, schemaProblems("/blocks/"+name+"/style", schema.Validate(block.Style))...)
		}
		for i, v := range block.Styles {
			if v.Style != nil {
				prefix := fmt.Sprintf("/blocks/%s/styles/%d/style", name, i)
				problems = append(problems, schemaProblems(prefix, schema.Validate(v.Style))...)
			}
		}
	}
	return problems
}

// reservedNames cannot name a breakpoint: they are segments of generated class names
// ("rubrel-md-padding-top-space-4") or of the admin's own classes.
var reservedNames = []string{
	Base, "block", "c", "style", "align", "padding", "margin", "gap", "min", "width", "font", "line",
	"case", "color", "bg", "link", "border", "radius", "shadow", "editor", "canvas", "page",
}

func (c *Config) checkBreakpoints() []Problem {
	var problems []Problem
	previous := -1.0
	seen := map[string]bool{}
	for i, b := range c.Breakpoints {
		path := fmt.Sprintf("/breakpoints/%d", i)
		switch {
		case slices.Contains(reservedNames, b.Name):
			problems = append(problems, Problem{path + "/name", fmt.Sprintf("%q is reserved", b.Name)})
		case seen[b.Name]:
			problems = append(problems, Problem{path + "/name", fmt.Sprintf("%q is declared twice", b.Name)})
		}
		seen[b.Name] = true
		width, _ := ParseValue(b.MinWidth)
		px, _ := width.Pixels()
		if px <= previous {
			problems = append(problems, Problem{path + "/minWidth", "breakpoints must have strictly increasing minimum widths"})
		}
		previous = px
	}
	return problems
}

func (c *Config) checkTokens() []Problem {
	var problems []Problem
	for _, s := range c.Tokens.scales() {
		seen := map[string]bool{}
		for _, t := range *s.scale {
			path := "/tokens/" + s.key + "/" + t.Name
			// Names are checked here rather than with propertyNames, whose errors do not point at the name.
			if !namePattern.MatchString(t.Name) {
				problems = append(problems, Problem{path, fmt.Sprintf("%q is not a token name (lowercase letters, digits and hyphens)", t.Name)})
			}
			if seen[t.Name] {
				problems = append(problems, Problem{path, "declared twice"})
			}
			seen[t.Name] = true
			if err := scaleCheck[s.key](t.Value); err != nil {
				problems = append(problems, Problem{path, err.Error()})
			}
		}
	}
	return append(problems, c.checkLayout()...)
}

// checkLayout checks the layout widths and the custom length limit.
func (c *Config) checkLayout() []Problem {
	var problems []Problem
	for _, l := range []struct{ path, value string }{{"/layout/content", c.Layout.Content}, {"/layout/wide", c.Layout.Wide}} {
		if err := checkLength(l.value); err != nil {
			problems = append(problems, Problem{l.path, err.Error()})
		}
	}
	if c.Custom.MaxLength != "" {
		if v, err := ParseValue(c.Custom.MaxLength); err != nil || v.Kind != Length {
			problems = append(problems, Problem{"/custom/maxLength", "must be a length such as 120rem"})
		}
	}
	return problems
}

// panelNames are the inspector panels whose default controls a theme may choose.
var panelNames = []string{"spacing", "dimensions", "typography", "color", "border"}

func (c *Config) checkPanels() []Problem {
	var problems []Problem
	for _, panel := range sortedKeys(c.Panels) {
		if !slices.Contains(panelNames, panel) {
			problems = append(problems, Problem{"/panels/" + panel, fmt.Sprintf("unknown panel %q", panel)})
			continue
		}
		for i, control := range c.Panels[panel] {
			if _, ok := groups[join(panel, control)]; !ok {
				problems = append(problems, Problem{fmt.Sprintf("/panels/%s/%d", panel, i), fmt.Sprintf("unknown control %q", control)})
			}
		}
	}
	return problems
}

func (c *Config) checkBlocks(blocks map[string]Supports) []Problem {
	c.supports = map[string]Supports{}
	for name, s := range blocks {
		c.supports[name] = s
	}
	var problems []Problem
	for _, name := range sortedKeys(c.Blocks) {
		path := "/blocks/" + name
		block := c.Blocks[name]
		declared, ok := blocks[name]
		if !ok {
			problems = append(problems, Problem{path, fmt.Sprintf("no registered block is named %q", name)})
			continue
		}
		narrowed, err := declared.Narrow(block.Supports)
		if err != nil {
			problems = append(problems, Problem{path + "/supports", err.Error()})
			continue
		}
		c.supports[name] = narrowed
		problems = append(problems, c.checkStyle(name, path+"/style", block.Style)...)
		problems = append(problems, c.checkVariants(name, path+"/styles", block.Styles)...)
	}
	return problems
}

func (c *Config) checkStyle(block, path string, style *Style) []Problem {
	if style == nil {
		return nil
	}
	var problems []Problem
	for _, p := range c.Check(block, *style, FromTheme) {
		problems = append(problems, Problem{path + p.Path, p.Message})
	}
	return problems
}

func (c *Config) checkVariants(block, path string, variants []Variant) []Problem {
	var problems []Problem
	seen, defaults := map[string]bool{}, 0
	for i, v := range variants {
		at := fmt.Sprintf("%s/%d", path, i)
		if seen[v.Name] {
			problems = append(problems, Problem{at + "/name", fmt.Sprintf("%q is declared twice", v.Name)})
		}
		seen[v.Name] = true
		if v.Default {
			defaults++
		}
		problems = append(problems, c.checkStyle(block, at+"/style", v.Style)...)
	}
	if defaults > 1 {
		problems = append(problems, Problem{path, "at most one block style is the default"})
	}
	return problems
}

func (c *Config) checkRenames() []Problem {
	var problems []Problem
	exists := func(name string) bool { _, ok := c.Breakpoint(name); return ok || name == Base }
	problems = append(problems, checkRenameMap("/renamed/breakpoints", c.Renamed.Breakpoints, exists)...)
	problems = append(problems, checkRenameMap("/renamed/tokens", c.Renamed.Tokens, c.hasToken)...)
	return problems
}

func checkRenameMap(path string, renames map[string]string, exists func(string) bool) []Problem {
	var problems []Problem
	for _, old := range sortedKeys(renames) {
		target := renames[old]
		switch {
		case !namePattern.MatchString(old) || !namePattern.MatchString(target):
			problems = append(problems, Problem{path + "/" + old, "renames map names to names (lowercase letters, digits and hyphens)"})
		case exists(old):
			problems = append(problems, Problem{path + "/" + old, fmt.Sprintf("%q still exists; only removed names can be renamed", old)})
		case !exists(target):
			problems = append(problems, Problem{path + "/" + old, fmt.Sprintf("%q does not exist", target)})
		}
	}
	return problems
}

func (c *Config) hasToken(name string) bool {
	for _, s := range c.Tokens.scales() {
		if s.scale.Has(name) {
			return true
		}
	}
	return false
}
