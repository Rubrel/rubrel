package validation_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-MED-03, ADR-0049: publication needs an alternative text or a decorative mark on every image.
func TestAlternativesPointsAtImagesWithoutOne(t *testing.T) {
	data := json.RawMessage(`{"title":"T","count":3,"a/b":{"type":"doc","content":[
		{"type":"image","attrs":{"asset":"x","alt":"A boat"}},
		{"type":"image","attrs":{"asset":"x","decorative":true}},
		{"type":"image","attrs":{"asset":""}},
		{"type":"image"},
		{"type":"gallery","content":[{"type":"image","attrs":{"asset":"x","alt":"  ","decorative":"yes"}}]},
		{"type":"image","attrs":{"asset":"x","alt":7}}]}}`)
	var invalid *validation.Error
	if err := validation.Alternatives(data); !errors.As(err, &invalid) {
		t.Fatalf("%v", err)
	}
	var paths []string
	for _, f := range invalid.Fields {
		paths = append(paths, f.Path)
	}
	want := []string{"/data/a~1b/content/4/content/0/attrs/alt", "/data/a~1b/content/5/attrs/alt"}
	if len(paths) != 2 || paths[0] != want[0] || paths[1] != want[1] {
		t.Errorf("%v", paths)
	}
}

func TestAlternativesAcceptsWhatHoldsNoImage(t *testing.T) {
	for _, data := range []string{``, `[]`, `{"title":"T","body":{"type":"doc","content":[{"type":"paragraph"}]}}`} {
		if err := validation.Alternatives(json.RawMessage(data)); err != nil {
			t.Errorf("%q: %v", data, err)
		}
	}
}
