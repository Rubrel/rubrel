package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-CONT-06, ADR-0050: in a collection whose "parent" field is a single reference to the
// collection itself, the entries form a tree, so no entry may end up above itself.

// ParentField is the key that makes a collection a tree.
const ParentField = "parent"

// maxTreeDepth bounds the walk to the root.
const maxTreeDepth = 100

func parentOf(data json.RawMessage) string {
	object, _ := decodeObject(data)
	parent, _ := object[ParentField].(string)
	return parent
}

// ParentOf is the ID of the entry e is placed under in a tree, "" at the root.
func ParentOf(e Entry) string { return parentOf(e.Data) }

func isTree(m model.Model, collection string) bool {
	return slices.ContainsFunc(allFields(m), func(f model.Field) bool {
		return f.Key == ParentField && f.Type == model.Reference && !f.Multiple && slices.Equal(f.To, []string{collection})
	})
}

// guardTree refuses to move an entry under itself or one of its descendants. The returned function
// releases the lock that keeps two moves from closing a loop between them; call it after the write.
func (s *Service) guardTree(ctx context.Context, e Entry, stored json.RawMessage) (func(), error) {
	parent := parentOf(e.Data)
	if parent == "" || parent == parentOf(stored) {
		return func() {}, nil
	}
	fields, err := s.currentModel(ctx, e.Collection)
	if err != nil || !isTree(fields, e.Collection) {
		return func() {}, err
	}
	// The mutex first: at most one connection of this instance waits for the database lock.
	s.trees.Lock()
	unlock, err := s.repo.LockSchemas(ctx)
	if err != nil {
		s.trees.Unlock()
		return nil, err
	}
	release := func() {
		unlock()
		s.trees.Unlock()
	}
	if err := s.checkAncestors(ctx, e.ID, parent); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func (s *Service) checkAncestors(ctx context.Context, id, parent string) error {
	for range maxTreeDepth {
		if parent == id {
			break
		}
		above, err := s.repo.Entry(ctx, parent)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if parent = parentOf(above.Data); parent == "" {
			return nil
		}
	}
	return fmt.Errorf("%w: %w", ErrInvalid, &validation.Error{Fields: []validation.FieldError{{
		Path: "/" + ParentField, Code: "cycle", Message: "an entry cannot be placed under itself"}}})
}
