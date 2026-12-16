package validation

import (
	"errors"
	"strings"
	"testing"
)

// Entries are validated against their collection's JSON Schema (F-CONT-01, ADR 0004).

const articleSchema = `{
	"type": "object",
	"required": ["title"],
	"properties": {
		"title": {"type": "string", "minLength": 3},
		"views": {"type": "integer"}
	}
}`

func TestCompileRejectsInvalidSchemas(t *testing.T) {
	cases := map[string]string{
		"not JSON":            `{"type":`,
		"unknown type":        `{"type": "nope"}`,
		"older draft":         `{"$schema": "http://json-schema.org/draft-07/schema#"}`,
		"local file $ref":     `{"$ref": "file:///etc/passwd"}`,
		"remote URL $ref":     `{"$ref": "https://example.com/schema.json"}`,
		"invalid keyword arg": `{"minLength": -1}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Compile([]byte(raw))
			if !errors.Is(err, ErrInvalidSchema) {
				t.Fatalf("Compile(%s) error = %v, want ErrInvalidSchema", raw, err)
			}
		})
	}
}

func TestCompileAcceptsDraft2020(t *testing.T) {
	for _, raw := range []string{articleSchema, `{"$schema": "` + Draft2020 + `"}`, `true`} {
		if _, err := Compile([]byte(raw)); err != nil {
			t.Fatalf("Compile(%s) = %v, want nil", raw, err)
		}
	}
}

func TestValidateAcceptsMatchingDocument(t *testing.T) {
	schema := mustCompile(t, articleSchema)
	if err := schema.Validate([]byte(`{"title": "Hello", "views": 12}`)); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
}

func TestValidateListsEveryBrokenRule(t *testing.T) {
	schema := mustCompile(t, articleSchema)
	err := schema.Validate([]byte(`{"title": "Hi", "views": 1.5}`))

	var invalid *Error
	if !errors.As(err, &invalid) {
		t.Fatalf("Validate() error = %v, want *Error", err)
	}
	paths := map[string]bool{}
	for _, f := range invalid.Fields {
		paths[f.Path] = true
	}
	if !paths["/title"] || !paths["/views"] || len(invalid.Fields) != 2 {
		t.Fatalf("Fields = %+v, want one error on /title and one on /views", invalid.Fields)
	}
	if !strings.Contains(err.Error(), "/title: ") {
		t.Fatalf("Error() = %q, want the offending path", err.Error())
	}
}

func TestValidateRejectsMissingRequiredField(t *testing.T) {
	err := mustCompile(t, articleSchema).Validate([]byte(`{}`))
	var invalid *Error
	want := FieldError{Path: "/title", Code: "required", Message: "title is required"}
	if !errors.As(err, &invalid) || len(invalid.Fields) != 1 || invalid.Fields[0] != want {
		t.Fatalf("Validate({}) = %v, want %+v", err, want)
	}
}

// Every field error carries the failed keyword as a stable code, and rules about named properties point
// at each property, escaped as a JSON Pointer (ADR 0011).
func TestValidateGivesEachErrorACodeAndAPointer(t *testing.T) {
	schema := mustCompile(t, `{"type": "object", "required": ["a/b"], "additionalProperties": false,
		"properties": {"a/b": {"type": "string"}, "views": {"type": "integer"}, "meta": {}}}`)
	err := schema.Validate([]byte(`{"views": "many", "x~y": 1}`))
	var invalid *Error
	if !errors.As(err, &invalid) {
		t.Fatalf("Validate() = %v, want *Error", err)
	}
	got := map[string]string{}
	for _, f := range invalid.Fields {
		got[f.Path] = f.Code
	}
	want := map[string]string{"/a~1b": "required", "/views": "type", "/x~0y": "additionalProperties"}
	if len(got) != len(want) {
		t.Fatalf("Fields = %+v, want codes %v", invalid.Fields, want)
	}
	for path, code := range want {
		if got[path] != code {
			t.Errorf("code at %q = %q, want %q (fields %+v)", path, got[path], code, invalid.Fields)
		}
	}
	malformed := schema.Validate([]byte(`{`))
	if !errors.As(malformed, &invalid) || invalid.Fields[0].Code != CodeMalformedJSON {
		t.Fatalf("Validate(malformed) = %v, want code %q", malformed, CodeMalformedJSON)
	}
}

func TestValidateRejectsMalformedJSON(t *testing.T) {
	for _, doc := range []string{`{"title": `, `{"title": "Hello"} trailing`} {
		var invalid *Error
		if err := mustCompile(t, articleSchema).Validate([]byte(doc)); !errors.As(err, &invalid) {
			t.Fatalf("Validate(%q) = %v, want *Error", doc, err)
		}
	}
}

func mustCompile(t *testing.T, raw string) *Schema {
	t.Helper()
	schema, err := Compile([]byte(raw))
	if err != nil {
		t.Fatalf("Compile() = %v", err)
	}
	return schema
}

// Props typed in the canvas (x-rubrel-inline, ADR 0040): the keyword is part of the vocabulary.

const heroSchema = `{
	"type": "object",
	"properties": {
		"headline": {"type": "string", "maxLength": 10, "x-rubrel-inline": "text"},
		"intro": {"type": "string"}
	},
	"required": ["headline"]
}`

func TestInlineTextAcceptsOneLine(t *testing.T) {
	schema := mustCompile(t, heroSchema)
	if err := schema.Validate([]byte(`{"headline": "Hello, 世界"}`)); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	if err := schema.Validate([]byte(`{"headline": "ok", "intro": "many\nlines are fine here"}`)); err != nil {
		t.Fatalf("Validate() = %v, want nil: only inline props are held to one line", err)
	}
}

func TestInlineTextRejectsLineBreaks(t *testing.T) {
	schema := mustCompile(t, heroSchema)
	for name, doc := range map[string]string{
		"newline":             `{"headline": "a\nb"}`,
		"carriage return":     `{"headline": "a\rb"}`,
		"line separator":      `{"headline": "a b"}`,
		"paragraph separator": `{"headline": "a b"}`,
	} {
		t.Run(name, func(t *testing.T) {
			var invalid *Error
			if err := schema.Validate([]byte(doc)); !errors.As(err, &invalid) {
				t.Fatalf("Validate(%s) error = %v, want *Error", doc, err)
			}
			if got := invalid.Fields[0]; got.Path != "/headline" || got.Code != "x-rubrel-inline" {
				t.Fatalf("field = %+v, want /headline x-rubrel-inline", got)
			}
		})
	}
}

func TestInlineTextKeepsTheStandardLengthRules(t *testing.T) {
	schema := mustCompile(t, heroSchema)
	var invalid *Error
	if err := schema.Validate([]byte(`{"headline": "far too long for it"}`)); !errors.As(err, &invalid) || invalid.Fields[0].Code != "maxLength" {
		t.Fatalf("Validate() = %v, want a maxLength error", err)
	}
}

func TestInlineKeywordIsChecked(t *testing.T) {
	cases := map[string]string{ //nolint:gosec // schema keywords, not credentials
		"unknown kind":  `{"type": "string", "x-rubrel-inline": "html"}`,
		"boolean":       `{"type": "string", "x-rubrel-inline": true}`,
		"not a string":  `{"type": "number", "x-rubrel-inline": "text"}`,
		"with an enum":  `{"type": "string", "enum": ["a"], "x-rubrel-inline": "text"}`,
		"with a format": `{"type": "string", "format": "uri", "x-rubrel-inline": "text"}`,
		"with a token":  `{"type": "string", "x-rubrel-token": "color", "x-rubrel-inline": "text"}`,
		"with a widget": `{"type": "string", "x-rubrel-widget": "url", "x-rubrel-inline": "text"}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Compile([]byte(raw)); !errors.Is(err, ErrInvalidSchema) {
				t.Fatalf("Compile(%s) error = %v, want ErrInvalidSchema", raw, err)
			}
		})
	}
}

func TestMustPanicsOnAnError(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("must(err) did not panic")
		}
	}()
	must(errors.New("boom"))
}
