package golden

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rubrel/rubrel/core/render"
)

// Spec: ADR-0007, ADR-0038 (cross-rendering tests). The normalizer is what makes two engines'
// output comparable, so each of its rules has a case here.

var repo = os.DirFS("../../..")

func TestNormalizeRules(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"comments are dropped and text joins":  {`<p>a<!-- -->b<!-- c --></p>`, "<p>\n  \"ab\"\n</p>\n"},
		"attributes and classes are sorted":    {`<a href="/x" class="b a" id="i">t</a>`, "<a class=\"a b\" href=\"/x\" id=\"i\">\n  \"t\"\n</a>\n"},
		"a boolean attribute is its bare name": {`<input hidden="" disabled>`, "<input disabled hidden>\n"},
		"void elements have no closing slash":  {`<p>a<br/>b</p><hr />`, "<p>\n  \"a\"\n  <br>\n  \"b\"\n</p>\n<hr>\n"},
		"whitespace between elements goes":     {"<ul>\n  <li>a</li>\n  <li>b</li>\n</ul>", "<ul>\n  <li>\n    \"a\"\n  </li>\n  <li>\n    \"b\"\n  </li>\n</ul>\n"},
		"whitespace in text collapses":         {"<p>a  \n b</p>", "<p>\n  \"a b\"\n</p>\n"},
		"pre keeps its whitespace":             {"<pre><code>a  b\n c</code></pre>", "<pre>\n  <code>\n    \"a  b\\n c\"\n  </code>\n</pre>\n"},
		"entities are decoded and re-encoded":  {`<p>&#60;b&gt; &amp; &quot;q&quot; &lt;</p>`, "<p>\n  \"&lt;b&gt; &amp; \\\"q\\\" &lt;\"\n</p>\n"},
		"attribute entities are canonical":     {`<a title='a &amp; "b"' href=x>t</a>`, "<a href=\"x\" title=\"a &amp; &quot;b&quot;\">\n  \"t\"\n</a>\n"},
	}
	for name, c := range cases {
		got, err := Normalize([]byte(c.in))
		if err != nil || got != c.want {
			t.Errorf("%s:\n got %q\nwant %q (%v)", name, got, c.want, err)
		}
	}
}

func TestEquivalentSpellingsNormalizeAlike(t *testing.T) {
	a := `<div class="x  y"><input disabled hidden><p>A&amp;B<!-- -->C</p></div>`
	b := `<div class="y x"><input hidden="" disabled=""/><p>A&amp;B<!-- -->C</p></div>`
	na, _ := Normalize([]byte(a))
	nb, _ := Normalize([]byte(b))
	if d := Diff(na, nb); d != "" {
		t.Errorf("only the spelling differs:\n%s", d)
	}
}

func TestDiffShowsTheDifference(t *testing.T) {
	want, _ := Normalize([]byte(`<p>one</p><p>two</p><p>three</p>`))
	got, _ := Normalize([]byte(`<p>one</p><p>2</p><p>three</p><p>four</p>`))
	d := Diff(want, got)
	for _, line := range []string{"-   \"two\"", "+   \"2\"", "+ <p>", "+   \"four\"", "--- golden (React)"} {
		if !strings.Contains(d, line) {
			t.Errorf("diff misses %q:\n%s", line, d)
		}
	}
	if Diff(want, want) != "" {
		t.Error("equal documents have no diff")
	}
	long := strings.Repeat("<p>same</p>", 30)
	nl, _ := Normalize([]byte(long))
	nm, _ := Normalize([]byte(long + "<p>new</p>"))
	if d := Diff(nl, nm); !strings.Contains(d, "...") || strings.Count(d, "\n") > 20 {
		t.Errorf("a long common part is cut:\n%s", d)
	}
}

func TestCanonicalPage(t *testing.T) {
	page := render.Page{Head: render.Head{Title: "T", Meta: []render.Meta{{Name: "description", Content: "D"}}}, Body: []byte("<p>x</p>")}
	got, err := Canonical(page)
	if err != nil || got != "status: 200\ntitle: T\nmeta: description=D\n---\n<p>\n  \"x\"\n</p>\n" {
		t.Errorf("%q %v", got, err)
	}
	page.Status = 404
	if got, _ := Canonical(page); !strings.HasPrefix(got, "status: 404\n") {
		t.Errorf("status: %q", got)
	}
}

func TestCorpusIsWellFormed(t *testing.T) {
	cases, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) < 60 {
		t.Errorf("the corpus has %d cases", len(cases))
	}
	templates := map[string]bool{}
	for _, c := range cases {
		templates[c.View.Template] = true
		if c.View.Theme.Name != "demo" || (c.View.Template == "entry" || c.View.Template == "term") != (c.View.Entry != nil) {
			t.Errorf("%s: %+v", c.Name, c.View)
		}
	}
	for _, want := range []string{"home", "404", "entry", "term"} {
		if !templates[want] {
			t.Errorf("no case for the %s template", want)
		}
	}
}

func TestEveryCaseHasItsGoldenAndNothingElse(t *testing.T) {
	cases, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, c := range cases {
		f := File(c.Name)
		if want[f] {
			t.Errorf("two cases share the file %s", f)
		}
		want[f] = true
		if _, err := os.Stat(filepath.Join("../../..", f)); err != nil {
			t.Errorf("%s: no golden (run make generate): %v", c.Name, err)
		}
	}
	files, _ := filepath.Glob(filepath.Join("../../..", GoldenDir, "*.txt"))
	for _, f := range files {
		rel, _ := filepath.Rel("../../..", f)
		if !want[filepath.ToSlash(rel)] {
			t.Errorf("%s belongs to no case", rel)
		}
	}
}

// Spec: ADR-0042 (milestone 11). The corpus holds stored documents; Load resolves their styles with
// the code the view builder runs, so every engine is compared on the same classes, ids and rules.
func TestTheCorpusIsResolvedByTheViewBuilderCode(t *testing.T) {
	cases, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Case{}
	for _, c := range cases {
		byName[c.Name] = c
		if c.View.Styles == nil || !strings.HasPrefix(c.View.Styles.Stylesheet, "/_rubrel/theme/styles.") {
			t.Errorf("%s: the stylesheet is on every page: %+v", c.Name, c.View.Styles)
		}
	}
	if got := byName["styled: custom values the theme allows"].View.Styles.Custom; len(got) != 3 {
		t.Errorf("three distinct custom values, each rule once: %v", got)
	}
	if got := byName["styled: custom values the theme does not allow render nothing"].View.Styles.Custom; len(got) != 0 {
		t.Errorf("a custom value the theme refuses has no rule: %v", got)
	}
	expectInFields(t, byName)
	expectNoSpoofing(t, byName)
}

func expectInFields(t *testing.T, byName map[string]Case) {
	t.Helper()
	for name, want := range map[string][]string{
		"styled: a section with responsive presets, alignment and an anchor": {"rubrel-md-padding-top-space-8", "rubrel-lg-padding-top-space-9", "rubrel-align-wide", `"id":"offer"`, "promo"},
		"styled: text blocks carry their presets":                            {"rubrel-margin-top-space-4", "rubrel-lg-font-size-xl", "pull", "quote"},
		"styled: block styles and theme blocks":                              {"rubrel-style-ink", "rubrel-style-outline", "rubrel-width-50"},
	} {
		fields := string(byName[name].View.Entry.Fields)
		for _, s := range want {
			if !strings.Contains(fields, s) {
				t.Errorf("%s: no %q in %s", name, s, fields)
			}
		}
	}
}

func expectNoSpoofing(t *testing.T, byName map[string]Case) {
	t.Helper()
	spoof := string(byName["styled: stored classes and ids never reach an engine, and an anchor is unique"].View.Entry.Fields)
	if !strings.Contains(spoof, `"classes":["ok"]`) {
		t.Errorf("a bad class name, the reserved prefix and a repeat are dropped: %s", spoof)
	}
	for _, forbidden := range []string{"evil", "spoofed", "deadbeef"} {
		if strings.Contains(spoof, forbidden) {
			t.Errorf("%q came through: %s", forbidden, spoof)
		}
	}
	if strings.Count(spoof, `"id":"same"`) != 1 {
		t.Errorf("an anchor is unique in the entry: %s", spoof)
	}
}

func TestLoadRefusesAThemeThatDoesNotLoad(t *testing.T) {
	if err := resolveStyles(fstest.MapFS{}, nil); err == nil {
		t.Error("a repository without the demo theme has no corpus")
	}
}

// copyRepo is the files Load reads, in memory, so a test can break one.
func copyRepo(t *testing.T) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for _, name := range []string{CorpusPath, MarkdownPath, "themes/demo/theme.json", "themes/demo/styles.json"} {
		raw, err := fs.ReadFile(repo, name)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = &fstest.MapFile{Data: raw}
	}
	_ = fs.WalkDir(repo, "themes/demo/blocks", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			raw, _ := fs.ReadFile(repo, p)
			out[p] = &fstest.MapFile{Data: raw}
		}
		return nil
	})
	return out
}

func TestLoadNamesWhatIsBroken(t *testing.T) {
	if _, err := Load(copyRepo(t)); err != nil {
		t.Fatalf("the copy loads: %v", err)
	}
	for name, edit := range map[string]func(fstest.MapFS){
		"no corpus":       func(m fstest.MapFS) { delete(m, CorpusPath) },
		"no markdown":     func(m fstest.MapFS) { delete(m, MarkdownPath) },
		"no manifest":     func(m fstest.MapFS) { delete(m, "themes/demo/theme.json") },
		"bad styles file": func(m fstest.MapFS) { m["themes/demo/styles.json"] = &fstest.MapFile{Data: []byte(`{"version": 9}`)} },
		"bad corpus":      func(m fstest.MapFS) { m[CorpusPath] = &fstest.MapFile{Data: []byte(`{"cases": [{"nope": 1}]}`)} },
	} {
		m := copyRepo(t)
		edit(m)
		if _, err := Load(m); err == nil {
			t.Errorf("%s: Load() = nil, want an error", name)
		}
	}
}
