package model

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-CONT-02, F-CONT-03, F-CONT-04, F-CONT-05, ADR-0004, ADR-0019, ADR-0050.

func ptr[T any](v T) *T { return &v }

func one(fields ...Field) Model {
	return Model{Blueprints: []Blueprint{{Key: "default", Fields: fields}}}
}

func validator(t *testing.T, m Model, sets Sets) *validation.Schema {
	t.Helper()
	raw, err := Compile(m, sets)
	if err != nil {
		t.Fatalf("Compile() = %v", err)
	}
	schema, err := validation.Compile(raw)
	if err != nil {
		t.Fatalf("validation.Compile(%s) = %v", raw, err)
	}
	return schema
}

func TestEveryFieldTypeValidatesItsValues(t *testing.T) {
	sub := []Field{{Key: "name", Type: Text, Required: true}}
	cases := []struct {
		field     Field
		good, bad []string
	}{
		{Field{Type: Text, MinLength: ptr(2), MaxLength: ptr(3), Pattern: "^a"}, []string{`"ab"`}, []string{`"a"`, `"abcd"`, `"ba"`, `1`}},
		{Field{Type: Textarea, Required: true}, []string{`"a\nb"`}, []string{`""`}},
		{Field{Type: RichText, MaxLength: ptr(2)}, []string{`[{"type":"text","text":"hi"}]`}, []string{`"hi"`, `[{"type":"text","text":"long"}]`}},
		{Field{Type: Number, Min: ptr(1.0), Max: ptr(2.0)}, []string{`1.5`}, []string{`0`, `3`, `"1"`}},
		{Field{Type: Number, Integer: true}, []string{`2`}, []string{`1.5`}},
		{Field{Type: Boolean}, []string{`true`}, []string{`"true"`}},
		{Field{Type: Date}, []string{`"2026-12-14"`}, []string{`"14/12/2026"`}},
		{Field{Type: DateTime}, []string{`"2026-12-14T10:30"`, `"2026-12-14T10:30:00Z"`}, []string{`"2026-12-14"`}},
		{Field{Type: Color}, []string{`"#1a2B3c"`}, []string{`"red"`}},
		{Field{Type: Select, Options: []Option{{Value: "a"}, {Value: "b"}}}, []string{`"a"`}, []string{`"c"`}},
		{Field{Type: Select, Multiple: true, Required: true, Options: []Option{{Value: "a"}}}, []string{`["a"]`}, []string{`[]`, `"a"`, `["a","a"]`}},
		{Field{Type: Reference, To: []string{"authors"}}, []string{`"01940000-0000-7000-8000-000000000000"`}, []string{`"me"`}},
		{Field{Type: Reference, Multiple: true, MaxItems: ptr(1), To: []string{"a", "b"}}, []string{`[]`}, []string{`["01940000-0000-7000-8000-000000000000","01940000-0000-7000-8000-000000000001"]`}},
		{Field{Type: Link}, []string{`{"url":"https://example.com"}`, `{"url":"/about","label":"About"}`, `{"url":"#a"}`, `{"url":"mailto:a@b.c"}`},
			[]string{`{"url":"javascript:alert(1)"}`, `{"url":"//evil.test"}`, `{"url":"data:text/html,x"}`, `{}`, `{"url":"/a","x":1}`}},
		{Field{Type: Geolocation}, []string{`{"lat":48.1,"lng":-1.6}`}, []string{`{"lat":91,"lng":0}`, `{"lat":1}`}},
		{Field{Type: Group, Fields: sub}, []string{`{"name":"x"}`}, []string{`{}`, `{"name":"x","other":1}`}},
		{Field{Type: Repeater, Required: true, MaxItems: ptr(2), Fields: sub}, []string{`[{"name":"x"}]`}, []string{`[]`, `[{}]`}},
		{Field{Type: Blocks}, []string{`{"type":"doc","content":[]}`}, []string{`{}`, `"text"`}},
		{Field{Type: JSON}, []string{`{"any":[1]}`, `"x"`}, nil},
		{Field{Type: Custom, Schema: json.RawMessage(`{"const":1}`)}, []string{`1`}, []string{`2`}},
	}
	for _, tc := range cases {
		tc.field.Key = "f"
		schema := validator(t, one(tc.field), nil)
		for _, v := range tc.good {
			if err := schema.Validate([]byte(`{"f":` + v + `}`)); err != nil {
				t.Errorf("%s %s = %v, want valid", tc.field.Type, v, err)
			}
		}
		for _, v := range tc.bad {
			if err := schema.Validate([]byte(`{"f":` + v + `}`)); err == nil {
				t.Errorf("%s %s is valid, want refused", tc.field.Type, v)
			}
		}
	}
}

func TestAConditionalFieldIsRequiredOnlyWhileShown(t *testing.T) {
	schema := validator(t, one(
		Field{Key: "kind", Type: Select, Options: []Option{{Value: "online"}, {Value: "onsite"}}},
		Field{Key: "venue", Type: Text, Required: true, When: &Condition{Field: "kind", Equals: json.RawMessage(`"onsite"`)}},
	), nil)
	for doc, valid := range map[string]bool{`{}`: true, `{"kind":"online"}`: true, `{"kind":"onsite"}`: false, `{"kind":"onsite","venue":"Hall"}`: true} {
		if err := schema.Validate([]byte(doc)); (err == nil) != valid {
			t.Errorf("Validate(%s) = %v, want valid %v", doc, err, valid)
		}
	}
}

func TestBlueprintsConstrainTheirOwnFields(t *testing.T) {
	m := Model{Blueprints: []Blueprint{
		{Key: "article", Fields: []Field{{Key: "title", Type: Text, Required: true}, {Key: "author", Type: Text}}},
		{Key: "event", Fields: []Field{{Key: "title", Type: Text, MaxLength: ptr(5)}, {Key: "date", Type: Date, Required: true}}},
	}}
	schema := validator(t, m, nil)
	for doc, valid := range map[string]bool{
		`{"title":"A long one","author":"me"}`:       true,
		`{"_blueprint":"article","title":"A"}`:       true,
		`{"_blueprint":"event","date":"2026-12-14"}`: true,
		`{}`:                                false,
		`{"title":"A","date":"2026-12-14"}`: false,
		`{"_blueprint":"event"}`:            false,
		`{"_blueprint":"event","date":"2026-12-14","title":"Longer"}`: false,
		`{"_blueprint":"event","date":"2026-12-14","author":"me"}`:    false,
		`{"_blueprint":"other","title":"A"}`:                          false,
	} {
		if err := schema.Validate([]byte(doc)); (err == nil) != valid {
			t.Errorf("Validate(%s) = %v, want valid %v", doc, err, valid)
		}
	}
	if got := m.Blueprint("event").Key + m.Blueprint("").Key + m.Blueprint("gone").Key; got != "eventarticlearticle" {
		t.Errorf("Blueprint() = %s", got)
	}
	if (Model{}).Blueprint("x").Key != "" {
		t.Error("a model without blueprint has none to give")
	}
}

func TestFieldSetsAreIncludedAndKeptAsReferences(t *testing.T) {
	sets := Sets{"seo": {{Key: "meta_title", Type: Text, Required: true}}, "nested": {{Type: Set, Set: "seo"}}}
	m := one(Field{Key: "title", Type: Text}, Field{Type: Set, Set: "seo"}, Field{Key: "g", Type: Group, Fields: []Field{{Type: Set, Set: "seo"}}})
	if err := validator(t, m, sets).Validate([]byte(`{"g":{"meta_title":"x"}}`)); err == nil {
		t.Error("the field of the set is required")
	}
	raw, _ := Compile(m, sets)
	if got := Read(raw).SetsUsed(); !slices.Equal(got, []string{"seo"}) {
		t.Errorf("SetsUsed() = %v", got)
	}
	full, err := Read(raw).Expand(sets)
	if err != nil || len(full.Blueprints[0].Fields) != 3 || full.Blueprints[0].Fields[1].Key != "meta_title" {
		t.Fatalf("Expand() = %+v, %v", full, err)
	}
	for _, bad := range []string{"missing", "nested"} {
		if _, err := Compile(one(Field{Type: Set, Set: bad}), sets); !errors.Is(err, ErrInvalid) {
			t.Errorf("set %s: %v, want ErrInvalid", bad, err)
		}
	}
}

func TestCompileRefusesBadModels(t *testing.T) {
	deep := Field{Key: "f", Type: Text}
	for range 7 {
		deep = Field{Key: "f", Type: Group, Fields: []Field{deep}}
	}
	cases := map[string]Model{
		"no blueprint":       {},
		"blueprint key":      {Blueprints: []Blueprint{{Key: "A b"}}},
		"twice a blueprint":  {Blueprints: []Blueprint{{Key: "a"}, {Key: "a"}}},
		"field key":          one(Field{Key: "1a", Type: Text}),
		"reserved key":       one(Field{Key: "slug", Type: Text}),
		"blueprint property": one(Field{Key: BlueprintKey, Type: Text}),
		"twice a field":      one(Field{Key: "a", Type: Text}, Field{Key: "a", Type: Text}),
		"unknown type":       one(Field{Key: "a", Type: "money"}),
		"no option":          one(Field{Key: "a", Type: Select}),
		"no target":          one(Field{Key: "a", Type: Reference}),
		"empty group":        one(Field{Key: "a", Type: Group}),
		"bad nested field":   one(Field{Key: "a", Type: Group, Fields: []Field{{Key: "b", Type: "x"}}}),
		"bad default":        one(Field{Key: "a", Type: Number, Default: json.RawMessage(`"one"`)}),
		"bad pattern":        one(Field{Key: "a", Type: Text, Pattern: "(", Default: json.RawMessage(`"a"`)}),
		"bad condition":      one(Field{Key: "a", Type: Text, When: &Condition{Field: "b", Equals: json.RawMessage(`1`)}}),
		"bad custom":         one(Field{Key: "a", Type: Custom, Schema: json.RawMessage(`{`)}),
		"too deep":           one(deep),
		"two types": {Blueprints: []Blueprint{
			{Key: "a", Fields: []Field{{Key: "f", Type: Text}}}, {Key: "b", Fields: []Field{{Key: "f", Type: Number}}},
		}},
	}
	for name, m := range cases {
		raw, err := Compile(m, nil)
		if name == "bad custom" || name == "bad pattern" {
			if err == nil {
				_, err = validation.Compile(raw)
			}
			if err == nil {
				t.Errorf("%s: accepted", name)
			}
			continue
		}
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}

func TestReadDerivesAHandWrittenSchemaWithoutLosingIt(t *testing.T) {
	raw := json.RawMessage(`{"type":"object","required":["title"],"$defs":{"x":{}},"properties":{
		"title":{"type":"string","title":"Title","minLength":1},
		"count":{"type":"integer"},"done":{"type":"boolean","description":"Done?"},
		"tags":{"type":"array","items":{"type":"string"}},
		"body":{"type":"object","required":["type"],"properties":{"type":{"const":"doc"},"content":{"type":"array"}}},
		"summary":{"type":"string","format":"email"}}}`)
	m := Read(raw)
	var got []string
	for _, f := range m.Blueprints[0].Fields {
		got = append(got, f.Key+":"+string(f.Type))
	}
	want := "title:text body:blocks count:number done:boolean summary:custom tags:custom"
	if strings.Join(got, " ") != want || m.Extra["$defs"] == nil || !m.Blueprints[0].Fields[0].Required {
		t.Fatalf("Read() = %v, extra %v; want %s", got, m.Extra, want)
	}
	compiled, err := Compile(m, nil)
	if err != nil || !strings.Contains(string(compiled), `"$defs"`) || !strings.Contains(string(compiled), `"format":"email"`) {
		t.Fatalf("Compile(Read()) = %s, %v; want the unknown keywords kept", compiled, err)
	}
	if got := Read(json.RawMessage(`true`)); len(got.Blueprints) != 1 || got.Extra != nil {
		t.Errorf("Read(true) = %+v", got)
	}
}

func TestWithoutHidesFieldsAndTheirConditions(t *testing.T) {
	m := one(Field{Key: "secret", Type: Text}, Field{Key: "a", Type: Text, When: &Condition{Field: "secret", Equals: json.RawMessage(`"x"`)}})
	out, _ := json.Marshal(m.Without([]string{"secret"}))
	if strings.Contains(string(out), "secret") {
		t.Errorf("Without() = %s", out)
	}
	if len(m.Without(nil).Blueprints[0].Fields) != 2 {
		t.Error("nothing hidden keeps everything")
	}
}

func TestFieldsAreFoundByPath(t *testing.T) {
	m := one(Field{Key: "g", Type: Group, Fields: []Field{{Key: "name", Type: Text}}})
	for path, want := range map[string]bool{"g": true, "g.name": true, "g.other": false, "other": false} {
		if _, ok := m.Find(strings.Split(path, ".")); ok != want {
			t.Errorf("Find(%s) = %v", path, ok)
		}
	}
	if _, ok := m.Find(nil); ok {
		t.Error("no path finds nothing")
	}
}

func TestExpandedInlinesTheSetsOfTheSchema(t *testing.T) {
	m := one(Field{Type: Set, Set: "seo"})
	raw, err := Compile(m, Sets{"seo": {{Key: "meta", Type: Text}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := Expanded(raw).Blueprints[0].Fields; len(got) != 1 || got[0].Key != "meta" {
		t.Errorf("Expanded() = %+v", got)
	}
	// A record edited by hand keeps its references rather than failing.
	broken := json.RawMessage(strings.Replace(string(raw), SetsKeyword, "x-other", 1))
	if got := Expanded(broken).Blueprints[0].Fields; len(got) != 1 || got[0].Type != Set {
		t.Errorf("Expanded(broken) = %+v", got)
	}
}
