package demotempl

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rubrel/rubrel/core/blocks/schemas"
	"github.com/rubrel/rubrel/core/render/golden"
	"github.com/rubrel/rubrel/core/render/templengine"
	"github.com/rubrel/rubrel/core/render/templengine/propsgen"
)

// Spec: ADR-0007, ADR-0038 (cross-rendering tests). The React engine's goldens are the reference: the
// templ engine renders the same corpus and must print the same normalized pages. It needs no Node.

var repo = os.DirFS("../../..")

func TestTemplMatchesTheReactGoldens(t *testing.T) {
	engine, err := templengine.New(Theme())
	if err != nil {
		t.Fatal(err)
	}
	cases, err := golden.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	compared := 0
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			compareToGolden(t, engine, c)
			compared++
		})
	}
	if compared != len(cases) || compared < 60 {
		t.Errorf("%d of %d cases compared", compared, len(cases))
	}
}

func compareToGolden(t *testing.T, engine *templengine.Engine, c golden.Case) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("../../..", golden.File(c.Name)))
	if err != nil {
		t.Fatal(err)
	}
	page, err := engine.Render(t.Context(), c.View)
	if err != nil {
		t.Fatal(err)
	}
	got, err := golden.Canonical(page)
	if err != nil {
		t.Fatal(err)
	}
	if d := golden.Diff(string(want), got); d != "" {
		t.Errorf("templ differs from the React golden:\n%s", d)
	}
}

// The gate on theme blocks: a block with a schema, the core's or the theme's, must be in the corpus,
// or no engine is compared on it. Adding a block to the theme without a case fails here.
func TestEveryBlockIsInTheCorpus(t *testing.T) {
	core, err := propsgen.FromFS(schemas.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	theme, err := propsgen.FromFS(repo, "themes/demo/blocks")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := golden.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, c := range cases {
		if c.View.Entry == nil {
			continue
		}
		docs, err := templengine.Documents(c.View.Entry.Fields)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range docs {
			collect(d, used)
		}
	}
	if len(theme) == 0 {
		t.Fatal("the theme declares no block")
	}
	for _, b := range append(core, theme...) {
		if !used[b.Name] {
			t.Errorf("block %q is in no corpus case: add one to testdata/render/corpus.json and run make generate", b.Name)
		}
	}
}

func collect(n *templengine.Node, used map[string]bool) {
	used[n.Type] = true
	for _, c := range n.Content {
		collect(c, used)
	}
}
