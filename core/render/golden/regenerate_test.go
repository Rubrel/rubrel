package golden

import (
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/react"
)

// Not a test: go generate runs it with -regenerate to write the goldens from the React engine, the
// reference (ADR 0038). Without the flag it does nothing.
var regenerate = flag.Bool("regenerate", false, "rewrite the goldens from the React engine")

func TestRegenerate(t *testing.T) {
	if !*regenerate {
		t.Skip("go generate passes -regenerate")
	}
	cases, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	node, err := react.FindNode(os.Getenv("RUBREL_NODE"))
	if err != nil {
		t.Fatal(err)
	}
	engine, err := react.Start(t.Context(), react.Config{
		Node: node, Bundle: "../../../themes/demo/server/renderer.cjs", Theme: render.ThemeRef{Name: "demo", Version: "0.1.0"},
		Processes: 1, Deadline: 5 * time.Second, Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("%v (build the bundle with make theme-server)", err)
	}
	defer func() { _ = engine.Close() }()
	want := map[string]bool{}
	for _, c := range cases {
		page, err := engine.Render(t.Context(), c.View)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		text, err := Canonical(page)
		if err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		file := filepath.Join("../../..", File(c.Name))
		want[file] = true
		writeGolden(t, file, text)
	}
	old, _ := filepath.Glob(filepath.Join("../../..", GoldenDir, "*.txt"))
	for _, f := range old {
		if !want[f] { // a golden whose case is gone: the directory is exactly the corpus
			if err := os.Remove(f); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func writeGolden(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil { //nolint:gosec // G306: a committed text file, read by everyone
		t.Fatal(err)
	}
}
