package styles

import (
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rubrel/rubrel/core/blocks/schemas"
)

// A theme's styles.json is checked when the theme registers (ADR 0043): every problem names the file
// and the JSON Pointer of the offending value.

func registeredBlocks(t *testing.T) map[string]Supports {
	t.Helper()
	blocks := map[string]Supports{}
	if err := ReadBlocks(schemas.FS, ".", blocks); err != nil {
		t.Fatal(err)
	}
	if err := ReadBlocks(os.DirFS("../../themes/demo"), "blocks", blocks); err != nil {
		t.Fatal(err)
	}
	return blocks
}

func loadDemo(t *testing.T) *Config {
	t.Helper()
	c, err := Load(os.DirFS("../../themes/demo"), "styles.json", registeredBlocks(t))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const minimal = `{"version": 1, "layout": {"content": "40rem", "wide": "70rem"},
	"tokens": {"spacing": {"space-4": "1rem", "space-8": "2rem"}, "color": {"ink": "#111"}}`

// parseWith parses the minimal file with extra top-level members appended.
func parseWith(t *testing.T, extra string) (*Config, error) {
	t.Helper()
	doc := minimal + "}"
	if extra != "" {
		doc = minimal + "," + extra + "}"
	}
	return Parse("styles.json", []byte(doc), registeredBlocks(t))
}

func problemsOf(t *testing.T, err error) []Problem {
	t.Helper()
	var config *ConfigError
	if !errors.As(err, &config) {
		t.Fatalf("want a *ConfigError, got %v", err)
	}
	if config.File != "styles.json" {
		t.Errorf("error names %q", config.File)
	}
	return config.Problems
}

func TestTheDemoThemeLoads(t *testing.T) {
	c := loadDemo(t)
	if len(c.Breakpoints) != 2 || c.Breakpoints[0].Name != "md" {
		t.Errorf("breakpoints %v", c.Breakpoints)
	}
	if got := c.Tokens.Spacing[0].Name; got != "space-2" {
		t.Errorf("scales keep the file's order: first spacing token %q", got)
	}
	if c.Tokens.Color[0].Title != "Paper" {
		t.Errorf("token titles are kept: %+v", c.Tokens.Color[0])
	}
	if c.SupportsOf("button").Has("shadow") || !c.SupportsOf("button").Has("border.width") {
		t.Errorf("the theme turns shadow off for buttons and keeps the rest: %v", c.SupportsOf("button").List())
	}
	if !c.SupportsOf("hero").Has("align.full") || c.SupportsOf("unknown") != nil {
		t.Error("theme blocks are registered beside core blocks")
	}
	if !c.IsResponsive("spacing.padding.top") || !c.IsResponsive("typography.fontSize") || c.IsResponsive("color.text") {
		t.Error("responsive features follow the file")
	}
}

func TestMinimalFileGetsTheDefaultBreakpoints(t *testing.T) {
	c, err := parseWith(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Breakpoints) != 2 || c.Breakpoints[1].MinWidth != "64rem" {
		t.Errorf("default breakpoints md 48rem and lg 64rem, got %v", c.Breakpoints)
	}
	if !c.SupportsOf("group").Has("className") {
		t.Error("blocks the file does not mention keep their declared supports")
	}
}

func TestLoadReportsAMissingFile(t *testing.T) {
	if _, err := Load(fstest.MapFS{}, "styles.json", nil); err == nil {
		t.Fatal("a missing file is an error")
	}
}

func TestSchemaErrorsNameTheirPath(t *testing.T) {
	cases := map[string]struct{ extra, path string }{
		"unknown key":        {`"colours": {}`, "/colours"},
		"too many sizes":     {`"breakpoints": [{"name":"a","minWidth":"1rem"},{"name":"b","minWidth":"2rem"},{"name":"d","minWidth":"3rem"},{"name":"e","minWidth":"4rem"},{"name":"f","minWidth":"5rem"}]`, "/breakpoints"},
		"bad width unit":     {`"breakpoints": [{"name":"md","minWidth":"48vw"}]`, "/breakpoints/0/minWidth"},
		"bad block style":    {`"blocks": {"group": {"style": {"spacing": {"padding": {"top": "1rem;color:red"}}}}}`, "/blocks/group/style/spacing/padding/top"},
		"bad variant style":  {`"blocks": {"button": {"styles": [{"name": "x", "title": "X", "style": {"glow": "sm"}}]}}`, "/blocks/button/styles/0/style/glow"},
		"not responsive key": {`"responsive": ["color"]`, "/responsive/0"},
	}
	for name, c := range cases {
		_, err := parseWith(t, c.extra)
		problems := problemsOf(t, err)
		if !hasPath(problems, c.path) {
			t.Errorf("%s: no problem at %s in %v", name, c.path, problems)
		}
	}
}

func hasPath(problems []Problem, path string) bool {
	for _, p := range problems {
		if strings.HasPrefix(p.Path, path) {
			return true
		}
	}
	return false
}

func TestCrossChecksNameTheirPath(t *testing.T) {
	cases := map[string]struct{ extra, path string }{
		"reserved breakpoint": {`"breakpoints": [{"name":"padding","minWidth":"40rem"}]`, "/breakpoints/0/name"},
		"twice":               {`"breakpoints": [{"name":"md","minWidth":"40rem"},{"name":"md","minWidth":"50rem"}]`, "/breakpoints/1/name"},
		"not increasing":      {`"breakpoints": [{"name":"md","minWidth":"800px"},{"name":"lg","minWidth":"48rem"}]`, "/breakpoints/1/minWidth"},
		"unknown block":       {`"blocks": {"carousel": {}}`, "/blocks/carousel"},
		"widened supports":    {`"blocks": {"spacer": {"supports": {"shadow": true}}}`, "/blocks/spacer/supports"},
		"unknown token":       {`"blocks": {"group": {"style": {"spacing": {"padding": {"top": "space-99"}}}}}`, "/blocks/group/style/spacing/padding/top/base"},
		"unsupported feature": {`"blocks": {"spacer": {"style": {"shadow": "sm"}}}`, "/blocks/spacer/style/shadow"},
		"two defaults":        {`"blocks": {"button": {"styles": [{"name":"a","title":"A","default":true},{"name":"b","title":"B","default":true}]}}`, "/blocks/button/styles"},
		"variant twice":       {`"blocks": {"button": {"styles": [{"name":"a","title":"A"},{"name":"a","title":"A"}]}}`, "/blocks/button/styles/1/name"},
		"unknown control":     {`"panels": {"spacing": ["padding", "gutter"]}`, "/panels/spacing/1"},
		"unknown panel":       {`"panels": {"glow": []}`, "/panels/glow"},
		"bad rename name":     {`"renamed": {"tokens": {"Old_Name": "space-4"}}`, "/renamed/tokens/Old_Name"},
		"rename to nothing":   {`"renamed": {"tokens": {"space-10": "space-99"}}`, "/renamed/tokens/space-10"},
		"rename existing":     {`"renamed": {"breakpoints": {"md": "lg"}}`, "/renamed/breakpoints/md"},
		"bad max length":      {`"custom": {"maxLength": "huge"}`, "/custom/maxLength"},
	}
	for name, c := range cases {
		_, err := parseWith(t, c.extra)
		problems := problemsOf(t, err)
		if !hasPath(problems, c.path) {
			t.Errorf("%s: no problem at %s in %v", name, c.path, problems)
		}
	}
}

func TestTokenValuesFollowTheirScaleGrammar(t *testing.T) {
	doc := `{"version": 1, "layout": {"content": "40rem;", "wide": "70rem"},
		"tokens": {"spacing": {"s": "1rem}", "c": "calc(1rem/*2)", "Bad_Name": "1rem"}, "color": {"ink": "black"}, "fontFamily": {"x": "Arial; color: red"},
		"shadow": {"x": "0 1px"}, "lineHeight": {"x": "1.5"}}}`
	_, err := Parse("styles.json", []byte(doc), nil)
	problems := problemsOf(t, err)
	for _, path := range []string{"/layout/content", "/tokens/spacing/s", "/tokens/spacing/c", "/tokens/spacing/Bad_Name", "/tokens/color/ink", "/tokens/fontFamily/x"} {
		if !hasPath(problems, path) {
			t.Errorf("no problem at %s in %v", path, problems)
		}
	}
	if hasPath(problems, "/tokens/shadow") || hasPath(problems, "/tokens/lineHeight") {
		t.Errorf("valid shadow and line height were refused: %v", problems)
	}
	if msg := err.Error(); !strings.Contains(msg, "styles.json: /tokens/spacing/s: ") {
		t.Errorf("message names the file and the path: %s", msg)
	}
}

func TestDuplicateTokensAreRefused(t *testing.T) {
	doc := `{"version": 1, "layout": {"content": "40rem", "wide": "70rem"},
		"tokens": {"spacing": {"s": "1rem", "s": "2rem"}, "color": {"ink": "#000"}}}`
	_, err := Parse("styles.json", []byte(doc), nil)
	if !hasPath(problemsOf(t, err), "/tokens/spacing/s") {
		t.Error("a token declared twice is refused")
	}
}

func TestRenamesToExistingNamesAreAccepted(t *testing.T) {
	c, err := parseWith(t, `"renamed": {"breakpoints": {"desktop": "lg"}, "tokens": {"space-10": "space-8"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if c.Renamed.Tokens["space-10"] != "space-8" {
		t.Error("renames are kept for content migration")
	}
}

func TestConfigErrorOnTheRootPath(t *testing.T) {
	err := &ConfigError{File: "styles.json", Problems: []Problem{{"", "not JSON"}}}
	if err.Error() != "styles.json: /: not JSON" {
		t.Errorf("got %q", err.Error())
	}
	_, perr := Parse("styles.json", []byte("{"), nil)
	if !hasPath(problemsOf(t, perr), "") {
		t.Error("malformed JSON is reported")
	}
}

// FuzzTokenGrammars: a theme value accepted by any scale grammar can never close a rule or open a
// string, a comment or a block, so the generated stylesheet stays well formed.
func FuzzTokenGrammars(f *testing.F) {
	for _, seed := range []string{"1rem", "clamp(1rem, 1rem + 1vw, 2rem)", "\"Bodoni Moda\", serif", "0 1px 2px #0000", "1.5", "#fff", "1rem}", "calc((1rem)"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, in string) {
		for scale, check := range scaleCheck {
			if check(in) == nil && strings.ContainsAny(in, ";{}<>\\'@!") {
				t.Fatalf("%s accepted %q", scale, in)
			}
			if check(in) == nil && strings.Contains(in, "/*") {
				t.Fatalf("%s accepted a comment in %q", scale, in)
			}
		}
	})
}
