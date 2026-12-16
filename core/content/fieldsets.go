package content

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-03, F-CONT-09, ADR-0050: a field set is a definition of its own. Changing it publishes
// a new schema for every collection that includes it, all or nothing.

// StoredFieldSet is a field set as the repository keeps it.
type StoredFieldSet struct {
	Handle, Name string
	Version      int
	Schema       json.RawMessage
}

// FieldSet is a group of fields that blueprints include.
type FieldSet struct {
	Handle, Name string
	Version      int
	Fields       []model.Field
}

// FieldSetChange is the next version of a field set.
type FieldSetChange struct {
	BasedOn int
	Name    string
	Fields  []model.Field
}

// FieldSets lists the field sets by handle.
func (s *Service) FieldSets(ctx context.Context) ([]FieldSet, error) {
	stored, err := s.repo.FieldSets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]FieldSet, len(stored))
	for i, f := range stored {
		out[i] = FieldSet{Handle: f.Handle, Name: f.Name, Version: f.Version,
			Fields: model.Read(f.Schema).Blueprint("").Fields}
	}
	return out, nil
}

func (s *Service) sets(ctx context.Context) (model.Sets, error) {
	all, err := s.FieldSets(ctx)
	out := model.Sets{}
	for _, f := range all {
		out[f.Handle] = f.Fields
	}
	return out, err
}

// setSchema checks the fields of a set on their own; a set includes no other set.
func setSchema(name string, fields []model.Field) (json.RawMessage, error) {
	if name == "" {
		return nil, fmt.Errorf("%w: a field set needs a name", ErrInvalid)
	}
	schema, err := model.Compile(model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: fields}}}, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return schema, nil
}

// CreateFieldSet adds a field set.
func (s *Service) CreateFieldSet(ctx context.Context, set FieldSet) (FieldSet, error) {
	if !slugPattern.MatchString(set.Handle) {
		return FieldSet{}, fmt.Errorf("%w: handle %q must be a lowercase slug", ErrInvalid, set.Handle)
	}
	schema, err := setSchema(set.Name, set.Fields)
	if err != nil {
		return FieldSet{}, err
	}
	set.Version = 1
	stored := StoredFieldSet{Handle: set.Handle, Name: set.Name, Version: 1, Schema: schema}
	return set, s.repo.CreateFieldSet(ctx, stored, audit.New(ctx, actorOf(ctx), "fieldset.create", set.Handle))
}

// DeleteFieldSet removes a field set no collection includes.
func (s *Service) DeleteFieldSet(ctx context.Context, handle string) error {
	unlock, err := s.repo.LockSchemas(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	users, err := s.includers(ctx, handle)
	if err != nil {
		return err
	}
	if len(users) > 0 {
		return fmt.Errorf("%w: the collection %q includes this field set", ErrInvalid, users[0].collection)
	}
	return s.repo.DeleteFieldSet(ctx, handle, audit.New(ctx, actorOf(ctx), "fieldset.delete", handle))
}

type includer struct {
	collection string
	version    int
	source     model.Model
}

// includers lists the collections whose current model includes a field set.
func (s *Service) includers(ctx context.Context, set string) ([]includer, error) {
	collections, err := s.repo.Collections(ctx)
	if err != nil {
		return nil, err
	}
	var out []includer
	for _, c := range collections {
		revision, err := s.repo.SchemaRevision(ctx, c.Handle, c.SchemaVersion)
		if err != nil {
			return nil, err
		}
		if source := model.Read(revision.Schema); slices.Contains(source.SetsUsed(), set) {
			out = append(out, includer{c.Handle, c.SchemaVersion, source})
		}
	}
	return out, nil
}

// ReviseFieldSet publishes a new version of a field set and of every collection that includes it. A
// change that would lose data in any of them is refused (ErrDataLoss): rename or drop the data in the
// collections first. A dry run only reports the impact.
func (s *Service) ReviseFieldSet(ctx context.Context, handle string, c FieldSetChange, dryRun bool) (Impact, error) {
	schema, err := setSchema(c.Name, c.Fields)
	if err != nil {
		return Impact{}, err
	}
	unlock, err := s.repo.LockSchemas(ctx)
	if err != nil {
		return Impact{}, err
	}
	defer unlock()
	sets, err := s.sets(ctx)
	if err != nil {
		return Impact{}, err
	}
	if _, ok := sets[handle]; !ok {
		return Impact{}, ErrNotFound
	}
	sets[handle] = c.Fields
	users, err := s.includers(ctx, handle)
	if err != nil {
		return Impact{}, err
	}
	impact := &Impact{}
	changes := []SchemaChange{{
		Kind: FieldSetDefinition, Handle: handle, Name: c.Name, BasedOn: c.BasedOn, Schema: schema,
		Event: audit.New(ctx, actorOf(ctx), "fieldset.update", handle),
	}}
	for _, user := range users {
		compiled, err := model.Compile(user.source, sets)
		if err != nil {
			return Impact{}, fmt.Errorf("%w: in collection %q: %w", ErrInvalid, user.collection, err)
		}
		change, err := s.collectionChange(ctx, user.collection, user.version, compiled, nil, impact)
		if err != nil {
			return Impact{}, err
		}
		changes = append(changes, change)
	}
	if _, err := s.apply(ctx, changes, impact, dryRun); err != nil || dryRun {
		return *impact, err
	}
	for _, user := range users {
		_ = s.changed(ctx, nil, Change{Collection: user.collection, Listing: impact.Entries > 0})
	}
	return *impact, s.schemaChanged(ctx, nil)
}
