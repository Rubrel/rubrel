// Package propsgen writes Go types for block props from the blocks' JSON Schemas (ADR 0007, plan
// section 5): code generation, not reflection. A block "hero" gets HeroProps, a decoder that gives a
// missing prop its default, and the data attributes a block without a component renders.
//
// Every prop is a string, a boolean, an integer or a number with a default: the default is what an
// engine shows for a prop that is absent, so every engine shows the same. Rich text (a $ref to
// urn:rubrel:schema:inline-rich, ADR 0040) needs none: absent, it is empty.
package propsgen

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"text/template"
	"unicode"
)

// Block is one block type read from its schema.
type Block struct {
	Name  string
	Title string
	Props []Prop
}

// Prop is one property, in schema order.
type Prop struct {
	Key     string // the JSON key: "ctaUrl"
	Field   string // the Go field: "CtaURL"
	Type    string // string, bool, int, float64, rich
	Default string // a Go literal
}

const richSchema = "urn:rubrel:schema:inline-rich"

// Parse reads a block schema.
func Parse(raw []byte) (Block, error) {
	var s struct {
		Title      string          `json:"title"`
		Properties json.RawMessage `json:"properties"`
		Rubrel     struct {
			Name string `json:"name"`
		} `json:"x-rubrel"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return Block{}, err
	}
	if s.Rubrel.Name == "" {
		return Block{}, errors.New("the schema has no x-rubrel.name")
	}
	b := Block{Name: s.Rubrel.Name, Title: s.Title}
	keys, err := orderedKeys(s.Properties)
	if err != nil {
		return Block{}, fmt.Errorf("block %s: %w", b.Name, err)
	}
	var props map[string]json.RawMessage
	if len(s.Properties) > 0 {
		if err := json.Unmarshal(s.Properties, &props); err != nil {
			return Block{}, err
		}
	}
	for _, key := range keys {
		p, err := parseProp(key, props[key])
		if err != nil {
			return Block{}, fmt.Errorf("block %s: property %s: %w", b.Name, key, err)
		}
		b.Props = append(b.Props, p)
	}
	return b, nil
}

func parseProp(key string, raw json.RawMessage) (Prop, error) {
	var s struct {
		Type    string          `json:"type"`
		Default json.RawMessage `json:"default"`
		Ref     string          `json:"$ref"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return Prop{}, err
	}
	p := Prop{Key: key, Field: fieldName(key)}
	if s.Ref == richSchema {
		p.Type = "rich"
		return p, nil
	}
	switch s.Type {
	case "string":
		p.Type = "string"
	case "boolean":
		p.Type = "bool"
	case "integer":
		p.Type = "int"
	case "number":
		p.Type = "float64"
	default:
		return Prop{}, fmt.Errorf("type %q is not a string, boolean, integer or number", s.Type)
	}
	if len(s.Default) == 0 || string(s.Default) == "null" {
		return Prop{}, errors.New("it needs a default, so that every engine renders a missing value the same way")
	}
	lit, err := literal(p.Type, s.Default)
	if err != nil {
		return Prop{}, err
	}
	p.Default = lit
	return p, nil
}

// literal writes a JSON default as a Go literal of the prop's type.
func literal(goType string, raw json.RawMessage) (string, error) {
	switch goType {
	case "string":
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			return "", fmt.Errorf("the default is not a string: %w", err)
		}
		return strconv.Quote(v), nil
	case "bool":
		var v bool
		if err := json.Unmarshal(raw, &v); err != nil {
			return "", fmt.Errorf("the default is not a boolean: %w", err)
		}
		return strconv.FormatBool(v), nil
	case "int":
		var v int
		if err := json.Unmarshal(raw, &v); err != nil {
			return "", fmt.Errorf("the default is not an integer: %w", err)
		}
		return strconv.Itoa(v), nil
	default:
		var v float64
		if err := json.Unmarshal(raw, &v); err != nil {
			return "", fmt.Errorf("the default is not a number: %w", err)
		}
		return strconv.FormatFloat(v, 'g', -1, 64), nil
	}
}

// orderedKeys returns an object's keys in the order the file has them: the order a block's data
// attributes are written in, and the order the editor shows the props.
func orderedKeys(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("properties is not an object")
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		keys = append(keys, tok.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

var initialisms = map[string]string{"url": "URL", "id": "ID", "uri": "URI", "html": "HTML", "css": "CSS", "api": "API"}

// fieldName turns a camelCase key into an exported Go name: "ctaUrl" becomes "CtaURL".
func fieldName(key string) string {
	var words []string
	start := 0
	runes := []rune(key)
	for i := 1; i < len(runes); i++ {
		if unicode.IsUpper(runes[i]) {
			words = append(words, string(runes[start:i]))
			start = i
		}
	}
	words = append(words, string(runes[start:]))
	var b strings.Builder
	for _, w := range words {
		if up, ok := initialisms[strings.ToLower(w)]; ok {
			b.WriteString(up)
			continue
		}
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

// typeName is the Go name of a block: "hero" becomes "Hero", "image-grid" becomes "ImageGrid".
func typeName(block string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(block, func(r rune) bool { return r == '-' || r == '_' || r == ' ' }) {
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

// kebab turns a camelCase key into a data attribute suffix: "fullWidth" becomes "full-width".
func kebab(key string) string {
	var b strings.Builder
	for _, r := range key {
		if unicode.IsUpper(r) {
			b.WriteByte('-')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Options say where the code goes.
type Options struct {
	// Package is the name of the package the code is written in.
	Package string
	// Engine is how that package refers to the templengine package: "" inside it, "templengine."
	// elsewhere.
	Engine string
	// Source is a line for the header: where the schemas came from.
	Source string
}

var tmpl = template.Must(template.New("props").Funcs(template.FuncMap{
	"type": typeName, "kebab": kebab, "quote": strconv.Quote,
}).Parse(`// Code generated by propsgen from {{.Options.Source}}; DO NOT EDIT.

package {{.Options.Package}}

import (
	"strconv"

	"github.com/a-h/templ"
{{if .Options.Engine}}
	"github.com/rubrel/rubrel/core/render/templengine"
{{end}})

var _ = strconv.Itoa
{{range .Blocks}}{{$t := type .Name}}
// {{$t}}Props are the props of the {{quote .Name}} block, with their defaults filled in.
type {{$t}}Props struct {
{{- range .Props}}
	{{.Field}} {{if eq .Type "rich"}}{{$.Options.Engine}}Rich{{else}}{{.Type}}{{end}} // {{.Key}}
{{- end}}
}

// Decode{{$t}}Props reads a {{quote .Name}} block's attrs: a prop that is missing, null or of the wrong
// type has its default.
func Decode{{$t}}Props(attrs map[string]any) {{$t}}Props {
	return {{$t}}Props{
{{- range .Props}}
{{- if eq .Type "rich"}}
		{{.Field}}: {{$.Options.Engine}}DecodeRich(attrs, {{quote .Key}}),
{{- else}}
		{{.Field}}: {{$.Options.Engine}}Decode{{if eq .Type "string"}}String{{else if eq .Type "bool"}}Bool{{else if eq .Type "int"}}Int{{else}}Float{{end}}(attrs, {{quote .Key}}, {{.Default}}),
{{- end}}
{{- end}}
	}
}

// Attributes are the data attributes a block without a component renders: rich text is content, so it
// has none.
func (p {{$t}}Props) Attributes() templ.Attributes {
	return templ.Attributes{
{{- range .Props}}{{if ne .Type "rich"}}
		"data-{{kebab .Key}}": {{if eq .Type "string"}}p.{{.Field}}{{else if eq .Type "bool"}}strconv.FormatBool(p.{{.Field}}){{else if eq .Type "int"}}strconv.Itoa(p.{{.Field}}){{else}}strconv.FormatFloat(p.{{.Field}}, 'f', -1, 64){{end}},
{{- end}}{{end}}
	}
}

// {{$t}}Block is the block as an engine registers it: rendered as a generic element unless the
// theme gives it a component.
var {{$t}}Block = {{$.Options.Engine}}Block{Name: {{quote .Name}}, Title: {{quote .Title}}, Render: func(in {{$.Options.Engine}}Input) templ.Component {
	return {{$.Options.Engine}}Generic({{quote .Name}}, {{quote .Title}}, Decode{{$t}}Props(in.Attrs).Attributes(), in.Style, in.Children)
}}
{{end}}`))

// Generate writes the Go source for the blocks, formatted.
func Generate(o Options, blocks []Block) ([]byte, error) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct {
		Options Options
		Blocks  []Block
	}{o, blocks}); err != nil {
		return nil, err
	}
	out, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("the generated code does not compile: %w\n%s", err, buf.String())
	}
	return out, nil
}

// FromFS reads every *.schema.json of a directory, in file name order.
func FromFS(fsys fs.FS, dir string) ([]Block, error) {
	files, err := fs.Glob(fsys, path.Join(dir, "*.schema.json"))
	if err != nil {
		return nil, err
	}
	var blocks []Block
	for _, f := range files {
		raw, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		b, err := Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		blocks = append(blocks, b)
	}
	return blocks, nil
}
