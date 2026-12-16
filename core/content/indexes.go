package content

import (
	"context"
	"log/slog"
	"slices"

	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-05, ADR-0078: a field marked "indexed" gets a database index, so entries can be sorted
// on it and the sort stays fast on large collections.

// IndexedField names a data field the database indexes: a top-level scalar field of a collection that
// its model marks as indexed.
type IndexedField struct {
	Collection, Field string
}

// indexedKeys lists the indexed fields of a model that entries can be sorted on: top-level fields,
// whatever the blueprint that holds them, whose schema type is one single scalar. A group, a repeater,
// a reference list or a field of a group is not a value the database can put in order.
func indexedKeys(m model.Model, f schemaFields) map[string]bool {
	out := map[string]bool{}
	for _, b := range m.Blueprints {
		for _, field := range b.Fields {
			if !field.Indexed {
				continue
			}
			switch kind, _ := f.kind(field.Key); kind {
			case KindString, KindNumber, KindInteger, KindBoolean:
				out[field.Key] = true
			}
		}
	}
	return out
}

// IndexedFields lists the fields the current schemas of every collection index, in a stable order.
func (s *Service) IndexedFields(ctx context.Context) ([]IndexedField, error) {
	collections, err := s.repo.Collections(ctx)
	if err != nil {
		return nil, err
	}
	var out []IndexedField
	for _, c := range collections {
		compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
		if err != nil {
			return nil, err
		}
		for _, name := range sortedKeys(compiled.fields.indexed) {
			out = append(out, IndexedField{Collection: c.Handle, Field: name})
		}
	}
	slices.SortFunc(out, func(a, b IndexedField) int {
		if a.Collection != b.Collection {
			return compareStrings(a.Collection, b.Collection)
		}
		return compareStrings(a.Field, b.Field)
	})
	return out, nil
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// SyncIndexes makes the database hold the indexes of the indexed fields of every collection, and no
// other: the missing ones are built without blocking writes, the ones of fields no longer indexed are
// dropped. It is idempotent and takes as long as the biggest index takes to build. A sort on an
// indexed field is correct before its index exists; the index only makes it fast.
func (s *Service) SyncIndexes(ctx context.Context) error {
	wanted, err := s.IndexedFields(ctx)
	if err != nil {
		return err
	}
	s.indexing.Lock()
	defer s.indexing.Unlock()
	return s.repo.SyncIndexes(ctx, wanted)
}

// WithIndexSync makes the service build the indexes in the background after each schema change, so
// that saving a schema never waits for an index. Call WaitIndexes to wait for them.
func WithIndexSync() Option { return func(s *Service) { s.syncIndexes = true } }

// BuildIndexes starts the background build of the indexes of every collection now, as a schema change
// does: for the server at start, which finds the ones a restored backup or a failed build left out. It
// does nothing without WithIndexSync.
func (s *Service) BuildIndexes(ctx context.Context) { _ = s.schemaChanged(ctx, nil) }

// WaitIndexes returns when the background builds started so far are over.
func (s *Service) WaitIndexes() { s.building.Wait() }

// schemaChanged builds the indexes the new schema asks for, after a successful write of a schema.
func (s *Service) schemaChanged(ctx context.Context, err error) error {
	if err != nil || !s.syncIndexes {
		return err
	}
	background := context.WithoutCancel(ctx)
	s.building.Add(1)
	go func() {
		defer s.building.Done()
		// The caller of a schema change holds the schema lock until it returns: building an index waits for
		// every transaction that started before it, so it starts once that lock has been let go.
		if unlock, err := s.repo.LockSchemas(background); err == nil {
			unlock()
		}
		if err := s.SyncIndexes(background); err != nil {
			slog.Error("indexes of indexed fields not synchronized", "error", err)
		}
	}()
	return nil
}
