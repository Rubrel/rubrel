package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-03, F-CONT-09, ADR-0050: field sets and the collections that include them.

var (
	imageField = model.Field{Key: "image", Type: model.Text}
	includeSEO = model.Field{Type: model.Set, Set: "seo"}
)

// included is a flow with a collection that includes the "seo" set and holds one entry.
func included(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	ctx := t.Context()
	if _, err := f.service.CreateFieldSet(ctx, content.FieldSet{Handle: "seo", Name: "SEO", Fields: []model.Field{summaryField}}); err != nil {
		t.Fatal(err)
	}
	schema, err := f.service.CompileModel(ctx, shape(titleField, includeSEO))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateCollection(ctx, content.Collection{Handle: "talks", Name: "Talks"}, schema); err != nil {
		t.Fatal(err)
	}
	f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "talks", Slug: "a", Data: json.RawMessage(`{"title": "A", "summary": "S"}`)}))
	return f
}

func TestAFieldSetIsCheckedAndOnlyDeletedWhenUnused(t *testing.T) {
	f := included(t)
	ctx := t.Context()
	for name, bad := range map[string]content.FieldSet{
		"handle": {Handle: "Bad Handle", Name: "B"},
		"name":   {Handle: "b"},
		"nested": {Handle: "b", Name: "B", Fields: []model.Field{includeSEO}},
	} {
		if _, err := f.service.CreateFieldSet(ctx, bad); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if err := f.service.DeleteFieldSet(ctx, "seo"); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("a set in use: %v", err)
	}
	if _, err := f.service.CreateFieldSet(ctx, content.FieldSet{Handle: "unused", Name: "U"}); err != nil {
		t.Fatal(err)
	}
	if err := f.service.DeleteFieldSet(ctx, "unused"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ReviseFieldSet(ctx, "unused", content.FieldSetChange{BasedOn: 1, Name: "U"}, false); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("a set that is gone: %v", err)
	}
}

func TestAFieldSetRevisionReachesItsCollections(t *testing.T) {
	f := included(t)
	ctx := t.Context()
	revise := func(based int, dryRun bool, fields ...model.Field) (content.Impact, error) {
		return f.service.ReviseFieldSet(ctx, "seo", content.FieldSetChange{BasedOn: based, Name: "SEO", Fields: fields}, dryRun)
	}
	impact, err := revise(1, true, imageField)
	if err != nil || impact.Refused != 1 {
		t.Fatalf("dry run = %+v, %v", impact, err)
	}
	for name, tc := range map[string]struct {
		fields []model.Field
		want   error
	}{
		"losing data":             {[]model.Field{imageField}, content.ErrDataLoss},
		"a key of the collection": {[]model.Field{summaryField, titleField}, content.ErrInvalid},
	} {
		if _, err := revise(1, false, tc.fields...); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := revise(1, false, summaryField, imageField); err != nil {
		t.Fatal(err)
	}
	if _, err := revise(1, false, summaryField); !errors.Is(err, content.ErrConflict) {
		t.Errorf("a stale version: %v", err)
	}
	f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "talks", Slug: "b", Data: json.RawMessage(`{"title": "B", "image": "i"}`)}))
	definition, err := f.service.Definition(ctx, "talks")
	if err != nil || len(definition.Source.Blueprints[0].Fields) != 2 || len(definition.Fields.Blueprints[0].Fields) != 3 {
		t.Fatalf("Definition() = %+v, %v", definition, err)
	}
	// Going back takes the fields the set has now.
	if _, err := f.service.RevertSchema(ctx, "talks", definition.Version, 1); err != nil {
		t.Fatal(err)
	}
	all, err := f.service.FieldSets(ctx)
	if err != nil || len(all) != 1 || all[0].Version != 2 || len(all[0].Fields) != 2 {
		t.Fatalf("FieldSets() = %+v, %v", all, err)
	}
}

// A request that goes away stops at the first read, with its error.
func TestModellingStopsWithItsRequest(t *testing.T) {
	f := included(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for name, call := range map[string]func() error{
		"list": func() error { _, err := f.service.FieldSets(ctx); return err },
		"create": func() error {
			_, err := f.service.CreateFieldSet(ctx, content.FieldSet{Handle: "x", Name: "X"})
			return err
		},
		"revise": func() error {
			_, err := f.service.ReviseFieldSet(ctx, "seo", content.FieldSetChange{Name: "S"}, false)
			return err
		},
		"delete":  func() error { return f.service.DeleteFieldSet(ctx, "seo") },
		"compile": func() error { _, err := f.service.CompileModel(ctx, shape(includeSEO)); return err },
		"used":    func() error { _, err := f.service.UsedIn(ctx, "talks", "x"); return err },
		"model":   func() error { _, err := f.service.Definition(ctx, "talks"); return err },
		"revert":  func() error { _, err := f.service.RevertSchema(ctx, "talks", 1, 1); return err },
	} {
		if err := call(); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v, want the context's error", name, err)
		}
	}
}
