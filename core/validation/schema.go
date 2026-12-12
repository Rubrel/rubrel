// Package validation checks JSON documents against JSON Schema 2020-12 (ADR 0004).
//
// It is the only package that imports the JSON Schema library: callers see our own Schema and Error
// types, so the library can be replaced without touching them.
package validation

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// Draft2020 is the only dialect accepted: a schema without "$schema" is read as this draft.
const Draft2020 = "https://json-schema.org/draft/2020-12/schema"

// resourceURL names the schema being compiled; it never leaves this package.
const resourceURL = "urn:rubrel:schema"

// CodeMalformedJSON is the code of a document that is not JSON at all.
const CodeMalformedJSON = "malformed_json"

// ErrInvalidSchema reports a schema that is not valid JSON Schema 2020-12.
var ErrInvalidSchema = errors.New("invalid JSON Schema")

// Schema is a compiled JSON Schema, safe for concurrent use.
type Schema struct {
	compiled *jsonschema.Schema
}

// FieldError is one rule a document breaks.
type FieldError struct {
	// Path is the JSON Pointer of the offending value ("" for the document itself). A missing required
	// property or a property that is not allowed points at the property itself, not at its parent.
	Path string `json:"path"`
	// Code is the JSON Schema keyword that failed, such as "required", "type" or "minLength": a stable
	// identifier that API clients can rely on, unlike the message (ADR 0011).
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error lists every rule a document breaks, so a form can show them all at once.
type Error struct {
	Fields []FieldError
}

func (e *Error) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Path + ": " + f.Message
	}
	return "document does not match its schema: " + strings.Join(parts, "; ")
}

// refuseLoader blocks every external reference: a schema written in the admin must never make the
// server read a local file or fetch a URL (SSRF). Schemas are self-contained until an ADR says otherwise.
type refuseLoader struct{}

func (refuseLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("external reference %q is not allowed", url)
}

// Compile parses and checks a JSON Schema 2020-12 document.
func Compile(raw []byte) (*Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSchema, err)
	}
	if dialect, ok := declaredDialect(doc); ok && dialect != Draft2020 {
		return nil, fmt.Errorf("%w: $schema must be %q, got %v", ErrInvalidSchema, Draft2020, dialect)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(refuseLoader{})
	vocabulary, err := inlineVocabulary()
	if err != nil {
		return nil, err
	}
	compiler.RegisterVocabulary(vocabulary)
	compiler.AssertVocabs()
	if err := compiler.AddResource(resourceURL, doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSchema, err)
	}
	compiled, err := compiler.Compile(resourceURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSchema, err)
	}
	return &Schema{compiled: compiled}, nil
}

func declaredDialect(doc any) (any, bool) {
	object, ok := doc.(map[string]any)
	if !ok {
		return nil, false
	}
	dialect, ok := object["$schema"]
	return dialect, ok
}

// Validate checks a JSON document. It returns an *Error listing the broken rules, or nil.
func (s *Schema) Validate(doc []byte) error {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
	if err != nil {
		return &Error{Fields: []FieldError{{Path: "", Code: CodeMalformedJSON, Message: "not valid JSON: " + err.Error()}}}
	}
	err = s.compiled.Validate(value)
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return err
	}
	return &Error{Fields: fieldErrors(invalid.BasicOutput())}
}

// fieldErrors flattens the "basic" output format: every unit that carries an error is one broken rule.
func fieldErrors(unit *jsonschema.OutputUnit) []FieldError {
	units := append([]jsonschema.OutputUnit{*unit}, unit.Errors...)
	var fields []FieldError
	for _, u := range units {
		if u.Error != nil {
			fields = append(fields, unitErrors(u)...)
		}
	}
	return fields
}

// unitErrors turns one failed unit into field errors. Rules about named properties are split per
// property, so that a form can show "Title is required" next to the title field.
func unitErrors(u jsonschema.OutputUnit) []FieldError {
	switch k := u.Error.Kind.(type) {
	case *kind.Required:
		return perProperty(u.InstanceLocation, "required", k.Missing, "%s is required")
	case *kind.AdditionalProperties:
		return perProperty(u.InstanceLocation, "additionalProperties", k.Properties, "%s is not allowed")
	}
	return []FieldError{{Path: u.InstanceLocation, Code: keyword(u.Error.Kind), Message: u.Error.String()}}
}

func perProperty(parent, code string, names []string, message string) []FieldError {
	fields := make([]FieldError, len(names))
	for i, name := range names {
		fields[i] = FieldError{Path: parent + "/" + escapePointer(name), Code: code, Message: fmt.Sprintf(message, name)}
	}
	return fields
}

// keyword returns the last keyword of the failed rule ("minLength" for "/properties/title/minLength").
func keyword(k jsonschema.ErrorKind) string {
	path := k.KeywordPath()
	if len(path) == 0 {
		return "schema"
	}
	return path[len(path)-1]
}

// escapePointer escapes a property name as a JSON Pointer reference token (RFC 6901).
func escapePointer(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(name, "~", "~0"), "/", "~1")
}
