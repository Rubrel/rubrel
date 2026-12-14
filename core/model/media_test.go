package model_test

import (
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-CONT-04, ADR-0050: the media field type.

func TestAMediaFieldCompilesAndReadsBack(t *testing.T) {
	fields := []model.Field{{Key: "cover", Type: model.Media, Accept: model.AcceptImage},
		{Key: "files", Type: model.Media, Multiple: true, Required: true}}
	raw, err := model.Compile(model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: fields}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := validation.Compile(raw)
	if err != nil {
		t.Fatal(err)
	}
	id := `"11111111-1111-1111-1111-111111111111"`
	if err := schema.Validate([]byte(`{"cover": ` + id + `, "files": [` + id + `]}`)); err != nil {
		t.Errorf("IDs: %v", err)
	}
	for _, data := range []string{`{"files": []}`, `{"cover": "a.png", "files": [` + id + `]}`} {
		if schema.Validate([]byte(data)) == nil {
			t.Errorf("accepted %s", data)
		}
	}
	read := model.Read(raw).Blueprints[0].Fields
	if read[0].Type != model.Media || read[0].Accept != model.AcceptImage || !read[1].Multiple {
		t.Errorf("Read() = %+v", read)
	}
}

func TestOnlyAMediaFieldTakesAKindOfFile(t *testing.T) {
	for name, field := range map[string]model.Field{
		"on a text":    {Key: "a", Type: model.Text, Accept: model.AcceptImage},
		"unknown kind": {Key: "a", Type: model.Media, Accept: "video"},
	} {
		_, err := model.Compile(model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: []model.Field{field}}}}, nil)
		if !errors.Is(err, model.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}
