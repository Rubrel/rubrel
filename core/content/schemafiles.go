package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-09, ADR-0003, ADR-0094: the content model as files a team keeps in Git, one per
// definition. The same model always gives the same bytes: no version, date or author is in them.

// SchemaFile is one definition written as a file.
type SchemaFile struct {
	Path    string `json:"path" doc:"collections/<handle>.json or field-sets/<handle>.json."`
	Content string `json:"content" doc:"The definition, as JSON text to be kept byte for byte."`
}

// The folders of the file set. The name of a file is the handle of its definition.
const (
	collectionsDir = "collections"
	fieldSetsDir   = "field-sets"
)

var filePattern = regexp.MustCompile(`^(collections|field-sets)/([a-z0-9]+(?:-[a-z0-9]+)*)\.json$`)

func filePath(dir, handle string) string { return dir + "/" + handle + ".json" }

// collectionFile is a collection in a file: its settings and either its model or, when its schema was
// written by hand, that schema. A menu has neither: its fields are fixed.
type collectionFile struct {
	Name           string          `json:"name"`
	Kind           Kind            `json:"kind,omitempty"`
	Classification bool            `json:"classification,omitempty"`
	URLPattern     string          `json:"url_pattern,omitempty"`
	Icon           string          `json:"icon,omitempty"`
	Related        bool            `json:"related,omitempty"`
	Sort           SortMode        `json:"sort,omitempty"`
	Model          *model.Model    `json:"model,omitempty"`
	Schema         json.RawMessage `json:"schema,omitempty"`
}

type fieldSetFile struct {
	Name   string        `json:"name"`
	Fields []model.Field `json:"fields"`
}

// writeSource gives the file the model its schema records, or the schema when it records none.
func (f *collectionFile) writeSource(schema json.RawMessage) {
	if f.Kind == KindMenu {
		return
	}
	if object, _ := decodeObject(schema); object[model.Keyword] == nil {
		f.Schema = schema
		return
	}
	m := model.Read(schema)
	f.Model = &m
}

// ExportSchema returns the collections and the field sets of the site as files, sorted by path.
func (s *Service) ExportSchema(ctx context.Context) ([]SchemaFile, error) {
	collections, err := s.repo.Collections(ctx)
	if err != nil {
		return nil, err
	}
	sets, err := s.FieldSets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SchemaFile, 0, len(collections)+len(sets))
	add := func(dir, handle string, definition any) {
		out = append(out, SchemaFile{Path: filePath(dir, handle), Content: canonical(definition)})
	}
	for _, c := range collections {
		revision, err := s.repo.SchemaRevision(ctx, c.Handle, c.SchemaVersion)
		if err != nil {
			return nil, err
		}
		f := collectionFile{Name: c.Name, Kind: c.Kind, Classification: c.Classification, URLPattern: c.URLPattern, Icon: c.Icon, Sort: c.Sort, Related: c.Related}
		f.writeSource(revision.Schema)
		add(collectionsDir, c.Handle, f)
	}
	for _, set := range sets {
		add(fieldSetsDir, set.Handle, fieldSetFile{Name: set.Name, Fields: set.Fields})
	}
	slices.SortFunc(out, func(a, b SchemaFile) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// canonical writes a definition as indented JSON with a final newline. The order of the members of our
// types is theirs; that of the values kept as written (defaults, hand-written schemas) is the fixed order
// of PostgreSQL's jsonb, whatever order they were given in.
func canonical(definition any) string {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	_ = e.Encode(definition) // it was decoded from JSON, so it always encodes
	return out.String()
}

// readFile decodes a definition; a member it does not know is refused rather than lost.
func readFile(f SchemaFile, into any) error {
	d := json.NewDecoder(strings.NewReader(f.Content))
	d.DisallowUnknownFields()
	err := d.Decode(into)
	if _, more := d.Token(); err == nil && !errors.Is(more, io.EOF) {
		err = errors.New("text after the definition")
	}
	if err != nil {
		return fmt.Errorf("%w: %s: %s", ErrInvalid, f.Path, err.Error())
	}
	return nil
}

// definitions is a file set once read, by handle.
type definitions struct {
	collections map[string]collectionFile
	sets        map[string]fieldSetFile
}

func readFiles(files []SchemaFile) (definitions, error) {
	out := definitions{collections: map[string]collectionFile{}, sets: map[string]fieldSetFile{}}
	seen := map[string]bool{}
	for _, f := range files {
		parts := filePattern.FindStringSubmatch(f.Path)
		if parts == nil || seen[f.Path] {
			return out, fmt.Errorf("%w: %q must be, once, the path of a definition: collections/<handle>.json or field-sets/<handle>.json", ErrInvalid, f.Path)
		}
		seen[f.Path] = true
		var err error
		if parts[1] == collectionsDir {
			var c collectionFile
			err = readFile(f, &c)
			out.collections[parts[2]] = c
		} else {
			var set fieldSetFile
			err = readFile(f, &set)
			out.sets[parts[2]] = set
		}
		if err != nil {
			return out, err
		}
	}
	return out, nil
}
