package content

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sync"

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
	repo Repository

	mu      sync.RWMutex
	schemas map[schemaKey]*validation.Schema // revisions are immutable, so compiled schemas never go stale
}

type schemaKey struct {
	collection string
	version    int
}

// NewService returns a Service storing content in repo.
func NewService(repo Repository) *Service {
	return &Service{repo: repo, schemas: map[schemaKey]*validation.Schema{}}
}

// CreateCollection creates a collection whose entries must match schema (F-CONT-01). The schema
// becomes version 1. An empty sort mode means SortByDate.
func (s *Service) CreateCollection(ctx context.Context, c Collection, schema json.RawMessage) (Collection, error) {
	if c.Sort == "" {
		c.Sort = SortByDate
	}
	if err := checkCollection(c); err != nil {
		return Collection{}, err
	}
	if _, err := compile(schema); err != nil {
		return Collection{}, err
	}
	return s.repo.CreateCollection(ctx, c, schema)
}

func checkCollection(c Collection) error {
	switch {
	case !slugPattern.MatchString(c.Handle):
		return fmt.Errorf("%w: handle %q must be a lowercase slug", ErrInvalid, c.Handle)
	case c.Name == "":
		return fmt.Errorf("%w: a collection needs a name", ErrInvalid)
	case c.Sort != SortByDate && c.Sort != SortManual && c.Sort != SortAsTree:
		return fmt.Errorf("%w: unknown sort mode %q", ErrInvalid, c.Sort)
	}
	return nil
}

// ReviseSchema publishes a new version of a collection's schema. basedOn is the version the change
// was made from: if the schema changed since, it returns ErrConflict (F-CONT-09). Existing entries
// keep the version they were written with.
func (s *Service) ReviseSchema(ctx context.Context, collection string, basedOn int, schema json.RawMessage) (SchemaRevision, error) {
	if _, err := compile(schema); err != nil {
		return SchemaRevision{}, err
	}
	return s.repo.AddSchemaRevision(ctx, collection, basedOn, schema)
}

// RevertSchema undoes schema changes by publishing version `to` again as a new version, so the
// history keeps every step (F-CONT-09).
func (s *Service) RevertSchema(ctx context.Context, collection string, basedOn, to int) (SchemaRevision, error) {
	old, err := s.repo.SchemaRevision(ctx, collection, to)
	if err != nil {
		return SchemaRevision{}, err
	}
	return s.repo.AddSchemaRevision(ctx, collection, basedOn, old.Schema)
}

// CreateEntry validates e.Data against the collection's current schema and stores it as a draft.
func (s *Service) CreateEntry(ctx context.Context, e Entry) (Entry, error) {
	if e.Locale == "" {
		e.Locale = DefaultLocale
	}
	if err := checkEntry(e); err != nil {
		return Entry{}, err
	}
	version, err := s.validate(ctx, e.Collection, e.Data)
	if err != nil {
		return Entry{}, err
	}
	e.SchemaVersion = version
	e.Status = "draft"
	return s.repo.CreateEntry(ctx, e)
}

// UpdateEntry replaces an entry's data, validated against the collection's current schema; the entry
// then records that version. An empty slug or locale keeps the stored one.
func (s *Service) UpdateEntry(ctx context.Context, e Entry) (Entry, error) {
	stored, err := s.repo.Entry(ctx, e.ID)
	if err != nil {
		return Entry{}, err
	}
	e.Collection = stored.Collection
	e.Slug = cmp.Or(e.Slug, stored.Slug)
	e.Locale = cmp.Or(e.Locale, stored.Locale)
	if err := checkEntry(e); err != nil {
		return Entry{}, err
	}
	if e.SchemaVersion, err = s.validate(ctx, e.Collection, e.Data); err != nil {
		return Entry{}, err
	}
	return s.repo.UpdateEntry(ctx, e)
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
	if err := schema.Validate(data); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return c.SchemaVersion, nil
}

func (s *Service) schema(ctx context.Context, collection string, version int) (*validation.Schema, error) {
	key := schemaKey{collection, version}
	s.mu.RLock()
	schema, ok := s.schemas[key]
	s.mu.RUnlock()
	if ok {
		return schema, nil
	}
	revision, err := s.repo.SchemaRevision(ctx, collection, version)
	if err != nil {
		return nil, err
	}
	if schema, err = compile(revision.Schema); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.schemas[key] = schema
	s.mu.Unlock()
	return schema, nil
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

// SchemaRevisions lists every version of a collection's schema, oldest first.
func (s *Service) SchemaRevisions(ctx context.Context, collection string) ([]SchemaRevision, error) {
	return s.repo.SchemaRevisions(ctx, collection)
}

// Entry returns the entry with the given ID.
func (s *Service) Entry(ctx context.Context, id string) (Entry, error) {
	return s.repo.Entry(ctx, id)
}

// Entries lists the entries of a collection, newest first.
func (s *Service) Entries(ctx context.Context, collection string) ([]Entry, error) {
	return s.repo.Entries(ctx, collection)
}

// DeleteEntry soft-deletes an entry.
func (s *Service) DeleteEntry(ctx context.Context, id string) error {
	return s.repo.DeleteEntry(ctx, id)
}
