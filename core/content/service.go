package content

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/validation"
)

// ErrInvalid reports input the service refuses: a malformed collection, an invalid JSON Schema, or
// entry data that breaks its schema (errors.As the error to *validation.Error for the details).
var ErrInvalid = errors.New("invalid input")

// DefaultLocale is the locale of an entry created without one.
const DefaultLocale = "en"

var (
	slugPattern   = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	localePattern = regexp.MustCompile(`^[a-z]{2,3}(?:-[A-Za-z0-9]{2,8})*$`)
)

// Service is the single entry point to content: it validates every write against the collection's
// JSON Schema before handing it to the repository.
type Service struct {
	// files is the media library of the media fields; nil without one (SetFiles).
	files   Files
	repo    Repository
	cursors cursorSigner

	onChange  func(context.Context, Change)
	onLocales func(context.Context, Locales)
	guard     PublicationGuard
	refusals  Recorder
	// similar ranks related entries by likeness, after the terms they share; nil without one.
	similar RelatedRanker
	now     func() time.Time

	// trees serializes the writes that move an entry under another one.
	trees sync.Mutex

	// syncIndexes builds the indexes of indexed fields after a schema change (WithIndexSync); indexing
	// serializes the builds of this instance and building counts the running ones.
	syncIndexes bool
	indexing    sync.Mutex
	building    sync.WaitGroup

	mu      sync.RWMutex
	schemas map[schemaKey]compiledSchema // revisions are immutable, so compiled schemas never go stale
}

type compiledSchema struct {
	validator *validation.Schema
	fields    schemaFields
	model     model.Model
}

type schemaKey struct {
	collection string
	version    int
}

// Option configures a Service.
type Option func(*Service)

// WithCursorKey sets the secret that signs pagination cursors (ADR 0011). Every instance serving the
// same site needs the same key; without one, cursors are valid until the process restarts.
func WithCursorKey(key []byte) Option {
	return func(s *Service) { s.cursors = newCursorSigner(key) }
}

// WithClock sets the clock of the publication workflow, for tests.
func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// Change says what a write changed, for the caches that must forget it (ADR 0012).
type Change struct {
	Collection string
	// EntryID is empty when the whole collection changed: its URL pattern, its schema, its deletion,
	// or its creation.
	EntryID string
	// Slug and Locale are the entry's, after the write (empty for a delete): a page that looked for
	// them and found nothing is now wrong.
	Slug, Locale string
	// Group is the entry's translation group, "" when it has none: the pages of its translations name
	// it (ADR 0091).
	Group string
	// Listing is set when the entry went online or offline, or its published copy changed: the lists
	// of the collection are then wrong too.
	Listing bool
	// Action is what the write did, as the audit log names it ("entries.publish"); empty for a change
	// of the collection itself. Webhooks tell their receivers (ADR 0077).
	Action string
	// Offline is set when an entry that was online no longer is, whatever the action (archiving, for one).
	Offline bool
}

// WithOnChange registers a function called after each successful write, once the repository has
// committed it, never before: a purge that ran before the commit could let a concurrent request cache
// the old version again. It runs on the writer's goroutine, so it must be quick. Its context carries the
// writer's values without its cancellation: what has committed is told even if the writer went away.
func WithOnChange(f func(context.Context, Change)) Option {
	return func(s *Service) { s.onChange = f }
}

// PublicationGuard stands between a decision to publish, now or at t.PublishAt, and the change: it returns
// an error to refuse it, or calls publish once and returns its error. It runs inside the transaction,
// with the entry locked, on this goroutine.
type PublicationGuard func(ctx context.Context, e Entry, t Transition, publish func() error) error

// WithPublicationGuard sets the guard of publications.
func WithPublicationGuard(guard PublicationGuard) Option { return func(s *Service) { s.guard = guard } }

func (s *Service) changed(ctx context.Context, err error, c Change) error {
	if err == nil && s.onChange != nil {
		s.onChange(context.WithoutCancel(ctx), c)
	}
	return err
}

// NewService returns a Service storing content in repo.
func NewService(repo Repository, options ...Option) *Service {
	s := &Service{repo: repo, cursors: newCursorSigner(nil), now: time.Now, schemas: map[schemaKey]compiledSchema{}}
	for _, option := range options {
		option(s)
	}
	return s
}

// CreateCollection creates a collection whose entries must match schema (F-CONT-01). The schema
// becomes version 1. An empty sort mode means SortByDate.
func (s *Service) CreateCollection(ctx context.Context, c Collection, schema json.RawMessage) (Collection, error) {
	if c.Sort == "" {
		c.Sort = SortByDate
	}
	if c.Kind == KindMenu {
		if len(schema) > 0 {
			return Collection{}, fmt.Errorf("%w: a menu has fixed fields: give no schema", ErrInvalid)
		}
		schema = menuSchema
	}
	if err := checkCollection(c); err != nil {
		return Collection{}, err
	}
	if _, err := compile(schema); err != nil {
		return Collection{}, err
	}
	grants := defaultGrants(ctx, c)
	created, err := s.repo.CreateCollection(ctx, c, schema, grants, collectionEvent(ctx, "collection.create", c.Handle, grants))
	return created, s.schemaChanged(ctx, s.changed(ctx, err, Change{Collection: c.Handle}))
}

func checkCollection(c Collection) error {
	switch {
	case !slugPattern.MatchString(c.Handle):
		return fmt.Errorf("%w: handle %q must be a lowercase slug", ErrInvalid, c.Handle)
	case c.Name == "":
		return fmt.Errorf("%w: a collection needs a name", ErrInvalid)
	case c.Sort != SortByDate && c.Sort != SortManual && c.Sort != SortAsTree:
		return fmt.Errorf("%w: unknown sort mode %q", ErrInvalid, c.Sort)
	case c.Kind != KindEntries && c.Kind != KindGlobal && c.Kind != KindMenu:
		return fmt.Errorf("%w: unknown kind %q", ErrInvalid, c.Kind)
	case c.Kind.Single() && (c.URLPattern != "" || c.Classification):
		return fmt.Errorf("%w: a %s has no page of its own and holds no terms", ErrInvalid, c.Kind)
	case c.Kind.Single() && c.Related:
		return fmt.Errorf("%w: a %s has no related entries", ErrInvalid, c.Kind)
	}
	return nil
}

// UpdateCollection changes a collection's name, URL pattern, icon, sort mode and related entries; its handle and schema
// stay (ReviseSchema changes the schema). An empty sort mode keeps the stored one.
func (s *Service) UpdateCollection(ctx context.Context, c Collection) (Collection, error) {
	stored, err := s.repo.Collection(ctx, c.Handle)
	if err != nil {
		return Collection{}, err
	}
	c.Sort = cmp.Or(c.Sort, stored.Sort)
	c.Kind = stored.Kind // set when the collection is made
	if err := checkCollection(c); err != nil {
		return Collection{}, err
	}
	c.Classification = stored.Classification // set when the collection is made
	updated, err := s.repo.UpdateCollection(ctx, c, collectionEvent(ctx, "collection.update", c.Handle, nil))
	return updated, s.changed(ctx, err, Change{Collection: c.Handle})
}

// DeleteCollection deletes a collection and its schema history. It returns ErrConflict while the
// collection still has entries, so that deleting a collection never deletes content by surprise.
func (s *Service) DeleteCollection(ctx context.Context, handle string) error {
	err := s.repo.DeleteCollection(ctx, handle, collectionEvent(ctx, "collection.delete", handle, nil))
	return s.changed(ctx, err, Change{Collection: handle})
}

// CreateEntry validates e.Data against the collection's current schema and stores it as a draft.
func (s *Service) CreateEntry(ctx context.Context, e Entry) (Entry, error) {
	e.AuthorID = authorOf(ctx)
	if err := permit(ctx, e.Collection, capability.Create, e.AuthorID); err != nil {
		return Entry{}, err
	}
	if e.Locale == "" {
		languages, err := s.Locales(ctx)
		if err != nil {
			return Entry{}, err
		}
		e.Locale = languages.Default
	}
	e.Group = "" // only CreateTranslation puts an entry in a group
	if err := s.nameSingle(ctx, &e); err != nil {
		return Entry{}, err
	}
	if err := checkEntry(e); err != nil {
		return Entry{}, err
	}
	rules := rulesOf(ctx, e.Collection)
	var err error
	if e.Data, err = rules.merge(nil, e.Data); err != nil {
		return Entry{}, err
	}
	if e.Data, err = s.withDefaults(ctx, e.Collection, e.Data); err != nil {
		return Entry{}, err
	}
	version, err := s.validate(ctx, e.Collection, e.Data)
	if err == nil {
		err = s.checkReferences(ctx, e.Collection, nil, e.Data)
	}
	if err != nil {
		return Entry{}, rules.conceal(err)
	}
	e.SchemaVersion = version
	e.Status, e.Publication = Draft, Publication{}
	created, err := s.repo.CreateEntry(ctx, e, event(ctx, "entries.create", e.Collection, "", nil))
	return rules.entry(created), s.changed(ctx, err, Change{Collection: e.Collection, EntryID: created.ID, Slug: created.Slug, Locale: created.Locale, Action: "entries.create"})
}

// UpdateEntry replaces an entry's data, validated against the collection's current schema; the entry
// then records that version. An empty slug or locale keeps the stored one. The entry must belong to
// e.Collection: an ID never reaches an entry of another collection. Only the working copy changes:
// what is online stays until the entry is published again.
func (s *Service) UpdateEntry(ctx context.Context, e Entry) (Entry, error) {
	return s.update(ctx, e, RevisionUpdate, "entries.update", Expect{})
}

// UpdateEntryIf is UpdateEntry made conditional, in the statement that writes: it answers
// ErrConflict, and writes nothing, when the entry is not as expected.
func (s *Service) UpdateEntryIf(ctx context.Context, e Entry, expect Expect) (Entry, error) {
	return s.update(ctx, e, RevisionUpdate, "entries.update", expect)
}

func (s *Service) update(ctx context.Context, e Entry, reason, action string, expect Expect) (Entry, error) {
	stored, err := s.writable(ctx, e.Collection, e.ID)
	if err != nil {
		return Entry{}, err
	}
	e.Slug = cmp.Or(e.Slug, stored.Slug)
	e.Locale = cmp.Or(e.Locale, stored.Locale)
	if err := s.nameSingle(ctx, &e); err != nil {
		return Entry{}, err
	}
	if err := checkEntry(e); err != nil {
		return Entry{}, err
	}
	rules := rulesOf(ctx, e.Collection)
	if len(rules) > 0 {
		if e.Data, err = rules.merge(stored.Data, e.Data); err != nil {
			return Entry{}, err
		}
		// The values kept are those just read: a write in between must not be overwritten with them.
		expect.Revision = cmp.Or(expect.Revision, stored.Revision)
	}
	e.Data = keepAIMarks(stored.Data, e.Data)
	if err := checkLocks(ctx, stored.Data, e.Data); err != nil {
		return Entry{}, err
	}
	e.SchemaVersion, err = s.validate(ctx, e.Collection, e.Data)
	// A restored revision brings back the references it had, to entries deleted since included.
	if err == nil && reason != RevisionRestore {
		err = s.checkReferences(ctx, e.Collection, stored.Data, e.Data)
	}
	if err != nil {
		return Entry{}, rules.conceal(err)
	}
	e.TextChanged = false
	translations, err := s.sharedRewrites(ctx, &e, stored, expect)
	if err != nil {
		return Entry{}, rules.conceal(err)
	}
	unlock, err := s.guardTree(ctx, e, stored.Data)
	if err != nil {
		return Entry{}, rules.conceal(err)
	}
	defer unlock()
	updated, err := s.repo.UpdateEntry(ctx, e, reason, expect, event(ctx, action, e.Collection, e.ID, nil), translations...)
	for _, t := range translations {
		_ = s.changed(ctx, err, Change{Collection: e.Collection, EntryID: t.Entry.ID, Slug: t.Entry.Slug, Locale: t.Entry.Locale, Group: t.Entry.Group, Action: "entries.update"})
	}
	return rules.entry(updated), s.changed(ctx, err, Change{Collection: e.Collection, EntryID: e.ID, Slug: updated.Slug, Locale: updated.Locale, Group: updated.Group, Action: action})
}

func checkEntry(e Entry) error {
	if !slugPattern.MatchString(e.Slug) {
		return fmt.Errorf("%w: slug %q must be a lowercase slug", ErrInvalid, e.Slug)
	}
	if !localePattern.MatchString(e.Locale) {
		return fmt.Errorf("%w: locale %q is not a language tag", ErrInvalid, e.Locale)
	}
	return nil
}

// validate checks data against the collection's current schema and returns that schema's version.
func (s *Service) validate(ctx context.Context, collection string, data json.RawMessage) (int, error) {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return 0, err
	}
	schema, err := s.schema(ctx, c.Handle, c.SchemaVersion)
	if err != nil {
		return 0, err
	}
	// A menu and global content have no page, so no field of the core beside their own schema (ADR 0055).
	check := validateData
	if c.Kind.Single() {
		check = func(schema compiledSchema, data json.RawMessage) error { return schema.validator.Validate(data) }
	}
	if err := check(schema, data); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return c.SchemaVersion, nil
}

func (s *Service) schema(ctx context.Context, collection string, version int) (compiledSchema, error) {
	key := schemaKey{collection, version}
	s.mu.RLock()
	schema, ok := s.schemas[key]
	s.mu.RUnlock()
	if ok {
		return schema, nil
	}
	revision, err := s.repo.SchemaRevision(ctx, collection, version)
	if err != nil {
		return compiledSchema{}, err
	}
	if schema, err = newCompiled(revision.Schema); err != nil {
		return compiledSchema{}, err
	}
	s.mu.Lock()
	s.schemas[key] = schema
	s.mu.Unlock()
	return schema, nil
}

// currentFields returns the fields of a collection's current schema.
func (s *Service) currentFields(ctx context.Context, collection string) (schemaFields, error) {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return schemaFields{}, err
	}
	schema, err := s.schema(ctx, c.Handle, c.SchemaVersion)
	return schema.fields, err
}

// newCompiled prepares everything the service reads of a schema. The model of a recorded schema is
// already expanded by nothing: its field sets are inlined in the properties, so it is expanded here
// from the fields the schema was compiled with.
func newCompiled(raw json.RawMessage) (compiledSchema, error) {
	validator, err := compile(raw)
	if err != nil {
		return compiledSchema{}, err
	}
	fields, expanded := newSchemaFields(raw), model.Expanded(raw)
	fields.indexed = indexedKeys(expanded, fields)
	return compiledSchema{validator: validator, fields: fields, model: expanded}, nil
}

func compile(schema json.RawMessage) (*validation.Schema, error) {
	compiled, err := validation.Compile(schema)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return compiled, nil
}

// Collection returns the collection with the given handle.
func (s *Service) Collection(ctx context.Context, handle string) (Collection, error) {
	return s.repo.Collection(ctx, handle)
}

// Collections lists every collection, by handle.
func (s *Service) Collections(ctx context.Context) ([]Collection, error) {
	return s.repo.Collections(ctx)
}

// Entry returns an entry of a collection. An entry of another collection is ErrNotFound, so that a
// caller allowed to read one collection cannot read another one's entries by ID; so is another
// author's entry for a caller who reads its own only. A caller limited to published content gets the
// published copy. Fields hidden from the caller are left out.
func (s *Service) Entry(ctx context.Context, collection, id string) (Entry, error) {
	e, err := s.entry(ctx, collection, id)
	return rulesOf(ctx, collection).entry(e), err
}

// entry is Entry with every field, for the writes that keep what the caller may not see. It never
// leaves the service.
func (s *Service) entry(ctx context.Context, collection, id string) (Entry, error) {
	read := s.repo.Entry
	if PublishedOnly(ctx) {
		read = s.repo.PublishedEntry
	}
	e, err := read(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	if author := ownReads(ctx, collection); e.Collection != collection || (author != "" && e.AuthorID != author) {
		return Entry{}, ErrNotFound
	}
	return e, nil
}

// Page is one page of entries.
type Page struct {
	Entries []Entry
	// Fields are the fields the entries were asked with; Entries are already projected on them.
	Fields Fields
	// Next is the cursor of the next page, "" on the last page.
	Next string
	// Resolve is what the page was asked to compute beyond the stored data.
	Resolve Resolve
	// Included are the entries the include parameter asked for, each once, as the caller may read them.
	Included []Entry
}

// Entries lists the entries of a collection matching the ADR 0011 query parameters. A malformed query
// returns a *QueryError (ErrInvalidQuery) listing every problem. A caller limited to published content
// gets published copies only.
func (s *Service) Entries(ctx context.Context, collection string, p QueryParams) (Page, error) {
	return s.entries(ctx, collection, p, p.Published || PublishedOnly(ctx))
}

// PublishedEntries lists the published copies of a collection's entries: what the public sees.
func (s *Service) PublishedEntries(ctx context.Context, collection string, p QueryParams) (Page, error) {
	return s.entries(ctx, collection, p, true)
}

func (s *Service) entries(ctx context.Context, collection string, p QueryParams, published bool) (Page, error) {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return Page{}, err
	}
	compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
	if err != nil {
		return Page{}, err
	}
	fields := compiled.fields
	rules := rulesOf(ctx, collection)
	fields = fields.without(rules.hidden())
	relations, relationsFailed := s.relationsReader(ctx)
	q, projection, err := parseQuery(collection, c.Sort, fields, relations, p, s.cursors)
	if failed := relationsFailed(); failed != nil {
		return Page{}, failed
	}
	if err != nil {
		return Page{}, err
	}
	q.Published, q.AuthorID = published, ownReads(ctx, collection)
	q.Offset = max(p.Offset, 0)
	size := q.Limit
	q.Limit++ // one more entry tells whether there is a next page
	entries, err := s.repo.FindEntries(ctx, q)
	if err != nil {
		return Page{}, err
	}
	page := Page{Fields: projection, Resolve: q.Resolve}
	if len(entries) > size {
		entries = entries[:size]
		page.Next = s.cursors.encode(q.Sort, entries[size-1])
	}
	if len(q.Include) > 0 {
		// From the entries as stored, before the sparse fieldset takes the references out.
		if page.Included, err = s.included(ctx, q.Include, entries, published); err != nil {
			return Page{}, err
		}
	}
	for _, e := range entries {
		page.Entries = append(page.Entries, projection.Project(rules.entry(e)))
	}
	return page, nil
}

// Fields parses a sparse fieldset (ADR 0011) for the entries of a collection.
func (s *Service) Fields(ctx context.Context, collection, raw string) (Fields, error) {
	fields, err := s.currentFields(ctx, collection)
	if err != nil {
		return Fields{}, err
	}
	problems := &QueryError{}
	projection := parseFields(raw, fields.without(rulesOf(ctx, collection).hidden()), problems)
	return projection, problems.orNil()
}

// DeleteEntry soft-deletes an entry of a collection, which also takes it offline. An entry others
// point to is ErrReferenced until the deletion is Confirmed (F-CONT-08).
func (s *Service) DeleteEntry(ctx context.Context, collection, id string, options ...DeleteOption) error {
	e, err := s.workingCopy(ctx, collection, id)
	if err != nil {
		return err
	}
	if err := permit(ctx, collection, capability.Delete, e.AuthorID); err != nil {
		return err
	}
	if err := s.checkReferenced(ctx, collection, id, options); err != nil {
		return err
	}
	err = s.repo.DeleteEntry(ctx, id, event(ctx, "entries.delete", collection, id, nil))
	return s.changed(ctx, err, Change{Collection: collection, EntryID: id, Group: e.Group, Listing: true, Action: "entries.delete"})
}
