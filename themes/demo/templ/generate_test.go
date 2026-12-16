package demotempl

import (
	"flag"
	"os"
	"testing"

	"github.com/rubrel/rubrel/core/render/templengine/propsgen"
)

var generate = flag.Bool("generate", false, "rewrite props_gen.go from the theme's block schemas")

// Not a test: go generate runs it with -generate to write the theme blocks' props from their schemas.
func TestGenerateProps(t *testing.T) {
	if !*generate {
		t.Skip("go generate passes -generate")
	}
	blocks, err := propsgen.FromFS(repo, "themes/demo/blocks")
	if err != nil {
		t.Fatal(err)
	}
	out, err := propsgen.Generate(propsgen.Options{Package: "demotempl", Engine: "templengine.", Source: "themes/demo/blocks"}, blocks)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("props_gen.go", out, 0o644); err != nil { //nolint:gosec // G306: a committed source file
		t.Fatal(err)
	}
}
