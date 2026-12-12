package markdown

import (
	"bytes"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"testing"

	"github.com/rubrel/rubrel/core/blocks"
)

// Spec: ADR-0022, ADR-0038. The corpus is shared with the editor's export (admin/src/render): both
// sides read the same file, so a drift on either side fails its own test.
var update = flag.Bool("update", false, "rewrite the Go output in testdata/markdown/corpus.json")

const corpusPath = "testdata/markdown/corpus.json"

type corpusCase struct {
	Name     string          `json:"name"`
	Doc      json.RawMessage `json:"doc"`
	Markdown string          `json:"markdown"`
	// TypeScript is the editor's output where it differs, and Why says why Go's is kept.
	TypeScript *string `json:"typescript,omitempty"`
	Why        string  `json:"why,omitempty"`
}

var repo = os.DirFS("../../..")

func demoWriter(t testing.TB) Writer {
	t.Helper()
	reg, err := blocks.Core()
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Add(repo, "themes/demo/blocks"); err != nil {
		t.Fatal(err)
	}
	return Writer{Blocks: reg}
}

func TestCorpus(t *testing.T) {
	raw, err := fs.ReadFile(repo, corpusPath)
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []corpusCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	w := demoWriter(t)
	for i, c := range corpus.Cases {
		var doc Node
		if err := json.Unmarshal(c.Doc, &doc); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		got := w.Document(doc)
		if *update {
			corpus.Cases[i].Markdown = got
			continue
		}
		if got != c.Markdown {
			t.Errorf("%s:\ngot  %q\nwant %q", c.Name, got, c.Markdown)
		}
		if (c.TypeScript != nil) != (c.Why != "") {
			t.Errorf("%s: a TypeScript output that differs needs a reason, and only then", c.Name)
		}
	}
	if *update {
		writeCorpus(t, corpus)
	}
}

func writeCorpus(t *testing.T, corpus any) {
	t.Helper()
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(corpus); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("../../../"+corpusPath, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}
