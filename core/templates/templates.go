// Package templates lets an entry start from something other than a blank page (F-EDIT-02, ADR 0080).
//
// A template is the data of an entry kept to start others from: field values, and a block document
// whose blocks may be locked. Three ship with the product (an article, a landing page, a FAQ) and
// work on any collection with a block document; the others are saved from an entry by people who hold
// templates.manage, and belong to the collection they were saved from. A template is applied by the
// editor, which fills a new entry's own fields from it: nothing here knows a collection's model, and
// the entry is validated like any other when it is created.
package templates

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Document is the key of a template's data that holds its block document: a shipped template cannot
// know the key of the collection's own field, so the editor puts it where the collection has one.
const Document = "$document"

// Template is what a new entry may start from.
type Template struct {
	// ID is the identifier of a saved template; a shipped one has its key instead.
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Shipped     bool            `json:"shipped"`
	Data        json.RawMessage `json:"data"`
	CreatedAt   time.Time       `json:"created_at,omitzero"`
}

//go:embed shipped/*.json
var shippedFS embed.FS

// Shipped returns the templates that come with the product, by name.
func Shipped() ([]Template, error) { return readShipped(shippedFS) }

func readShipped(fsys fs.FS) ([]Template, error) {
	files, _ := fs.Glob(fsys, "shipped/*.json") // the pattern is fixed and well formed
	var all []Template
	for _, file := range files {
		raw, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, err
		}
		var t struct {
			Key, Name, Description string
			Data                   json.RawMessage
		}
		if err := json.Unmarshal(raw, &t); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		all = append(all, Template{ID: t.Key, Name: t.Name, Description: t.Description, Shipped: true, Data: t.Data})
	}
	slices.SortFunc(all, func(a, b Template) int { return strings.Compare(a.Name, b.Name) })
	return all, nil
}

// Store keeps the saved templates. A collection that does not exist is permission.ErrNotFound.
type Store interface {
	Templates(ctx context.Context, collection string) ([]Template, error)
	// Save keeps a template of the collection with the audit line of it, in one transaction. A name
	// already used by the collection replaces nothing: permission.ErrConflict.
	Save(ctx context.Context, collection, createdBy string, t Template, e audit.Event) (Template, error)
	Delete(ctx context.Context, id string, e audit.Event) error
	// Start is the template new entries of the collection start from, "" for none.
	Start(ctx context.Context, collection string) (string, error)
	SetStart(ctx context.Context, collection, template string, e audit.Event) error
	// Record appends a line of the audit log: a refusal.
	Record(ctx context.Context, e audit.Event) error
}

// Service lists, saves and deletes templates for signed-in people.
type Service struct {
	Store Store
	// Entry returns the data of an entry as the caller may read it: the fields the caller may not read
	// are not in a template.
	Entry func(ctx context.Context, collection, id string) (json.RawMessage, error)
}

// Manage is the permission that saves and deletes templates, and changes the blocks they lock
// (ADR 0080, amending ADR 0013).
var Manage = capability.Permission{Resource: "templates", Action: capability.Manage}

const (
	maxName        = 80
	maxDescription = 300
)

// List returns the templates a person may start a new entry of the collection from: the shipped ones,
// then the saved ones. A person who may not create entries of it is told it does not exist.
func (s *Service) List(ctx context.Context, by auth.Session, collection string) ([]Template, error) {
	if !by.Principal.Allows(capability.Permission{Resource: "entries", Qualifier: collection, Action: capability.Create}) {
		return nil, fmt.Errorf("collection: %w", permission.ErrNotFound)
	}
	all, err := Shipped()
	if err != nil {
		return nil, err
	}
	saved, err := s.Store.Templates(ctx, collection)
	return append(all, saved...), err
}

// Start is the template that new entries of a collection start from unless their author chooses another,
// among those a person may use: "" for a blank page, and once the template was deleted.
func (s *Service) Start(ctx context.Context, collection string, usable []Template) (string, error) {
	id, err := s.Store.Start(ctx, collection)
	if err != nil || !has(usable, id) {
		return "", err
	}
	return id, nil
}

// SetStart chooses the template that new entries of a collection start from, "" for a blank page.
func (s *Service) SetStart(ctx context.Context, by auth.Session, collection, id string) error {
	if err := s.allow(ctx, by, "templates.start", collection); err != nil {
		return err
	}
	all, err := Shipped()
	if err != nil {
		return err
	}
	saved, err := s.Store.Templates(ctx, collection)
	if err != nil {
		return err
	}
	if id != "" && !has(append(all, saved...), id) {
		return fmt.Errorf("%w: the collection has no such template", permission.ErrInvalid)
	}
	e := audit.New(ctx, by.Principal.AuditActor(), "templates.start", collection)
	e.Detail, _ = json.Marshal(map[string]string{"template": id}) // strings always encode
	return s.Store.SetStart(ctx, collection, id, e)
}

func has(all []Template, id string) bool {
	return slices.ContainsFunc(all, func(t Template) bool { return t.ID == id })
}

func (s *Service) allow(ctx context.Context, by auth.Session, name, target string) error {
	if scope, ok := by.Principal.Scope(Manage); ok && scope == permission.All {
		return nil
	}
	e := audit.New(ctx, by.Principal.AuditActor(), name, target)
	e.Detail, _ = json.Marshal(map[string]string{"outcome": "refused", "reason": "permission"}) // strings always encode
	err := fmt.Errorf("%s required: %w", Manage, permission.ErrForbidden)
	if lost := s.Store.Record(context.WithoutCancel(ctx), e); lost != nil {
		return fmt.Errorf("%w: %w", err, lost)
	}
	return err
}

func check(name, description string) error {
	switch {
	case strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > maxName:
		return fmt.Errorf("%w: the name takes 1 to %d characters", permission.ErrInvalid, maxName)
	case utf8.RuneCountInString(description) > maxDescription:
		return fmt.Errorf("%w: the description takes at most %d characters", permission.ErrInvalid, maxDescription)
	}
	return nil
}

// SaveEntry keeps an entry's data as a template of its collection.
func (s *Service) SaveEntry(ctx context.Context, by auth.Session, collection, entryID, name, description string) (Template, error) {
	name = strings.TrimSpace(name)
	if err := s.allow(ctx, by, "templates.save", collection); err != nil {
		return Template{}, err
	}
	if err := check(name, description); err != nil {
		return Template{}, err
	}
	data, err := s.Entry(ctx, collection, entryID)
	if err != nil {
		return Template{}, err
	}
	e := audit.New(ctx, by.Principal.AuditActor(), "templates.save", collection)
	e.Detail, _ = json.Marshal(map[string]string{"name": name, "entry": entryID}) // strings always encode
	return s.Store.Save(ctx, collection, by.Principal.UserID(), Template{Name: name, Description: description, Data: data}, e)
}

// Delete forgets a saved template; a shipped one cannot be deleted.
func (s *Service) Delete(ctx context.Context, by auth.Session, id string) error {
	if err := s.allow(ctx, by, "templates.delete", id); err != nil {
		return err
	}
	return s.Store.Delete(ctx, id, audit.New(ctx, by.Principal.AuditActor(), "templates.delete", id))
}
