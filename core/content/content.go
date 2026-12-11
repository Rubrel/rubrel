// Package content stores collections and their entries (F-CONT-01, F-CONT-09, ADR 0002 and 0003).
//
// A collection owns a versioned JSON Schema; every entry is a JSON document validated against the
// schema version current when it was written, and records that version. Storage sits behind the
// Repository interface; every surface (admin, API, MCP) goes through the Service, never the repository.
package content

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	// ErrNotFound reports a collection, schema version or entry that does not exist.
	ErrNotFound = errors.New("not found")
	// ErrConflict reports a duplicate handle or slug, or a write based on a schema version that is
	// no longer current (someone else changed the schema first).
	ErrConflict = errors.New("conflict")
)

// SortMode is how the entries of a collection are ordered (F-CONT-01).
type SortMode string

const (
	SortByDate SortMode = "date"
	SortManual SortMode = "manual"
	SortAsTree SortMode = "tree"
)

// Collection is a kind of content, such as "articles". Its fields are described by its JSON Schema.
type Collection struct {
	// Handle is the collection's unique slug, used in URLs and APIs.
	Handle string
	Name   string
	// URLPattern is where entries are published, such as "/blog/{slug}"; empty when not routable.
	URLPattern string
	Icon       string
	Sort       SortMode
	// SchemaVersion is the current version of the collection's schema, starting at 1.
	SchemaVersion int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// SchemaRevision is one immutable version of a collection's JSON Schema. Revisions are never
// rewritten or deleted: undoing a change publishes an older schema as a new revision (F-CONT-09).
type SchemaRevision struct {
	Collection string
	Version    int
	Schema     json.RawMessage
	CreatedAt  time.Time
}

// Entry is one piece of content in a collection; its fields live in Data as a JSON object.
type Entry struct {
	ID         string
	Collection string
	// SchemaVersion is the schema version Data was validated against when the entry was written.
	SchemaVersion int
	Slug          string
	Locale        string
	// Status is "draft" until the publishing workflow (F-EDIT-03) changes it.
	Status    string
	Data      json.RawMessage
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Repository stores collections, schema revisions and entries. It does not validate: the Service does.
type Repository interface {
	// CreateCollection stores a collection with its first schema revision (version 1).
	CreateCollection(ctx context.Context, c Collection, schema json.RawMessage) (Collection, error)
	Collection(ctx context.Context, handle string) (Collection, error)
	Collections(ctx context.Context) ([]Collection, error)
	// UpdateCollection stores the name and settings of an existing collection.
	UpdateCollection(ctx context.Context, c Collection) (Collection, error)
	// DeleteCollection deletes a collection with its schema history, or returns ErrConflict while it
	// still has entries.
	DeleteCollection(ctx context.Context, handle string) error

	// AddSchemaRevision stores schema as version current+1, provided the current version is still
	// basedOn; otherwise it returns ErrConflict, so concurrent edits never overwrite each other.
	AddSchemaRevision(ctx context.Context, collection string, basedOn int, schema json.RawMessage) (SchemaRevision, error)
	SchemaRevision(ctx context.Context, collection string, version int) (SchemaRevision, error)
	// SchemaRevisions lists every version of a collection's schema, oldest first.
	SchemaRevisions(ctx context.Context, collection string) ([]SchemaRevision, error)

	// CreateEntry and UpdateEntry return ErrConflict when e.SchemaVersion is no longer the
	// collection's current version, so no entry is written against an outdated schema.
	CreateEntry(ctx context.Context, e Entry) (Entry, error)
	UpdateEntry(ctx context.Context, e Entry) (Entry, error)
	Entry(ctx context.Context, id string) (Entry, error)
	// FindEntries lists at most q.Limit entries of an existing collection matching q, in q.Sort order
	// with the entry ID breaking ties, starting after q.After.
	FindEntries(ctx context.Context, q EntryQuery) ([]Entry, error)
	// DeleteEntry soft-deletes an entry: it disappears from reads but stays in the table.
	DeleteEntry(ctx context.Context, id string) error
}
