package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/validation"
)

// Library is one media library of the site, with the blueprint of the metadata its files carry
// (F-MED-02, ADR 0090). The blueprint is made of the same fields as a content model, compiled into the
// JSON Schema that validates each file's Data: no second field format exists.
type Library struct {
	Handle string
	Name   string
	// Fields is the blueprint, empty for a library without metadata of its own.
	Fields []model.Field
	// Schema is compiled from Fields, nil when there are none.
	Schema    json.RawMessage
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Filter is what a smart collection looks for: the filters of the library's list, kept under a name.
type Filter struct {
	Search     string `json:"q,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Library    string `json:"library,omitempty"`
	Expiring   bool   `json:"expiring,omitempty"`
	Duplicates bool   `json:"duplicates,omitempty"`
}

// SavedSearch is a smart collection (F-MED-05): it holds no file, so it is always up to date.
type SavedSearch struct {
	ID        string
	Name      string
	Filter    Filter
	CreatedBy string
	CreatedAt time.Time
}

// Bounds of libraries and smart collections.
const (
	MaxLibraries       = 50
	MaxSavedSearches   = 200
	maxBlueprintFields = 40
	maxNameLength      = 100
)

var handlePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// blueprintTypes are the field types a file's metadata may use: those with one plain value. A reference
// or a file would need the integrity checks entries have; groups and blocks have no form here.
var blueprintTypes = []model.Type{
	model.Text, model.Textarea, model.Number, model.Boolean, model.Date, model.DateTime, model.Select, model.Color,
}

// managesModel checks that the caller may change blueprints: the permission that changes content models.
func managesModel(ctx context.Context) error {
	return holds(ctx, capability.Permission{Resource: "schema", Action: capability.Manage})
}

// CanManageLibraries tells a surface whether to offer the changes CreateLibrary and its kin check.
func (s *Service) CanManageLibraries(ctx context.Context) bool { return managesModel(ctx) == nil }

// Libraries lists the media libraries, by name.
func (s *Service) Libraries(ctx context.Context) ([]Library, error) {
	if err := permitSurvey(ctx); err != nil {
		return nil, err
	}
	return s.repo.Libraries(ctx)
}

// Library returns one library, for a caller who may read the media library.
func (s *Service) Library(ctx context.Context, handle string) (Library, error) {
	if err := permitSurvey(ctx); err != nil {
		return Library{}, err
	}
	return s.repo.Library(ctx, handle)
}

// HasLibrary answers ErrInvalid when there is no library of that handle, so that an upload front end can
// refuse a file before receiving it. It says nothing else of the library.
func (s *Service) HasLibrary(ctx context.Context, handle string) error {
	_, err := s.repo.Library(ctx, handle)
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%w: there is no library %q", ErrInvalid, handle)
	}
	return err
}

// compile checks a library's name and blueprint and compiles the schema.
func compile(l Library) (Library, error) {
	l.Name = strings.TrimSpace(l.Name)
	switch {
	case !handlePattern.MatchString(l.Handle) || len(l.Handle) > 40:
		return l, fmt.Errorf("%w: the handle must be a lowercase slug of at most 40 characters", ErrInvalid)
	case l.Name == "" || utf8.RuneCountInString(l.Name) > maxNameLength:
		return l, fmt.Errorf("%w: a library needs a name of at most %d characters", ErrInvalid, maxNameLength)
	case len(l.Fields) > maxBlueprintFields:
		return l, fmt.Errorf("%w: a blueprint holds at most %d fields", ErrInvalid, maxBlueprintFields)
	}
	for _, f := range l.Fields {
		if !slices.Contains(blueprintTypes, f.Type) || f.Multiple || f.When != nil || f.Indexed {
			return l, fmt.Errorf("%w: field %q: a file's metadata takes single values of the types %v, always shown", ErrInvalid, f.Key, blueprintTypes)
		}
	}
	l.Schema = nil
	if len(l.Fields) == 0 {
		return l, nil
	}
	schema, err := model.Compile(model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: l.Fields}}}, nil)
	if err != nil {
		return l, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if _, err := validation.Compile(schema); err != nil {
		return l, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	l.Schema = schema
	return l, nil
}

// CreateLibrary adds a media library (F-MED-02).
func (s *Service) CreateLibrary(ctx context.Context, l Library) (Library, error) {
	if err := managesModel(ctx); err != nil {
		return Library{}, err
	}
	l, err := compile(l)
	if err != nil {
		return Library{}, err
	}
	all, err := s.repo.Libraries(ctx)
	if err != nil {
		return Library{}, err
	}
	if len(all) >= MaxLibraries {
		return Library{}, fmt.Errorf("%w: a site holds at most %d libraries", ErrInvalid, MaxLibraries)
	}
	return s.repo.CreateLibrary(ctx, l, event(ctx, "asset_libraries.create", l.Handle, nil))
}

// UpdateLibrary renames a library or changes its blueprint. The values files already hold stay as they
// are: they are checked against the new blueprint the next time they are saved.
func (s *Service) UpdateLibrary(ctx context.Context, l Library) (Library, error) {
	if err := managesModel(ctx); err != nil {
		return Library{}, err
	}
	l, err := compile(l)
	if err != nil {
		return Library{}, err
	}
	return s.repo.UpdateLibrary(ctx, l, event(ctx, "asset_libraries.update", l.Handle, nil))
}

// DeleteLibrary removes an empty library. The default one stays: it takes the files no other was named for.
func (s *Service) DeleteLibrary(ctx context.Context, handle string) error {
	if err := managesModel(ctx); err != nil {
		return err
	}
	if handle == DefaultLibrary {
		return fmt.Errorf("%w: it takes the files no other was named for", ErrKept)
	}
	return s.repo.DeleteLibrary(ctx, handle, event(ctx, "asset_libraries.delete", handle, nil))
}

// metadata checks the values of a file against its library's blueprint.
func (s *Service) metadata(ctx context.Context, library string, data json.RawMessage) error {
	l, err := s.repo.Library(ctx, library)
	if err != nil {
		return err
	}
	if l.Schema == nil {
		return fmt.Errorf("%w: the library %q has no metadata fields", ErrInvalid, l.Name)
	}
	schema, err := validation.Compile(l.Schema)
	if err != nil {
		return err
	}
	if err := schema.Validate(data); err != nil {
		var broken *validation.Error
		if errors.As(err, &broken) {
			return fmt.Errorf("%w: %w", ErrInvalid, broken)
		}
		return err
	}
	return nil
}

// SavedSearches lists the smart collections, by name.
func (s *Service) SavedSearches(ctx context.Context) ([]SavedSearch, error) {
	if err := permitSurvey(ctx); err != nil {
		return nil, err
	}
	return s.repo.SavedSearches(ctx)
}

// SaveSearch keeps a search of the library under a name, for everyone who may read it. It takes the
// permission to update every file: a smart collection is shared.
func (s *Service) SaveSearch(ctx context.Context, name string, f Filter) (SavedSearch, error) {
	if err := permit(ctx, capability.Update, ""); err != nil {
		return SavedSearch{}, err
	}
	name = strings.TrimSpace(name)
	switch {
	case name == "" || utf8.RuneCountInString(name) > maxNameLength:
		return SavedSearch{}, fmt.Errorf("%w: a smart collection needs a name of at most %d characters", ErrInvalid, maxNameLength)
	// The kinds a player takes narrow a picker, not a saved search, whose contract lists these two.
	case f.Kind != "" && f.Kind != KindImage && f.Kind != KindFile:
		return SavedSearch{}, fmt.Errorf("%w: unknown kind %q", ErrInvalid, f.Kind)
	case utf8.RuneCountInString(f.Search) > maxSearchLength || utf8.RuneCountInString(f.Library) > maxNameLength:
		return SavedSearch{}, fmt.Errorf("%w: the search is too long", ErrInvalid)
	}
	all, err := s.repo.SavedSearches(ctx)
	if err != nil {
		return SavedSearch{}, err
	}
	if len(all) >= MaxSavedSearches {
		return SavedSearch{}, fmt.Errorf("%w: at most %d smart collections", ErrInvalid, MaxSavedSearches)
	}
	search := SavedSearch{Name: name, Filter: f, CreatedBy: actorOf(ctx).ID}
	return s.repo.CreateSavedSearch(ctx, search, event(ctx, "asset_searches.create", "", map[string]any{"name": name}))
}

// DeleteSearch removes a smart collection; its files are untouched.
func (s *Service) DeleteSearch(ctx context.Context, id string) error {
	if err := permit(ctx, capability.Update, ""); err != nil {
		return err
	}
	return s.repo.DeleteSavedSearch(ctx, id, event(ctx, "asset_searches.delete", id, nil))
}
