package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/golden"
	"github.com/rubrel/rubrel/core/validation"
)

// Spec: ADR-0038, ADR-0104: the published schema is the one of the Go view, and every view obeys it.

const root = "../.."

type part struct {
	Name string `json:"name"`
}

type sample struct {
	Mode  render.Mode                `json:"mode"`
	At    time.Time                  `json:"at"`
	Count int                        `json:"count,omitempty"`
	On    bool                       `json:"on"`
	Part  *part                      `json:"part,omitempty"`
	Parts []part                     `json:"parts"`
	Data  map[string]json.RawMessage `json:"data,omitempty"`
}

func newBuilder(root string) builder {
	return builder{root: root, defs: map[string]map[string]any{}, types: map[string]reflect.Type{}, comments: map[string]map[string]string{}}
}

func TestSchemaOfGoTypes(t *testing.T) {
	b := newBuilder(root)
	b.comments[reflect.TypeFor[sample]().PkgPath()] = map[string]string{"sample.On": "Whether."}
	if _, err := b.schema(reflect.TypeFor[sample]()); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(b.defs["sample"])
	want := `{"properties":{"at":{"format":"date-time","type":"string"},"count":{"type":"integer"},"data":{"additionalProperties":{"type":"object"},"type":"object"},` +
		`"mode":{"enum":["public","preview"],"type":"string"},"on":{"description":"Whether.","type":"boolean"},"part":{"$ref":"#/$defs/part"},` +
		`"parts":{"items":{"$ref":"#/$defs/part"},"type":"array"}},"required":["mode","at","on","parts"],"type":"object"}`
	if string(got) != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

func TestWhatTheSchemaCannotSayStopsIt(t *testing.T) {
	type untagged struct{ Name string }
	type odd struct {
		F func() `json:"f"`
	}
	type other struct {
		Name string `json:"name"`
	}
	b := newBuilder(root)
	b.types["other"] = reflect.TypeFor[part]() // another type of the same name
	for _, refused := range []reflect.Type{reflect.TypeFor[untagged](), reflect.TypeFor[odd](), reflect.TypeFor[other](), reflect.TypeFor[[]func()]()} {
		if _, err := b.schema(refused); err == nil {
			t.Errorf("%s was described", refused)
		}
	}
	broken := t.TempDir()
	if err := run(broken, reflect.TypeFor[render.View](), io.Discard); err == nil {
		t.Error("written without the sources")
	}
	if err := os.MkdirAll(filepath.Join(broken, "core/render"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "core/render/view.go"), []byte("package"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(broken, reflect.TypeFor[render.View](), io.Discard); err == nil {
		t.Error("written from sources that cannot be read")
	}
}

func TestEveryViewObeysThePublishedSchema(t *testing.T) {
	var out bytes.Buffer
	if err := run(root, reflect.TypeFor[render.View](), &out); err != nil {
		t.Fatal(err)
	}
	published, err := os.ReadFile(root + "/sdk/typescript/schema/view.schema.json")
	if err != nil || !bytes.Equal(published, out.Bytes()) {
		t.Errorf("sdk/typescript/schema/view.schema.json is out of date: run make generate (%v)", err)
	}
	schema, err := validation.Compile(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	cases, err := golden.Load(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		view, err := json.Marshal(c.View)
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(view); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
	}
	if err := schema.Validate([]byte(`{"template": "home"}`)); err == nil {
		t.Error("a view without its theme obeys the schema")
	}
	if !strings.Contains(out.String(), `"description": "ListItem is one entry of a list."`) {
		t.Error("the comments of the types are missing")
	}
}
