package content

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-06: a move that cannot be checked is not made.

var errDown = errors.New("the database is down")

// failing answers the collections but loses the lock and the entries.
type failing struct {
	Repository
	schema json.RawMessage
	broken string
}

func (f failing) Collection(context.Context, string) (Collection, error) {
	if f.broken == "collection" {
		return Collection{}, errDown
	}
	return Collection{Handle: "topics", SchemaVersion: 1}, nil
}

func (f failing) SchemaRevision(context.Context, string, int) (SchemaRevision, error) {
	return SchemaRevision{Schema: f.schema}, nil
}

func (f failing) LockSchemas(context.Context) (func(), error) {
	if f.broken == "lock" {
		return nil, errDown
	}
	return func() {}, nil
}

func (f failing) Entry(context.Context, string) (Entry, error) { return Entry{}, errDown }

func TestAMoveThatCannotBeCheckedIsRefused(t *testing.T) {
	schema, err := model.Compile(model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: []model.Field{
		{Key: ParentField, Type: model.Reference, To: []string{"topics"}},
	}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, broken := range []string{"collection", "lock", "entry"} {
		s := NewService(failing{schema: schema, broken: broken})
		moved := Entry{Collection: "topics", ID: "a", Data: json.RawMessage(`{"parent": "b"}`)}
		if _, err := s.guardTree(t.Context(), moved, nil); !errors.Is(err, errDown) {
			t.Errorf("without the %s: %v", broken, err)
		}
	}
}
