package templengine

import (
	"flag"
	"os"
	"testing"

	"github.com/rubrel/rubrel/core/blocks/schemas"
	"github.com/rubrel/rubrel/core/render/templengine/propsgen"
)

var generate = flag.Bool("generate", false, "rewrite props_gen.go from the core block schemas")

// Not a test: go generate runs it with -generate to write the core blocks' props from their schemas.
func TestGenerateProps(t *testing.T) {
	if !*generate {
		t.Skip("go generate passes -generate")
	}
	source, err := propsgen.FromFS(schemas.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	out, err := propsgen.Generate(propsgen.Options{Package: "templengine", Source: "core/blocks/schemas"}, source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("props_gen.go", out, 0o644); err != nil { //nolint:gosec // G306: a committed source file
		t.Fatal(err)
	}
}
