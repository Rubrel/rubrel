package demotempl

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/rubrel/rubrel/core/render/golden"
	"github.com/rubrel/rubrel/core/render/templengine"
)

// Spec: ADR-0007, ADR-0038 (cross-rendering tests). The React engine's goldens are the reference: the
// templ engine renders the same corpus and must print the same normalized pages. It needs no Node.

var repo = os.DirFS("../../..")

// hasThemeBlock reports a view that uses a block of the theme itself, which the next milestone adds.
func hasThemeBlock(raw []byte) bool { return bytes.Contains(raw, []byte(`"type":"hero"`)) }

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
			if v := c.View.Entry; v != nil && hasThemeBlock(bytes.ReplaceAll(v.Fields, []byte(" "), nil)) {
				t.Skip("theme blocks: next milestone")
			}
			compareToGolden(t, engine, c)
			compared++
		})
	}
	if compared < 40 {
		t.Errorf("only %d cases compared", compared)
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
