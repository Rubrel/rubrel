package content

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-SEO-01, ADR-0051: the SEO field of an entry is checked by the core's schema, whatever the
// collection's.

func compiled(t *testing.T, schema string) compiledSchema {
	t.Helper()
	v, err := compile(json.RawMessage(schema))
	if err != nil {
		t.Fatal(err)
	}
	return compiledSchema{validator: v, fields: newSchemaFields(json.RawMessage(schema))}
}

const closedSchema = `{"type": "object", "required": ["title"], "additionalProperties": false, "properties": {"title": {"type": "string"}}}`

func paths(err error) []string {
	var invalid *validation.Error
	if !errors.As(err, &invalid) {
		return nil
	}
	var out []string
	for _, f := range invalid.Fields {
		out = append(out, f.Path)
	}
	return out
}

func TestSEOFieldOfAClosedCollection(t *testing.T) {
	schema := compiled(t, closedSchema)
	for data, want := range map[string][]string{
		`{"title": "x"}`:            nil,
		`{"title": "x", "seo": {}}`: nil,
		`{"title": "x", "seo": {"title": "t", "description": "d", "noindex": true, "canonical": "/a/b"}}`: nil,
		`{"title": "x", "seo": {"canonical": "https://example.com/a?b=c#d"}}`:                             nil,
		`{"title": "x", "seo": {"canonical": "/"}}`:                                                       nil,
		`{"title": "x", "seo": {"canonical": ""}}`:                                                        nil,
		`{"title": "x", "seo": {"canonical": "//evil.example"}}`:                                          {"/seo/canonical"},
		`{"title": "x", "seo": {"canonical": "http://example.com"}}`:                                      {"/seo/canonical"},
		`{"title": "x", "seo": {"canonical": "javascript:alert(1)"}}`:                                     {"/seo/canonical"},
		`{"title": "x", "seo": {"canonical": "/a b"}}`:                                                    {"/seo/canonical"},
		`{"title": "x", "seo": {"canonical": "/\\evil.example"}}`:                                         {"/seo/canonical"},
		`{"title": "x", "seo": {"noindex": "yes"}}`:                                                       {"/seo/noindex"},
		`{"seo": {"noindex": "yes"}}`:                                                                     {"", "/seo/noindex"},
		`{"title": "x", "other": 1}`:                                                                      {""},
	} {
		err := validateData(schema, json.RawMessage(data))
		if want == nil {
			if err != nil {
				t.Errorf("%s: %v", data, err)
			}
			continue
		}
		got := paths(err)
		if len(got) != len(want) || (!slices.Equal(got, want) && !strings.HasSuffix(got[len(got)-1], want[len(want)-1])) {
			t.Errorf("%s: %v (%v), want %v", data, got, err, want)
		}
	}
	if err := validateData(schema, json.RawMessage(`[]`)); err == nil {
		t.Error("data that is no object")
	}
}

func TestACollectionsOwnSEOFieldKeepsItsMeaning(t *testing.T) {
	schema := compiled(t, `{"type": "object", "properties": {"seo": {"type": "string"}}}`)
	if err := validateData(schema, json.RawMessage(`{"seo": "mine"}`)); err != nil {
		t.Error(err)
	}
	if got := SEOOf(json.RawMessage(`{"seo": "mine"}`)); got != (SEO{}) {
		t.Errorf("%+v", got)
	}
}

func TestSEOOf(t *testing.T) {
	want := SEO{Title: "t", Description: "d", Canonical: "/c", NoIndex: true}
	if got := SEOOf(json.RawMessage(`{"seo": {"title": "t", "description": "d", "canonical": "/c", "noindex": true}}`)); got != want {
		t.Errorf("%+v", got)
	}
	for _, data := range []string{`{}`, `[]`, `{"seo": null}`, `{"seo": {"unknown": 1}}`} {
		if got := SEOOf(json.RawMessage(data)); got != (SEO{}) {
			t.Errorf("%s: %+v", data, got)
		}
	}
}

func TestMergedErrors(t *testing.T) {
	plain, fields := errors.New("plain"), &validation.Error{Fields: []validation.FieldError{{Path: "/a"}}}
	if got := under("/seo", plain); got != plain {
		t.Errorf("%v", got)
	}
	if got := merged(plain, fields); !errors.Is(got, plain) || !errors.Is(got, fields) {
		t.Errorf("%v", got)
	}
	if merged(nil, plain) != plain || merged(plain, nil) != plain {
		t.Error("one error is itself")
	}
}
