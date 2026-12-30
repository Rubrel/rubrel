// Command viewschema writes the JSON Schema of the view a theme renders (ADR 0038, ADR 0104), from the
// Go types themselves: their JSON tags give the properties, their comments the descriptions. A type it
// does not know stops the generation, so the schema cannot say less than the view.
//
// Usage, from the root of the repository: go run ./tools/viewschema > sdk/typescript/schema/view.schema.json
package main

//go:generate sh -c "cd ../.. && go run ./tools/viewschema > sdk/typescript/schema/view.schema.json"
//go:generate sh -c "go run ../tsclient -types < ../../sdk/typescript/schema/view.schema.json > ../../sdk/typescript/src/view.ts"

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/render"
)

const module = "github.com/rubrel/rubrel/"

func main() {
	if err := run(".", reflect.TypeFor[render.View](), os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "viewschema: %v\n", err)
		os.Exit(1)
	}
}

func run(root string, view reflect.Type, out io.Writer) error {
	b := builder{root: root, defs: map[string]map[string]any{}, types: map[string]reflect.Type{}, comments: map[string]map[string]string{}}
	if _, err := b.schema(view); err != nil {
		return err
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     "urn:rubrel:view",
		"$ref":    "#/$defs/" + view.Name(),
		"$defs":   b.defs,
	})
}

type builder struct {
	root  string
	defs  map[string]map[string]any
	types map[string]reflect.Type
	// comments are those of each package read so far, by "Type" and "Type.Field".
	comments map[string]map[string]string
}

// enums are the types whose values are listed: reflection does not see constants.
var enums = map[reflect.Type][]any{
	reflect.TypeFor[render.Mode](): {render.Public, render.Preview},
}

func (b *builder) schema(t reflect.Type) (map[string]any, error) {
	if values, ok := enums[t]; ok {
		return map[string]any{"type": "string", "enum": values}, nil
	}
	switch t {
	case reflect.TypeFor[time.Time]():
		return map[string]any{"type": "string", "format": "date-time"}, nil
	case reflect.TypeFor[json.RawMessage]():
		// The fields of an entry or of a global: their own schema belongs to the site.
		return map[string]any{"type": "object"}, nil
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}, nil
	case reflect.Bool:
		return map[string]any{"type": "boolean"}, nil
	case reflect.Int:
		return map[string]any{"type": "integer"}, nil
	case reflect.Pointer:
		return b.schema(t.Elem())
	case reflect.Slice:
		return b.of("array", "items", t.Elem())
	case reflect.Map:
		return b.of("object", "additionalProperties", t.Elem())
	case reflect.Struct:
		return map[string]any{"$ref": "#/$defs/" + t.Name()}, b.define(t)
	}
	return nil, fmt.Errorf("unsupported type %s", t)
}

func (b *builder) of(kind, keyword string, elem reflect.Type) (map[string]any, error) {
	inner, err := b.schema(elem)
	return map[string]any{"type": kind, keyword: inner}, err
}

// define adds a struct to the definitions, once.
func (b *builder) define(t reflect.Type) error {
	if known, ok := b.types[t.Name()]; ok {
		if known != t {
			return fmt.Errorf("two types are named %s", t.Name())
		}
		return nil
	}
	b.types[t.Name()] = t
	comments, err := b.commentsOf(t.PkgPath())
	if err != nil {
		return err
	}
	properties, required := map[string]any{}, []string{}
	for i := range t.NumField() {
		field := t.Field(i)
		name, options, tagged := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			return fmt.Errorf("%s.%s has no JSON name", t.Name(), field.Name)
		}
		s, err := b.schema(field.Type)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", t.Name(), field.Name, err)
		}
		describe(s, comments[t.Name()+"."+field.Name])
		properties[name] = s
		if !tagged || options != "omitempty" {
			required = append(required, name)
		}
	}
	def := map[string]any{"type": "object", "properties": properties, "required": required}
	describe(def, comments[t.Name()])
	b.defs[t.Name()] = def
	return nil
}

func describe(schema map[string]any, comment string) {
	if comment != "" {
		schema["description"] = comment
	}
}

// commentsOf reads the comments of the types of one of our packages.
func (b *builder) commentsOf(pkg string) (map[string]string, error) {
	if found, ok := b.comments[pkg]; ok {
		return found, nil
	}
	files, err := filepath.Glob(filepath.Join(b.root, strings.TrimPrefix(pkg, module), "*.go"))
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("no source for %s: run from the root of the repository", pkg)
	}
	out := map[string]string{}
	for _, name := range files {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range file.Decls {
			if g, ok := d.(*ast.GenDecl); ok {
				typeComments(out, g)
			}
		}
	}
	b.comments[pkg] = out
	return out, nil
}

func typeComments(out map[string]string, g *ast.GenDecl) {
	for _, spec := range g.Specs {
		t, ok := spec.(*ast.TypeSpec)
		if !ok {
			continue
		}
		s, ok := t.Type.(*ast.StructType)
		if !ok {
			continue
		}
		out[t.Name.Name] = words(g.Doc)
		for _, field := range s.Fields.List {
			for _, name := range field.Names {
				out[t.Name.Name+"."+name.Name] = words(field.Doc)
			}
		}
	}
}

func words(c *ast.CommentGroup) string { return strings.Join(strings.Fields(c.Text()), " ") }
