package content

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-09, ADR-0003, ADR-0094: a file set becomes the schema of the site in one transaction,
// under the guard of any schema change: stored data is never lost without an explicit migration.

// SchemaImport is a file set to apply.
type SchemaImport struct {
	Files []SchemaFile
	// Migrations say, by collection, what becomes of the stored data the change would lose.
	Migrations map[string][]Migration
	// DryRun only reports.
	DryRun bool
}

// ImportReport is what an import did, or would do. Definitions are named by the path of their file.
type ImportReport struct {
	Created   []string `json:"created"`
	Changed   []string `json:"changed" doc:"With the collections that take a changed field set, in the files or not."`
	Unchanged []string `json:"unchanged"`
	Missing   []string `json:"missing" doc:"Definitions of the site that no file describes. They are left as they are: an import deletes nothing."`
	Impact    Impact   `json:"impact"`
}

// importer prepares the changes of one import.
type importer struct {
	*Service
	files      definitions
	migrations map[string][]Migration
	// sets are the field sets after the import, and revised those it changes.
	sets    model.Sets
	revised map[string]bool
	changes []SchemaChange
	touched []string
	report  *ImportReport
}

// ImportSchema makes the definitions of the files those of the site, all or none. Nothing is written for
// a definition that is already the same. A change that would lose data is refused (ErrDataLoss); a dry
// run reports it instead, and writes nothing.
func (s *Service) ImportSchema(ctx context.Context, in SchemaImport) (ImportReport, error) {
	files, err := readFiles(in.Files)
	if err != nil {
		return ImportReport{}, err
	}
	unlock, err := s.repo.LockSchemas(ctx)
	if err != nil {
		return ImportReport{}, err
	}
	defer unlock()
	p := &importer{Service: s, files: files, migrations: in.Migrations, sets: model.Sets{}, revised: map[string]bool{},
		report: &ImportReport{Created: []string{}, Changed: []string{}, Unchanged: []string{}, Missing: []string{}}}
	if err := p.prepare(ctx); err != nil {
		return ImportReport{}, err
	}
	if len(p.changes) > 0 {
		if _, err := s.apply(ctx, p.changes, &p.report.Impact, in.DryRun); err != nil {
			return ImportReport{}, err
		}
	}
	if in.DryRun || len(p.changes) == 0 {
		return *p.report, nil
	}
	for _, collection := range p.touched {
		_ = s.changed(ctx, nil, Change{Collection: collection, Listing: p.report.Impact.Entries > 0})
	}
	return *p.report, s.schemaChanged(ctx, nil)
}

func (p *importer) prepare(ctx context.Context) error {
	if err := p.fieldSets(ctx); err != nil {
		return err
	}
	collections, err := p.repo.Collections(ctx)
	if err != nil {
		return err
	}
	stored := map[string]bool{}
	for _, c := range collections {
		stored[c.Handle] = true
		if err := p.revise(ctx, c); err != nil {
			return fmt.Errorf("%w (%s)", err, filePath(collectionsDir, c.Handle))
		}
	}
	for _, handle := range slices.Sorted(maps.Keys(p.files.collections)) {
		if stored[handle] {
			continue
		}
		if err := p.create(ctx, handle, p.files.collections[handle]); err != nil {
			return fmt.Errorf("%w (%s)", err, filePath(collectionsDir, handle))
		}
	}
	for handle := range p.migrations {
		if !stored[handle] {
			return fmt.Errorf("%w: a migration names %q, which is not a collection of the site", ErrInvalid, handle)
		}
	}
	return nil
}

// event is the audit line of one definition the import writes.
func (p *importer) event(ctx context.Context, action, handle string, grants []RoleGrant) audit.Event {
	detail := map[string]any{"import": true}
	if len(grants) > 0 {
		detail["grants"] = grants
	}
	e := audit.New(ctx, actorOf(ctx), action, handle)
	e.Detail, _ = json.Marshal(detail) // strings and booleans always encode
	return e
}

func (p *importer) fieldSets(ctx context.Context) error {
	stored, err := p.repo.FieldSets(ctx)
	if err != nil {
		return err
	}
	before := map[string]StoredFieldSet{}
	for _, set := range stored {
		before[set.Handle] = set
		p.sets[set.Handle] = model.Read(set.Schema).Blueprint("").Fields
		if _, given := p.files.sets[set.Handle]; !given {
			p.report.Missing = append(p.report.Missing, filePath(fieldSetsDir, set.Handle))
		}
	}
	for _, handle := range slices.Sorted(maps.Keys(p.files.sets)) {
		file, path := p.files.sets[handle], filePath(fieldSetsDir, handle)
		schema, err := setSchema(file.Name, file.Fields)
		if err != nil {
			return fmt.Errorf("%w (%s)", err, path)
		}
		p.sets[handle] = file.Fields
		change := SchemaChange{Kind: FieldSetDefinition, Handle: handle, Name: file.Name, BasedOn: before[handle].Version, Schema: schema}
		switch old := before[handle]; {
		case old.Version == 0:
			change.Event = p.event(ctx, "fieldset.create", handle, nil)
			p.report.Created = append(p.report.Created, path)
		case old.Name == file.Name && sameJSON(old.Schema, schema):
			p.report.Unchanged = append(p.report.Unchanged, path)
			continue
		default:
			change.Event = p.event(ctx, "fieldset.update", handle, nil)
			p.report.Changed = append(p.report.Changed, path)
			p.revised[handle] = true
		}
		p.changes = append(p.changes, change)
	}
	return nil
}

// revise prepares what the files change of a collection of the site: its settings, its fields, or the
// fields of a set it includes.
func (p *importer) revise(ctx context.Context, c Collection) error {
	revision, err := p.repo.SchemaRevision(ctx, c.Handle, c.SchemaVersion)
	if err != nil {
		return err
	}
	var current collectionFile
	current.Kind = c.Kind
	current.writeSource(revision.Schema)
	path := filePath(collectionsDir, c.Handle)
	file, given := p.files.collections[c.Handle]
	if !given {
		p.report.Missing = append(p.report.Missing, path)
		file = current
	}
	written := len(p.changes)
	if given {
		if err := p.settings(ctx, c, file); err != nil {
			return err
		}
	}
	if p.redefines(c.Handle, current, file) {
		schema, err := p.compile(file)
		if err != nil {
			return err
		}
		change, err := p.collectionChange(ctx, c.Handle, c.SchemaVersion, schema, p.migrations[c.Handle], &p.report.Impact)
		if err != nil {
			return err
		}
		change.Event = p.event(ctx, "schema.update", c.Handle, nil)
		p.changes = append(p.changes, change)
	}
	switch {
	case len(p.changes) > written:
		p.touched = append(p.touched, c.Handle)
		p.report.Changed = append(p.report.Changed, path)
	case given:
		p.report.Unchanged = append(p.report.Unchanged, path)
	}
	return nil
}

// redefines reports whether a collection needs a new schema version. Models are compared, not the
// schemas they compile to: a newer Rubrel that compiles them another way is not a change of the files.
func (p *importer) redefines(handle string, current, file collectionFile) bool {
	if len(p.migrations[handle]) > 0 {
		return true
	}
	if file.Model != nil && slices.ContainsFunc(file.Model.SetsUsed(), func(set string) bool { return p.revised[set] }) {
		return true
	}
	before, _ := json.Marshal(collectionFile{Model: current.Model, Schema: current.Schema}) // decoded from JSON
	after, _ := json.Marshal(collectionFile{Model: file.Model, Schema: file.Schema})
	return !sameJSON(before, after)
}

// settings prepares the change of a collection's name, URL pattern, icon, sort mode and related entries.
func (p *importer) settings(ctx context.Context, c Collection, file collectionFile) error {
	if file.Kind != c.Kind || file.Classification != c.Classification {
		return fmt.Errorf("%w: what a collection holds (kind, classification) is set when it is made", ErrInvalid)
	}
	next := file.collection(c.Handle)
	if err := checkCollection(next); err != nil {
		return err
	}
	if next.Name == c.Name && next.URLPattern == c.URLPattern && next.Icon == c.Icon && next.Sort == c.Sort && next.Related == c.Related {
		return nil
	}
	p.changes = append(p.changes, SchemaChange{Kind: CollectionDefinition, Handle: c.Handle, Name: next.Name, BasedOn: c.SchemaVersion,
		Settings: &next, Event: p.event(ctx, "collection.update", c.Handle, nil)})
	return nil
}

func (p *importer) create(ctx context.Context, handle string, file collectionFile) error {
	c := file.collection(handle)
	if err := checkCollection(c); err != nil {
		return err
	}
	schema, err := p.compile(file)
	if err != nil {
		return err
	}
	if _, err := compile(schema); err != nil {
		return err
	}
	grants := defaultGrants(ctx, c)
	p.changes = append(p.changes, SchemaChange{Kind: CollectionDefinition, Handle: handle, Name: c.Name, Schema: schema,
		Settings: &c, Grants: grants, Event: p.event(ctx, "collection.create", handle, grants)})
	p.touched = append(p.touched, handle)
	p.report.Created = append(p.report.Created, filePath(collectionsDir, handle))
	return nil
}

func (f collectionFile) collection(handle string) Collection {
	return Collection{Handle: handle, Name: f.Name, Kind: f.Kind, Classification: f.Classification, URLPattern: f.URLPattern,
		Icon: f.Icon, Sort: cmp.Or(f.Sort, SortByDate), Related: f.Related}
}

// compile returns the schema of a collection's file, with the field sets as the import leaves them.
func (p *importer) compile(file collectionFile) (json.RawMessage, error) {
	switch {
	case file.Kind == KindMenu && (file.Model != nil || file.Schema != nil):
		return nil, fmt.Errorf("%w: a menu has fixed fields: give no model and no schema", ErrInvalid)
	case file.Kind == KindMenu:
		return menuSchema, nil
	case (file.Model == nil) == (file.Schema == nil):
		return nil, fmt.Errorf("%w: give a model, or a schema written by hand", ErrInvalid)
	case file.Schema != nil:
		if object, _ := decodeObject(file.Schema); object[model.Keyword] != nil {
			return nil, fmt.Errorf("%w: the schema records a model: give the model instead", ErrInvalid)
		}
		return file.Schema, nil
	}
	schema, err := model.Compile(*file.Model, p.sets)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return schema, nil
}
