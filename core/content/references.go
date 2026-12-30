package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-CONT-08, ADR-0050: references are entry IDs in the data. A write checks the ones it adds,
// "used in" is read from the entries themselves, and deleting a referenced entry asks first.

// ErrReferenced reports the deletion of an entry that others point to, without confirmation; errors.As
// to *ReferencedError for their number.
var ErrReferenced = errors.New("the entry is referenced")

// ReferencedError counts the entries pointing to the one to delete.
type ReferencedError struct{ Count int }

func (e *ReferencedError) Error() string {
	return fmt.Sprintf("%s by %d entries", ErrReferenced, e.Count)
}

// Is makes errors.Is(err, ErrReferenced) true.
func (e *ReferencedError) Is(target error) bool { return target == ErrReferenced }

// Containment finds the entries of a collection whose data contains a document.
type Containment struct {
	Collection string
	Document   json.RawMessage
}

// Referrer is an entry that points to another one.
type Referrer struct {
	Collection, ID, Slug, Title, AuthorID string
}

// Usage is where an entry is used: the entries the caller may read, and how many more there are.
type Usage struct {
	Entries []Referrer
	Others  int
}

// reference is one ID held by the data: of an entry of the collections a reference field names, or of
// a file of the media library.
type reference struct {
	path string
	id   string
	to   []string
	// media is the field when it holds files, nil when it points to entries.
	media *model.Field
}

// holdsIDs reports whether a value of f is the ID of an entry or of a file.
func holdsIDs(f model.Field) bool { return f.Type == model.Reference || f.Type == model.Media }

func referenceAt(f model.Field, path, id string) reference {
	if f.Type == model.Media {
		return reference{path: path, id: id, to: []string{"media", f.Accept}, media: &f}
	}
	return reference{path: path, id: id, to: f.To}
}

// referencesIn collects the references of a value shaped by fields.
func referencesIn(fields []model.Field, data map[string]any, parent string) []reference {
	var out []reference
	for _, f := range fields {
		path := parent + "/" + f.Key
		switch value := data[f.Key].(type) {
		case string:
			if holdsIDs(f) {
				out = append(out, referenceAt(f, path, value))
			}
		case map[string]any:
			out = append(out, referencesIn(f.Fields, value, path)...)
		case []any:
			out = append(out, referencesInList(f, value, path)...)
		}
	}
	return out
}

func referencesInList(f model.Field, list []any, path string) []reference {
	var out []reference
	for i, item := range list {
		at := path + "/" + strconv.Itoa(i)
		if id, ok := item.(string); ok && holdsIDs(f) {
			out = append(out, referenceAt(f, at, id))
		}
		if object, ok := item.(map[string]any); ok {
			out = append(out, referencesIn(f.Fields, object, at)...)
		}
	}
	return out
}

// held identifies a reference together with where its field points, so that an ID moved to a field
// with other targets is checked again.
func (r reference) held() string { return strings.Join(r.to, ",") + " " + r.id }

// checkReferences refuses a write that adds a reference to an entry that does not exist, is not of a
// collection the field names, or that the caller may not read. References already stored stay.
func (s *Service) checkReferences(ctx context.Context, collection string, stored, next json.RawMessage) error {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return err
	}
	referencesOf, err := s.referenceReader(ctx, c)
	if err != nil {
		return err
	}
	held := map[string]bool{}
	before, _ := decodeObject(stored)
	for _, r := range referencesOf(before) {
		held[r.held()] = true
	}
	after, _ := decodeObject(next)
	added := slices.DeleteFunc(referencesOf(after), func(r reference) bool { return held[r.held()] })
	if len(added) == 0 {
		return nil
	}
	// The collections a menu may link to, or a pin name, change over time: they are set on what is new only.
	if slices.ContainsFunc(added, func(r reference) bool { return r.to == nil }) {
		targets, err := s.targetsOf(ctx, c)
		if err != nil {
			return err
		}
		for i := range added {
			if added[i].to == nil {
				added[i].to = targets
			}
		}
	}
	invalid := &validation.Error{}
	if err := s.checkEntries(ctx, added, invalid); err != nil {
		return err
	}
	if err := s.checkFiles(ctx, added, invalid); err != nil {
		return err
	}
	if len(invalid.Fields) > 0 {
		return fmt.Errorf("%w: %w", ErrInvalid, invalid)
	}
	return nil
}

// referenceReader returns how the references of a collection's data are found: by the fields of its
// model and the entries pinned as related, or, for a menu, by its links.
func (s *Service) referenceReader(ctx context.Context, c Collection) (func(map[string]any) []reference, error) {
	if c.Kind == KindMenu {
		return func(data map[string]any) []reference { return menuReferences(data["items"], "/items") }, nil
	}
	compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
	return func(data map[string]any) []reference {
		return append(referencesIn(compiled.model.Blueprint(blueprintOf(data)).Fields, data, ""), pinReferences(data)...)
	}, err
}

// targetsOf lists the collections that the references of c which name none may point to: the entries
// with a page for a menu, any entry for a pin.
func (s *Service) targetsOf(ctx context.Context, c Collection) ([]string, error) {
	if c.Kind == KindMenu {
		return s.linkable(ctx)
	}
	return s.collectionsWhere(ctx, func(Collection) bool { return true })
}

// checkEntries refuses the references that name no entry the field and the caller allow.
func (s *Service) checkEntries(ctx context.Context, added []reference, invalid *validation.Error) error {
	var ids []string
	for _, r := range added {
		if r.media == nil {
			ids = append(ids, r.id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := s.repo.EntryCollections(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range added {
		target, ok := found[r.id]
		if r.media == nil && (!ok || !slices.Contains(r.to, target.Collection) || !readable(ctx, target.Collection, target.AuthorID)) {
			invalid.Fields = append(invalid.Fields, validation.FieldError{Path: r.path, Code: "reference",
				Message: "no such entry in the collections this field points to"})
		}
	}
	return nil
}

// File says what a media field needs to know of a file.
type File struct{ Image bool }

// Files finds a file of the media library the caller of ctx may read; false when there is none.
type Files func(ctx context.Context, id string) (File, bool, error)

// SetFiles gives the service the media library that media fields point to (ADR 0049). It is set once,
// while the server is assembled. Without it, no file can be added to an entry.
func (s *Service) SetFiles(files Files) { s.files = files }

// checkFiles refuses the media values that name no file the caller may read, or a file of another
// kind than the field takes.
func (s *Service) checkFiles(ctx context.Context, added []reference, invalid *validation.Error) error {
	for _, r := range added {
		if r.media == nil {
			continue
		}
		var file File
		found := false
		if s.files != nil {
			var err error
			if file, found, err = s.files(ctx, r.id); err != nil {
				return err
			}
		}
		switch {
		case !found:
			invalid.Fields = append(invalid.Fields, validation.FieldError{Path: r.path, Code: "media",
				Message: "no such file in the media library"})
		case r.media.Accept == model.AcceptImage && !file.Image:
			invalid.Fields = append(invalid.Fields, validation.FieldError{Path: r.path, Code: "media",
				Message: "this field takes images only"})
		}
	}
	return nil
}

func blueprintOf(data map[string]any) string {
	key, _ := data[model.BlueprintKey].(string)
	return key
}

func readable(ctx context.Context, collection, authorID string) bool {
	return !PublishedOnly(ctx) && permit(ctx, collection, capability.Read, authorID) == nil
}

// currentModel returns the fields of a collection's current schema, field sets expanded.
func (s *Service) currentModel(ctx context.Context, collection string) (model.Model, error) {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return model.Model{}, err
	}
	compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
	return compiled.model, err
}

// referencing builds, for every field that may point to an entry of target, the document its data
// contains when it points to id. A field the caller may not read is marked hidden.
func (s *Service) referencing(ctx context.Context, target, id string) (seen, hidden []Containment, err error) {
	collections, err := s.repo.Collections(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range collections {
		compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
		if err != nil {
			return nil, nil, err
		}
		if c.Kind == KindMenu {
			seen = append(seen, menuContainments(c.Handle, id)...)
			continue
		}
		unreadable := HiddenFields(ctx, c.Handle)
		add := func(field string, found ...Containment) {
			if slices.Contains(unreadable, field) {
				hidden = append(hidden, found...)
			} else {
				seen = append(seen, found...)
			}
		}
		if c.Related {
			add(RelatedField, pinContainment(c.Handle, id))
		}
		for _, f := range allFields(compiled.model) {
			add(f.Key, within(c.Handle, f, target, id)...)
		}
	}
	return seen, hidden, nil
}

func allFields(m model.Model) []model.Field {
	var out []model.Field
	for _, b := range m.Blueprints {
		out = append(out, b.Fields...)
	}
	return out
}

func within(collection string, f model.Field, target, id string) []Containment {
	var out []Containment
	for _, document := range containments(f, target, id) {
		raw, _ := json.Marshal(document) // strings, maps and slices always encode
		out = append(out, Containment{Collection: collection, Document: raw})
	}
	return out
}

func containments(f model.Field, target, id string) []map[string]any {
	wrap := func(value any) map[string]any { return map[string]any{f.Key: value} }
	var out []map[string]any
	if f.Type == model.Reference && slices.Contains(f.To, target) {
		if f.Multiple {
			return []map[string]any{wrap([]any{id})}
		}
		return []map[string]any{wrap(id)}
	}
	for _, nested := range f.Fields {
		for _, inner := range containments(nested, target, id) {
			if f.Type == model.Repeater {
				out = append(out, wrap([]any{inner}))
			} else {
				out = append(out, wrap(inner))
			}
		}
	}
	return out
}

// ReferenceField is a field of a collection that points to the entries of another: the way a term is
// attached to content (F-CONT-06).
type ReferenceField struct {
	Collection, Key string
	Multiple        bool
}

// ReferenceFields lists the top-level reference fields, over every collection of entries, that may
// point to an entry of target. A field inside a group or a repeater is not listed: a term page lists what
// is tagged at the top of an entry. It reads the schemas only, so it is the renderer's to call, not a
// way to learn what a caller may read.
func (s *Service) ReferenceFields(ctx context.Context, target string) ([]ReferenceField, error) {
	collections, err := s.repo.Collections(ctx)
	if err != nil {
		return nil, err
	}
	var out []ReferenceField
	for _, c := range collections {
		if c.Kind.Single() {
			continue
		}
		compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
		if err != nil {
			return nil, err
		}
		for _, f := range allFields(compiled.model) {
			found := ReferenceField{Collection: c.Handle, Key: f.Key, Multiple: f.Multiple}
			if f.Type == model.Reference && slices.Contains(f.To, target) && !slices.Contains(out, found) {
				out = append(out, found)
			}
		}
	}
	return out, nil
}

// maxReferrers bounds the list of where an entry is used; the rest is counted with the others.
const maxReferrers = 100

// UsedIn lists the entries whose working or published copy points to an entry (F-CONT-08). It takes
// the permission to read the entry.
func (s *Service) UsedIn(ctx context.Context, collection, id string) (Usage, error) {
	if PublishedOnly(ctx) {
		return Usage{}, ErrForbidden
	}
	e, err := s.entry(ctx, collection, id)
	if err == nil {
		err = permit(ctx, collection, capability.Read, e.AuthorID)
	}
	if err != nil {
		return Usage{}, err
	}
	seen, hidden, err := s.referencing(ctx, collection, id)
	if err != nil {
		return Usage{}, err
	}
	_, total, err := s.repo.Referrers(ctx, append(slices.Clone(seen), hidden...), id, 1)
	if err != nil {
		return Usage{}, err
	}
	visible, _, err := s.repo.Referrers(ctx, seen, id, maxReferrers)
	if err != nil {
		return Usage{}, err
	}
	usage := Usage{}
	for _, r := range visible {
		if !readable(ctx, r.Collection, r.AuthorID) {
			continue
		}
		if slices.Contains(HiddenFields(ctx, r.Collection), "title") {
			r.Title = ""
		}
		usage.Entries = append(usage.Entries, r)
	}
	usage.Others = total - len(usage.Entries)
	return usage, nil
}

// DeleteOption adjusts a deletion.
type DeleteOption func(*deletion)

type deletion struct{ confirmed bool }

// Confirmed deletes an entry even when others point to it (F-CONT-08).
func Confirmed() DeleteOption { return func(d *deletion) { d.confirmed = true } }

func (s *Service) checkReferenced(ctx context.Context, collection, id string, options []DeleteOption) error {
	d := deletion{}
	for _, o := range options {
		o(&d)
	}
	if d.confirmed {
		return nil
	}
	seen, hidden, err := s.referencing(ctx, collection, id)
	if err != nil {
		return err
	}
	_, total, err := s.repo.Referrers(ctx, append(seen, hidden...), id, 1)
	if err == nil && total > 0 {
		return &ReferencedError{Count: total}
	}
	return err
}
