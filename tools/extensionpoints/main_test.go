package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/extension"
)

// F-EXT-03: every point of the core is in both files, with its documentation.
func TestTheCatalogHoldsEveryPoint(t *testing.T) {
	dir, points := t.TempDir(), extension.Points()
	if code := run([]string{"-out", dir}, t.Output()); code != 0 {
		t.Fatalf("run() = %d", code)
	}
	text, list := read(t, filepath.Join(dir, "EXTENSION-POINTS.md")), read(t, filepath.Join(dir, "extension-points.json"))
	var decoded struct {
		Points  []extension.Point
		Modules []module
	}
	if err := json.Unmarshal([]byte(list), &decoded); err != nil || len(decoded.Points) != len(points) || len(points) < 5 {
		t.Errorf("%d points in the JSON, want %d (%v)", len(decoded.Points), len(points), err)
	}
	if len(decoded.Modules) == 0 || !strings.Contains(text, "| `media-rights` | ") {
		t.Errorf("the modules of the core are missing: %+v", decoded.Modules)
	}
	for _, p := range points {
		if !strings.Contains(text, "| `"+p.ID+"` | "+p.Doc+" | `"+p.Types[0]+"`") {
			t.Errorf("%s is missing from the document", p.ID)
		}
		if p.Doc == "" {
			t.Errorf("%s has no documentation", p.ID)
		}
	}
	if !strings.Contains(markdown([]extension.Point{{Kind: extension.Listen, ID: "a.b", Doc: "this | that"}}, nil), `this \| that`) {
		t.Error("a bar breaks the table")
	}
	if code := run([]string{"-out", filepath.Join(dir, "missing")}, t.Output()); code != 1 {
		t.Errorf("run() in a folder that does not exist = %d", code)
	}
	if code := run([]string{"-nowhere"}, t.Output()); code != 2 {
		t.Errorf("run() with an unknown flag = %d", code)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path) //nolint:gosec // a file this test wrote
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
