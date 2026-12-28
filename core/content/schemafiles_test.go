package content_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-09, ADR-0003, ADR-0094: the schema as files, on PostgreSQL.

func (f *flow) export() []content.SchemaFile {
	f.t.Helper()
	files, err := f.service.ExportSchema(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	return files
}

func (f *flow) load(files []content.SchemaFile) content.ImportReport {
	f.t.Helper()
	report, err := f.service.ImportSchema(f.t.Context(), content.SchemaImport{Files: files})
	if err != nil {
		f.t.Fatal(err)
	}
	return report
}

// replaced returns the files with a text of one of them replaced.
func replaced(t *testing.T, files []content.SchemaFile, path, old, text string) []content.SchemaFile {
	t.Helper()
	out := slices.Clone(files)
	i := slices.IndexFunc(out, func(f content.SchemaFile) bool { return f.Path == path })
	if i < 0 || !strings.Contains(out[i].Content, old) {
		t.Fatalf("no %q in %s of %+v", old, path, files)
	}
	out[i].Content = strings.Replace(out[i].Content, old, text, 1)
	return out
}

func (f *flow) actions() string {
	f.t.Helper()
	var out string
	if err := f.db.QueryRow(f.t.Context(), `SELECT coalesce(string_agg(action || ' ' || target, ', ' ORDER BY id), '') FROM audit_log WHERE detail->>'import' = 'true'`).Scan(&out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

// complete is a site with every kind of definition: "news" has a schema written by hand, "talks" a
// model that includes the "seo" set and holds an entry.
func complete(t *testing.T) *flow {
	t.Helper()
	f := included(t)
	ctx := t.Context()
	global, err := f.service.CompileModel(ctx, shape(model.Field{Key: "phone", Type: model.Text, Default: json.RawMessage(`"<none> & 1.0"`)}))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []content.Collection{{Handle: "main-menu", Name: "Main menu", Kind: content.KindMenu},
		{Handle: "contact", Name: "Contact", Kind: content.KindGlobal}, {Handle: "topics", Name: "Topics", Classification: true, Sort: content.SortAsTree, URLPattern: "/topics/{slug}", Icon: "tag"}} {
		schema := global
		if c.Kind == content.KindMenu {
			schema = nil
		}
		if _, err := f.service.CreateCollection(ctx, c, schema); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestTheSchemaTravelsAsFiles(t *testing.T) {
	f := complete(t)
	files := f.export()
	var paths []string
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	if got := strings.Join(paths, " "); got != "collections/contact.json collections/main-menu.json collections/news.json collections/talks.json collections/topics.json field-sets/seo.json" {
		t.Fatalf("paths = %s", got)
	}
	if !strings.Contains(files[0].Content, "<none> & 1.0") || !strings.HasSuffix(files[0].Content, "}\n") || strings.Contains(files[2].Content, `"model"`) ||
		strings.Contains(files[1].Content, `"schema"`) || !strings.Contains(files[3].Content, `"set": "seo"`) {
		t.Fatalf("files = %+v", files)
	}

	// An unchanged file set writes nothing.
	report := f.load(files)
	if len(report.Unchanged) != len(files) || len(report.Created)+len(report.Changed)+len(report.Missing) != 0 || f.actions() != "" {
		t.Fatalf("report = %+v, audit %q", report, f.actions())
	}

	// On an empty site, the same files come back, byte for byte, with the grants of new collections.
	other := newFlow(t)
	if err := other.service.DeleteCollection(t.Context(), "news"); err != nil {
		t.Fatal(err)
	}
	plan, err := other.service.ImportSchema(t.Context(), content.SchemaImport{Files: files, DryRun: true})
	if err != nil || len(plan.Created) != len(files) || len(other.export()) != 0 || other.actions() != "" {
		t.Fatalf("dry run = %+v, %v", plan, err)
	}
	if done := other.load(files); !reflect.DeepEqual(done, plan) {
		t.Fatalf("import = %+v, the dry run said %+v", done, plan)
	}
	if again := other.export(); !reflect.DeepEqual(again, files) {
		t.Fatalf("export after import = %+v, want %+v", again, files)
	}
	if got := other.actions(); !strings.HasPrefix(got, "fieldset.create seo, collection.create contact") {
		t.Errorf("audit = %s", got)
	}
	var grants int
	if err := other.db.QueryRow(t.Context(), `SELECT count(*) FROM permissions WHERE permission = 'entries:topics.read'`).Scan(&grants); err != nil || grants == 0 {
		t.Errorf("grants = %d, %v", grants, err)
	}
	other.must(other.service.CreateEntry(t.Context(), content.Entry{Collection: "talks", Slug: "a", Data: json.RawMessage(`{"title": "A", "summary": "S"}`)}))
}

// A changed field set reaches the collections that include it, in the files or not, in one step.
func TestAnImportChangesSettingsFieldsAndSets(t *testing.T) {
	f := complete(t)
	files := f.export()
	next := replaced(t, files, "field-sets/seo.json", `"fields": [`, `"fields": [{"key": "image", "type": "text"},`)
	next = replaced(t, next, "collections/topics.json", `"icon": "tag"`, `"icon": "folder"`)
	next = replaced(t, next, "collections/news.json", `"properties": {`, `"properties": {"lead": {"type": "string"},`)
	next = slices.DeleteFunc(next, func(file content.SchemaFile) bool { return file.Path == "collections/talks.json" })
	f.changes = nil
	report := f.load(next)
	if got := strings.Join(report.Changed, " "); got != "field-sets/seo.json collections/news.json collections/talks.json collections/topics.json" {
		t.Errorf("changed = %s", got)
	}
	if !slices.Equal(report.Missing, []string{"collections/talks.json"}) || len(f.changes) != 3 {
		t.Errorf("missing = %v, told %+v", report.Missing, f.changes)
	}
	if got := f.actions(); got != "fieldset.update seo, schema.update news, schema.update talks, collection.update topics" {
		t.Errorf("audit = %s", got)
	}
	definition, err := f.service.Definition(t.Context(), "talks")
	if _, found := definition.Fields.Find([]string{"image"}); err != nil || !found || definition.Version != 2 {
		t.Errorf("talks = %+v, %v", definition, err)
	}
	topics, err := f.service.Collection(t.Context(), "topics")
	if err != nil || topics.Icon != "folder" || topics.SchemaVersion != 1 || !topics.Classification || topics.Sort != content.SortAsTree {
		t.Errorf("topics = %+v, %v", topics, err)
	}
	if missing := f.load(files[:1]).Missing; !slices.Contains(missing, "field-sets/seo.json") || len(f.export()) != len(files) {
		t.Errorf("missing = %v: an import deletes nothing", missing)
	}
}

// F-CONT-09: an import is held to the rule of any schema change, and is all or none.
func TestAnImportThatWouldLoseDataIsRefused(t *testing.T) {
	f := complete(t)
	ctx := t.Context()
	files := f.export()
	next := replaced(t, files, "field-sets/seo.json", `"summary"`, `"abstract"`)
	next = append(next, content.SchemaFile{Path: "collections/pages.json", Content: `{"name": "Pages", "schema": {"type": "object"}}`})
	plan, err := f.service.ImportSchema(ctx, content.SchemaImport{Files: next, DryRun: true})
	if err != nil || plan.Impact.Refused != 1 || plan.Impact.Problems[0].Field != "summary" {
		t.Fatalf("dry run = %+v, %v", plan, err)
	}
	_, err = f.service.ImportSchema(ctx, content.SchemaImport{Files: next})
	if refused(t, err); !reflect.DeepEqual(f.export(), files) || f.actions() != "" {
		t.Fatalf("a refused import changed the site: %s", f.actions())
	}
	report, err := f.service.ImportSchema(ctx, content.SchemaImport{Files: next, Migrations: map[string][]content.Migration{
		"talks": {{Op: content.RenameField, Field: "summary", To: "abstract"}}}})
	if err != nil || report.Impact.Entries != 1 || !slices.Contains(report.Created, "collections/pages.json") {
		t.Fatalf("migrated = %+v, %v", report, err)
	}
	page, err := f.service.Entries(ctx, "talks", content.QueryParams{})
	if err != nil || !strings.Contains(string(page.Entries[0].Data), `"abstract"`) {
		t.Errorf("entries = %+v, %v", page, err)
	}
}

func TestWhatAnImportRefuses(t *testing.T) {
	f := complete(t)
	files := f.export()
	one := func(path, text string) content.SchemaImport {
		return content.SchemaImport{Files: []content.SchemaFile{{Path: path, Content: text}}}
	}
	const modelled = `{"blueprints": [{"key": "default", "fields": [{"key": "title", "type": "text"}]}]}`
	for name, in := range map[string]content.SchemaImport{
		"a path outside the set":     one("../../etc/passwd", `{}`),
		"a handle that is no slug":   one("collections/Bad.json", `{"name": "B", "schema": {}}`),
		"a file given twice":         {Files: append(slices.Clone(files), files[0])},
		"text that is not JSON":      one("collections/a.json", `{`),
		"text after the definition":  one("collections/a.json", `{"name": "A", "schema": {}} {}`),
		"an unknown member":          one("field-sets/a.json", `{"name": "A", "feilds": []}`),
		"a set without a name":       one("field-sets/a.json", `{"fields": []}`),
		"no name":                    one("collections/a.json", `{"schema": {}}`),
		"no fields":                  one("collections/a.json", `{"name": "A"}`),
		"a model and a schema":       one("collections/a.json", `{"name": "A", "schema": {}, "model": `+modelled+`}`),
		"a schema that has a model":  one("collections/a.json", `{"name": "A", "schema": {"x-rubrel-model": `+modelled+`}}`),
		"an invalid schema":          one("collections/a.json", `{"name": "A", "schema": {"type": "nope"}}`),
		"a set that does not exist":  one("collections/a.json", `{"name": "A", "model": {"blueprints": [{"key": "default", "fields": [{"type": "set", "set": "none"}]}]}}`),
		"a menu with fields":         one("collections/a.json", `{"name": "A", "kind": "menu", "schema": {}}`),
		"fields given to a menu":     {Files: replaced(t, files, "collections/main-menu.json", `"kind": "menu"`, `"kind": "menu", "schema": {}`)},
		"another kind":               {Files: replaced(t, files, "collections/main-menu.json", `"kind": "menu"`, `"kind": "global"`)},
		"a classification no more":   {Files: replaced(t, files, "collections/topics.json", `"classification": true`, `"classification": false`)},
		"an unknown sort mode":       {Files: replaced(t, files, "collections/topics.json", `"tree"`, `"random"`)},
		"a schema that is not valid": {Files: replaced(t, files, "collections/news.json", `"object"`, `"nope"`)},
		"a migration of nothing":     {Files: files, Migrations: map[string][]content.Migration{"nope": {{Op: content.DropField, Field: "a"}}}},
		"an unknown migration":       {Files: files, Migrations: map[string][]content.Migration{"talks": {{Op: "explode", Field: "a"}}}},
	} {
		if _, err := f.service.ImportSchema(t.Context(), in); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	if !reflect.DeepEqual(f.export(), files) || f.actions() != "" {
		t.Errorf("a refused import changed the site: %s", f.actions())
	}
	f.db.Close()
	if _, err := f.service.ExportSchema(t.Context()); err == nil {
		t.Error("an export without a database")
	}
	if _, err := f.service.ImportSchema(t.Context(), content.SchemaImport{Files: files}); err == nil {
		t.Error("an import without a database")
	}
}
