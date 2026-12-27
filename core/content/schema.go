package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-01, F-CONT-09, ADR-0003, ADR-0050: every schema change goes through changeSchemas.

// The copies of an entry a schema change reviews.
const (
	WorkingCopy   = "working"
	PublishedCopy = "published"
	ScheduledCopy = "scheduled"
)

// StoredCopy is one stored version of an entry's data.
type StoredCopy struct {
	EntryID, Slug string
	Copy          string
	// Trashed entries are rewritten by a migration but never stop a change.
	Trashed bool
	Data    json.RawMessage
}

// Rename is a field that changed its key: the restrictions of roles follow it.
type Rename struct{ From, To string }

// SchemaChange is the next revision of one definition.
type SchemaChange struct {
	Kind   DefinitionKind
	Handle string
	// Name, when set, renames the definition.
	Name string
	// BasedOn is the version the change was made from; 0 creates the definition.
	BasedOn int
	// Schema is the next version; nil changes the settings only.
	Schema json.RawMessage
	// Settings, when set, replace those of a collection.
	Settings *Collection
	// Grants are what the default roles receive on a collection the change creates.
	Grants  []RoleGrant
	Renames []Rename
	Event   audit.Event
	// Review is called with every stored copy of the collection's entries; what it returns replaces
	// the copy, nil leaves it.
	Review func(StoredCopy) json.RawMessage
}

// DefinitionKind tells the definitions apart.
type DefinitionKind string

// The kinds of definition.
const (
	CollectionDefinition DefinitionKind = "collection"
	FieldSetDefinition   DefinitionKind = "fieldset"
)

var errDryRun = errors.New("dry run")

// Definition is a collection's schema as an administrator edits it.
type Definition struct {
	Version int
	// Source is the model as written, field sets by reference.
	Source model.Model
	// Fields is the model entries follow, field sets expanded.
	Fields model.Model
}

// Definition returns the model of a collection's current schema.
func (s *Service) Definition(ctx context.Context, collection string) (Definition, error) {
	revision, err := s.CurrentSchema(ctx, collection)
	if err != nil {
		return Definition{}, err
	}
	source := model.Read(revision.Schema)
	compiled, err := s.schema(ctx, collection, revision.Version)
	return Definition{Version: revision.Version, Source: source, Fields: compiled.model}, err
}

// CompileModel returns the JSON Schema of a model.
func (s *Service) CompileModel(ctx context.Context, m model.Model) (json.RawMessage, error) {
	var sets model.Sets
	if len(m.SetsUsed()) > 0 {
		var err error
		if sets, err = s.sets(ctx); err != nil {
			return nil, err
		}
	}
	schema, err := model.Compile(m, sets)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return schema, nil
}

// ModelChange is a new model: what to publish, from which version, with which migrations.
type ModelChange struct {
	BasedOn    int
	Model      model.Model
	Migrations []Migration
}

// ReviseModel publishes a new version of a collection's model.
func (s *Service) ReviseModel(ctx context.Context, collection string, c ModelChange) (SchemaRevision, error) {
	revision, _, err := s.reviseModel(ctx, collection, c, false)
	return revision, err
}

// PreviewModel tells what ReviseModel would do to the stored entries, without doing it. The impact
// of a refused change carries its problems and no error.
func (s *Service) PreviewModel(ctx context.Context, collection string, c ModelChange) (Impact, error) {
	_, impact, err := s.reviseModel(ctx, collection, c, true)
	return impact, err
}

func (s *Service) reviseModel(ctx context.Context, collection string, c ModelChange, dryRun bool) (SchemaRevision, Impact, error) {
	unlock, err := s.repo.LockSchemas(ctx)
	if err != nil {
		return SchemaRevision{}, Impact{}, err
	}
	defer unlock()
	schema, err := s.CompileModel(ctx, c.Model)
	if err != nil {
		return SchemaRevision{}, Impact{}, err
	}
	return s.changeSchema(ctx, collection, c.BasedOn, schema, c.Migrations, dryRun)
}

// ReviseSchema publishes a new version of a collection's schema. basedOn is the version the change
// was made from: if the schema changed since, it returns ErrConflict. A change that would lose data
// is refused (ErrDataLoss) unless the migrations say what becomes of it (F-CONT-09).
func (s *Service) ReviseSchema(ctx context.Context, collection string, basedOn int, schema json.RawMessage, ops ...Migration) (SchemaRevision, error) {
	if err := s.checkRecordedModel(ctx, schema); err != nil {
		return SchemaRevision{}, err
	}
	unlock, err := s.repo.LockSchemas(ctx)
	if err != nil {
		return SchemaRevision{}, err
	}
	defer unlock()
	revision, _, err := s.changeSchema(ctx, collection, basedOn, schema, ops, false)
	return revision, err
}

// checkRecordedModel refuses a schema that carries a model it was not compiled from: the forms follow
// the model and validation follows the schema, so the two must say the same.
func (s *Service) checkRecordedModel(ctx context.Context, schema json.RawMessage) error {
	given, ok := decodeObject(schema)
	if !ok || given[model.Keyword] == nil {
		return nil
	}
	compiled, err := s.CompileModel(ctx, model.Read(schema))
	if err != nil {
		return err
	}
	if built, _ := decodeObject(compiled); !reflect.DeepEqual(built, given) {
		return fmt.Errorf("%w: the schema does not match its %s: change one or remove the other", ErrInvalid, model.Keyword)
	}
	return nil
}

// RevertSchema undoes schema changes by publishing the model of version `to` again as a new version,
// so the history keeps every step (F-CONT-09). It is guarded like any other change.
func (s *Service) RevertSchema(ctx context.Context, collection string, basedOn, to int, ops ...Migration) (SchemaRevision, error) {
	unlock, err := s.repo.LockSchemas(ctx)
	if err != nil {
		return SchemaRevision{}, err
	}
	defer unlock()
	old, err := s.repo.SchemaRevision(ctx, collection, to)
	if err != nil {
		return SchemaRevision{}, err
	}
	schema := old.Schema
	// A field set may have changed since: the old model takes its current fields.
	if m := model.Read(old.Schema); len(m.SetsUsed()) > 0 {
		if schema, err = s.CompileModel(ctx, m); err != nil {
			return SchemaRevision{}, err
		}
	}
	revision, _, err := s.changeSchema(ctx, collection, basedOn, schema, ops, false)
	return revision, err
}

func (s *Service) changeSchema(ctx context.Context, collection string, basedOn int, schema json.RawMessage, ops []Migration, dryRun bool) (SchemaRevision, Impact, error) {
	impact := &Impact{}
	change, err := s.collectionChange(ctx, collection, basedOn, schema, ops, impact)
	if err != nil {
		return SchemaRevision{}, Impact{}, err
	}
	revisions, err := s.apply(ctx, []SchemaChange{change}, impact, dryRun)
	if err != nil || dryRun {
		return SchemaRevision{}, *impact, err
	}
	return revisions[0], *impact, s.schemaChanged(ctx, s.changed(ctx, nil, Change{Collection: collection, Listing: impact.Entries > 0}))
}

// apply stores the changes unless a review refused one, or nothing at all for a dry run.
func (s *Service) apply(ctx context.Context, changes []SchemaChange, impact *Impact, dryRun bool) ([]SchemaRevision, error) {
	revisions, err := s.repo.ApplySchema(ctx, changes, func() error {
		switch {
		case dryRun:
			return errDryRun
		case impact.Refused > 0:
			return &DataLossError{Impact: *impact}
		}
		return nil
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	return revisions, err
}

// collectionChange prepares the next revision of a collection, reviewing its entries into impact.
func (s *Service) collectionChange(ctx context.Context, collection string, basedOn int, schema json.RawMessage, ops []Migration, impact *Impact) (SchemaChange, error) {
	if err := checkMigrations(ops); err != nil {
		return SchemaChange{}, err
	}
	after, err := newCompiled(schema)
	if err != nil {
		return SchemaChange{}, err
	}
	if err := s.refuseFixed(ctx, collection); err != nil {
		return SchemaChange{}, err
	}
	before, err := s.schema(ctx, collection, basedOn)
	if errors.Is(err, ErrNotFound) {
		if _, err := s.repo.Collection(ctx, collection); err != nil {
			return SchemaChange{}, err
		}
		return SchemaChange{}, ErrConflict
	}
	if err != nil {
		return SchemaChange{}, err
	}
	change := SchemaChange{
		Kind: CollectionDefinition, Handle: collection, BasedOn: basedOn, Schema: schema,
		Event:  audit.New(ctx, actorOf(ctx), "schema.update", collection),
		Review: reviewer{collection: collection, before: before, after: after, ops: ops, impact: impact}.review,
	}
	for _, op := range ops {
		if op.Op == RenameField && before.fields.hasTopLevel(op.Field) {
			change.Renames = append(change.Renames, Rename{From: op.Field, To: op.To})
		}
	}
	return change, nil
}

// SchemaRevisions lists every version of a collection's schema, oldest first.
func (s *Service) SchemaRevisions(ctx context.Context, collection string) ([]SchemaRevision, error) {
	return s.repo.SchemaRevisions(ctx, collection)
}

// CurrentSchema returns the current revision of a collection's schema.
func (s *Service) CurrentSchema(ctx context.Context, collection string) (SchemaRevision, error) {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return SchemaRevision{}, err
	}
	return s.repo.SchemaRevision(ctx, c.Handle, c.SchemaVersion)
}

// withDefaults gives a new entry the defaults of the fields it does not name (F-CONT-05), so that the
// API, MCP and the admin create the same entry.
func (s *Service) withDefaults(ctx context.Context, collection string, data json.RawMessage) (json.RawMessage, error) {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return nil, err
	}
	compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
	if err != nil {
		return nil, err
	}
	given, ok := decodeObject(data)
	if !ok {
		return data, nil // validation says what is wrong with it
	}
	blueprint, _ := given[model.BlueprintKey].(string)
	added := false
	for _, f := range compiled.model.Blueprint(blueprint).Fields {
		if _, named := given[f.Key]; !named && len(f.Default) > 0 {
			given[f.Key], added = f.Default, true
		}
	}
	if !added {
		return data, nil
	}
	return json.Marshal(given)
}
