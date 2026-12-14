package content_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-06, ADR-0050: the terms of a hierarchical classification never form a loop.

func TestATermCannotBePlacedUnderItself(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	parent := model.Field{Key: content.ParentField, Type: model.Reference, To: []string{"topics"}}
	schema, err := f.service.CompileModel(ctx, shape(titleField, parent))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateCollection(ctx, content.Collection{Handle: "topics", Name: "Topics"}, schema); err != nil {
		t.Fatal(err)
	}
	term := func(slug, data string) content.Entry {
		return f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "topics", Slug: slug, Data: json.RawMessage(data)}))
	}
	root := term("root", `{"title": "Root"}`)
	child := term("child", `{"title": "Child", "parent": "`+root.ID+`"}`)
	leaf := term("leaf", `{"title": "Leaf", "parent": "`+child.ID+`"}`)
	move := func(e content.Entry, under string) error {
		e.Data = json.RawMessage(`{"title": "Moved", "parent": "` + under + `"}`)
		_, err := f.service.UpdateEntry(ctx, e)
		return err
	}
	for name, under := range map[string]string{"itself": root.ID, "its child": child.ID, "its grandchild": leaf.ID} {
		if err := move(root, under); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("under %s: %v, want ErrInvalid", name, err)
		}
	}
	if err := move(leaf, root.ID); err != nil {
		t.Errorf("a legal move: %v", err)
	}
	// A parent that is gone ends the walk.
	if err := f.service.DeleteEntry(ctx, "topics", root.ID, content.Confirmed()); err != nil {
		t.Fatal(err)
	}
	if err := move(leaf, child.ID); err != nil {
		t.Errorf("under an orphan: %v", err)
	}
}
