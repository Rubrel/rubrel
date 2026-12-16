package blocks

import (
	"strings"
	"testing"
	"testing/fstest"
)

// Spec: ADR-0037 (blocks are described by their JSON Schema only).

func TestCoreAndThemeBlocks(t *testing.T) {
	r, err := Core()
	if err != nil {
		t.Fatal(err)
	}
	if b, ok := r.Lookup("columns"); !ok || b.Content != ContentBlocks {
		t.Errorf("columns: %+v %v", b, ok)
	}
	theme := fstest.MapFS{"blocks/hero.schema.json": {Data: []byte(`{"x-rubrel": {"name": "hero", "content": "none"},
		"properties": {"b": {"x-rubrel-markdown": "paragraph"}, "a": {"x-rubrel-markdown": "heading"}, "tone": {"type": "string"}}}`)}}
	if err := r.Add(theme, "blocks"); err != nil {
		t.Fatal(err)
	}
	hero, _ := r.Lookup("hero")
	if hero.Content != ContentNone || len(hero.Markdown) != 2 || hero.Markdown[0] != (Prop{"b", RoleParagraph}) || hero.Markdown[1].Name != "a" {
		t.Errorf("hero: %+v", hero)
	}
	if err := r.Add(theme, "blocks"); err == nil || !strings.Contains(err.Error(), "declared twice") {
		t.Errorf("twice: %v", err)
	}
	if err := r.Add(theme, "["); err == nil {
		t.Error("bad pattern")
	}
}

func TestParseRefuses(t *testing.T) {
	for schema, want := range map[string]string{
		`{`:                "unexpected end",
		`{"x-rubrel": {}}`: "name is missing",
		`{"x-rubrel": {"name": "a"}, "properties": []}`:                                    "must be an object",
		`{"x-rubrel": {"name": "a"}, "properties": {"p": {"x-rubrel-markdown": "title"}}}`: "unknown x-rubrel-markdown role",
		`{"x-rubrel": {"name": "a"}, "properties": {"p": {"x-rubrel-markdown": 3}}}`:       "properties/p",
	} {
		if _, err := Parse([]byte(schema)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", schema, err, want)
		}
	}
	for _, content := range []string{``, `, "content": "none"`, `, "content": null`} {
		b, err := Parse([]byte(`{"x-rubrel": {"name": "a"` + content + `}}`))
		if err != nil || b.Content != ContentNone {
			t.Errorf("%q: %+v %v", content, b, err)
		}
	}
}

func TestContentKinds(t *testing.T) {
	for content, want := range map[string]string{
		`"text"`: ContentText, `"table"`: ContentTable, `"blocks"`: ContentBlocks, `{"only": ["column"]}`: ContentBlocks,
	} {
		b, err := Parse([]byte(`{"x-rubrel": {"name": "a", "content": ` + content + `}}`))
		if err != nil || b.Content != want {
			t.Errorf("%s: %+v %v", content, b, err)
		}
	}
}

func TestAddNamesTheFileOfABrokenOrUnreadableSchema(t *testing.T) {
	r, err := Core()
	if err != nil {
		t.Fatal(err)
	}
	broken := fstest.MapFS{"b/x.schema.json": {Data: []byte(`{`)}}
	if err := r.Add(broken, "b"); err == nil || !strings.Contains(err.Error(), "x.schema.json") {
		t.Errorf("broken: %v", err)
	}
	if err := r.Add(fstest.MapFS{}, "missing"); err != nil {
		t.Logf("a folder that does not exist holds no blocks: %v", err)
	}
}
