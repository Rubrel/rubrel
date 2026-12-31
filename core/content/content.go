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

	"github.com/rubrel/rubrel/core/audit"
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
	// Classification marks a collection of terms that others point to (F-CONT-06): it decides what the
	// default roles receive on it. Set at creation.
	Classification bool
	// Kind tells a collection of entries from global content and from a menu (F-CONT-07, ADR 0055).
	// Set at creation.
	Kind Kind
	// Related turns on related entries (F-RECH-03, ADR 0093): the pages and the API then show the entries
	// close to each one.
	Related bool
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
	// AuthorKind and AuthorID name who published the version, as in the audit log.
	AuthorKind, AuthorID string
}

// Entry is one piece of content in a collection; its fields live in Data as a JSON object.
type Entry struct {
	ID         string
	Collection string
	// SchemaVersion is the schema version Data was validated against when the entry was written.
	SchemaVersion int
	Slug          string
	Locale        string
	// Status is where the working copy stands in the publication workflow (F-EDIT-03).
	Status    string
	Data      json.RawMessage
	CreatedAt time.Time
	UpdatedAt time.Time
	// AuthorID is the user who created the entry, for the own scope of permissions.
	AuthorID string
	// Revision numbers the working copy (F-EDIT-04).
	Revision    int
	Publication Publication
	// Position places the entry in a manual collection, from 1; NoPosition until someone does.
	Position int
	// Group is shared by the entries that translate each other (ADR 0091), "" for an entry that was
	// never translated.
	Group string
	// Outdated is set on a translation whose source got new text after it (ADR 0103).
	Outdated bool
	// TextChanged says, of an entry to write, that a translated field changes with it.
	TextChanged bool
	// Suggestion names the AI suggestion a write applies: its revision is then written by AI (F-IA-04),
	// while the audit log names the person who approved it. Never read back.
	Suggestion string
}

// NoPosition is the position of an entry nobody placed: it comes after the placed ones (F-CONT-01).
const NoPosition = 2147483647

// Expect is what a write requires of the entry as it is when it lands: the repository checks it in the
// statement that writes, so nothing can change in between. Zero fields require nothing.
type Expect struct {
	// Status is the workflow status the entry must be in, such as Draft for a write by AI.
	Status string
	// Revision is the revision the caller read.
	Revision int
}

// Event is the audit line of a write.
type Event = audit.Event

// Repository stores collections, schema revisions and entries. It does not validate: the Service does.
type Repository interface {
	// Locales reads the languages of the site, the zero value when none were chosen; SaveLocales stores
	// them with the audit event.
	Locales(ctx context.Context) (Locales, error)
	SaveLocales(ctx context.Context, l Locales, ev audit.Event) error
	// LocaleUse says in which languages there are entries.
	LocaleUse(ctx context.Context) (LocaleUse, error)
	// Translations lists the entries of the translation groups, by language; their published copies
	// when published is set.
	Translations(ctx context.Context, groups []string, published bool) ([]Entry, error)

	// CreateCollection stores a collection with its first schema revision (version 1).
	// The default roles receive their grants and the event is recorded in the same transaction.
	CreateCollection(ctx context.Context, c Collection, schema json.RawMessage, grants []RoleGrant, ev audit.Event) (Collection, error)
	Collection(ctx context.Context, handle string) (Collection, error)
	Collections(ctx context.Context) ([]Collection, error)
	// UpdateCollection stores the name and settings of an existing collection.
	UpdateCollection(ctx context.Context, c Collection, ev audit.Event) (Collection, error)
	// DeleteCollection deletes a collection with its schema history, or returns ErrConflict while it
	// still has entries.
	DeleteCollection(ctx context.Context, handle string, ev audit.Event) error

	// LockSchemas keeps schema changes one at a time until the returned function is called.
	LockSchemas(ctx context.Context) (func(), error)
	// ApplySchema stores the next revision of each definition, all or none. It locks them, returns
	// ErrConflict when one is no longer at its BasedOn version, hands every stored copy of their
	// entries to Review and then asks decide: an error from it stores nothing and is returned.
	ApplySchema(ctx context.Context, changes []SchemaChange, decide func() error) ([]SchemaRevision, error)
	SchemaRevision(ctx context.Context, collection string, version int) (SchemaRevision, error)
	// SchemaRevisions lists every version of a collection's schema, oldest first.
	SchemaRevisions(ctx context.Context, collection string) ([]SchemaRevision, error)

	// Every write of an entry records its revision and appends its audit event in the same
	// transaction. CreateEntry and UpdateEntry return ErrConflict when e.SchemaVersion is no longer the
	// collection's current version, so no entry is written against an outdated schema. They only
	// write the working copy: the status and the published copy stay. UpdateEntry also returns
	// ErrConflict when the entry is not as expected.
	//
	// CreateEntry puts an entry that has a Group in it, and the entry the group is named after with it.
	// UpdateEntry also writes the rewrites of its translations, all or none: ErrConflict when one is no
	// longer at the revision it was read at.
	CreateEntry(ctx context.Context, e Entry, ev audit.Event) (Entry, error)
	UpdateEntry(ctx context.Context, e Entry, reason string, expect Expect, ev audit.Event, translations ...Rewrite) (Entry, error)
	Entry(ctx context.Context, id string) (Entry, error)
	// PublishedEntry returns the published copy of an entry, or ErrNotFound while it is offline.
	PublishedEntry(ctx context.Context, id string) (Entry, error)
	// ChangeEntry locks an entry, hands it to change and stores the status and publication that
	// change returns, with its audit event. A new PublishedRevision copies that revision online;
	// ErrConflict reports that another entry is online at its slug.
	ChangeEntry(ctx context.Context, id string, change func(Entry) (Entry, audit.Event, error)) (Entry, error)
	// DueEntries lists the entries with a publication or unpublishing planned at or before now.
	DueEntries(ctx context.Context, now time.Time) ([]string, error)
	// SaveAutosave stores the author's autosave of an entry, replacing the previous one; only the
	// first one is audited.
	SaveAutosave(ctx context.Context, id string, r Revision, ev audit.Event) (Revision, error)
	// Revisions lists at most limit revisions numbered below before (0 for all), newest first.
	Revisions(ctx context.Context, id string, before, limit int) ([]Revision, error)
	Revision(ctx context.Context, id string, number int) (Revision, error)
	// FindEntries lists at most q.Limit entries of an existing collection matching q, in q.Sort order
	// with the entry ID breaking ties, starting after q.After.
	FindEntries(ctx context.Context, q EntryQuery) ([]Entry, error)
	// PlaceEntries gives the entries of a collection the positions 1, 2, 3... in the order of ids, all
	// or none, with its audit event. An ID the collection does not hold is ErrNotFound.
	PlaceEntries(ctx context.Context, collection string, ids []string, ev audit.Event) error
	// SyncIndexes makes the database hold the indexes of the wanted fields and no other index of the
	// kind: it creates the missing ones without blocking writes and drops the others (ADR 0078).
	SyncIndexes(ctx context.Context, wanted []IndexedField) error
	// FieldSets lists the field sets by handle; CreateFieldSet and DeleteFieldSet record the event.
	FieldSets(ctx context.Context) ([]StoredFieldSet, error)
	CreateFieldSet(ctx context.Context, set StoredFieldSet, event audit.Event) error
	DeleteFieldSet(ctx context.Context, handle string, event audit.Event) error
	// EntryCollections describes the existing entries among ids, by ID.
	EntryCollections(ctx context.Context, ids []string) (map[string]Referrer, error)
	// Referrers lists at most limit entries, id aside, whose working or published copy contains one of
	// the documents, with their total number.
	Referrers(ctx context.Context, within []Containment, id string, limit int) ([]Referrer, int, error)
	// EntriesByID reads the entries with these IDs that exist, published copies when published is set,
	// in no particular order.
	EntriesByID(ctx context.Context, ids []string, published bool) ([]Entry, error)
	// TranslationGroups returns the translation group of each entry that exists among ids: its own ID for
	// an entry that was never translated.
	TranslationGroups(ctx context.Context, ids []string) (map[string]string, error)
	// RankByTerms ranks the entries of q.Entry's collection and language by how many of q.Terms they
	// hold in one of q.TermFields, the most first, then the newest change. The translations of a term
	// count as one term.
	RankByTerms(ctx context.Context, q RelatedQuery) ([]RelatedMatch, error)
	// DeleteEntry soft-deletes an entry: it disappears from reads but stays in the table.
	DeleteEntry(ctx context.Context, id string, ev audit.Event) error
}
