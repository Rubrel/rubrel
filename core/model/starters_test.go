package model_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/rubrel/rubrel/core/model"
)

// F-CONT-01, ADR 0080: the ready-made fields the admin offers a new collection compile as they are, and hold
// nothing the model does not know.
func TestTheStartersOfACollectionCompile(t *testing.T) {
	raw, err := os.ReadFile("../../admin/src/admin/collection-starters.json")
	if err != nil {
		t.Fatal(err)
	}
	var starters []struct {
		Key, Name, About string
		Fields           []model.Field
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&starters); err != nil || len(starters) == 0 {
		t.Fatalf("%d starters, %v", len(starters), err)
	}
	for _, s := range starters {
		if s.Name == "" || s.About == "" {
			t.Errorf("%s has no name or description", s.Key)
		}
		if _, err := model.Compile(model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: s.Fields}}}, nil); err != nil {
			t.Errorf("%s: %v", s.Key, err)
		}
	}
}
