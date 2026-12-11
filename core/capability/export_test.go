package capability

import (
	"bytes"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/")

// golden compares v, as indented JSON, with testdata/name; -update rewrites the file.
func golden(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is out of date (go test ./core/capability -update):\n%s", path, got)
	}
}

// ADR 0020 and F-IA-03: the MCP tools/list entries generated from the registry.
func TestMCPToolsGolden(t *testing.T) {
	tools := fixtureRegistry(t).MCPTools()
	golden(t, "mcp_tools.json", tools)
	if p := tools[1].Permission.String(); p != "entries:articles.create" {
		t.Errorf("tools[1].Permission = %s, want entries:articles.create", p)
	}
}

// F-RECH-01: the ⌘K palette entries generated from the registry.
func TestPaletteEntriesGolden(t *testing.T) {
	golden(t, "palette.json", fixtureRegistry(t).PaletteEntries())
}
