package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-05, F-CONT-09, ADR-0050: schema changes against stored entries, on PostgreSQL.

func shape(fields ...model.Field) model.Model {
	return model.Model{Blueprints: []model.Blueprint{{Key: "default", Fields: fields}}}
}

var (
	titleField   = model.Field{Key: "title", Type: model.Text, Required: true}
	summaryField = model.Field{Key: "summary", Type: model.Text}
)

// talks is a flow with a collection "talks" holding an entry published with a summary.
func talks(t *testing.T) (*flow, content.Entry) {
	t.Helper()
	f := newFlow(t)
	ctx := t.Context()
	tracks := model.Field{Key: "tracks", Type: model.Repeater, Fields: []model.Field{{Key: "name", Type: model.Text}, {Key: "room", Type: model.Text}}}
	schema, err := f.service.CompileModel(ctx, shape(titleField, summaryField, tracks))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateCollection(ctx, content.Collection{Handle: "talks", Name: "Talks"}, schema); err != nil {
		t.Fatal(err)
	}
	e := f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "talks", Slug: "go",
		Data: json.RawMessage(`{"title": "Go", "summary": "About Go", "tracks": [{"name": "A", "room": "1"}]}`)}))
	f.must(f.service.Publish(ctx, "talks", e.ID, content.Transition{}))
	return f, e
}

func refused(t *testing.T, err error) content.Impact {
	t.Helper()
	var loss *content.DataLossError
	if !errors.As(err, &loss) || !errors.Is(err, content.ErrDataLoss) || loss.Error() == "" {
		t.Fatalf("error = %v, want a data loss", err)
	}
	return loss.Impact
}

func reasons(i content.Impact) string {
	var out []string
	for _, p := range i.Problems {
		out = append(out, p.Copy+" "+p.Field+" "+p.Reason)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

func TestAChangeThatWouldLoseDataIsRefused(t *testing.T) {
	f, _ := talks(t)
	ctx := t.Context()
	number := model.Field{Key: "summary", Type: model.Number}
	cases := map[string]struct {
		model model.Model
		want  string
	}{
		"removed field": {shape(titleField), "published summary removed, published tracks removed, working summary removed, working tracks removed"},
		"changed type":  {shape(titleField, number, model.Field{Key: "tracks", Type: model.JSON}), "published summary type, working summary type"},
		"removed nested field": {shape(titleField, summaryField, model.Field{Key: "tracks", Type: model.Repeater, Fields: []model.Field{{Key: "name", Type: model.Text}}}),
			"published tracks/0/room removed, working tracks/0/room removed"},
	}
	for name, tc := range cases {
		change := content.ModelChange{BasedOn: 1, Model: tc.model}
		_, err := f.service.ReviseModel(ctx, "talks", change)
		if got := reasons(refused(t, err)); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
		preview, err := f.service.PreviewModel(ctx, "talks", change)
		if err != nil || preview.Refused == 0 {
			t.Errorf("%s: preview = %+v, %v", name, preview, err)
		}
	}
	if c, _ := f.service.Collection(ctx, "talks"); c.SchemaVersion != 1 {
		t.Fatalf("a refused change left version %d", c.SchemaVersion)
	}
}

func TestMigrationsRewriteEveryStoredCopy(t *testing.T) {
	f, e := talks(t)
	ctx := t.Context()
	level := model.Field{Key: "level", Type: model.Text, Default: json.RawMessage(`"all"`)}
	next := shape(titleField, model.Field{Key: "abstract", Type: model.Text}, level,
		model.Field{Key: "tracks", Type: model.Repeater, Fields: []model.Field{{Key: "label", Type: model.Text}}})
	change := content.ModelChange{BasedOn: 1, Model: next, Migrations: []content.Migration{
		{Op: content.RenameField, Field: "summary", To: "abstract"},
		{Op: content.RenameField, Field: "tracks.name", To: "label"},
		{Op: content.DropField, Field: "tracks.room"},
		{Op: content.FillField, Field: "level"},
	}}
	preview, err := f.service.PreviewModel(ctx, "talks", change)
	if err != nil || preview.Entries != 2 || preview.Refused != 0 {
		t.Fatalf("PreviewModel() = %+v, %v; want the working and published copies rewritten", preview, err)
	}
	if revision, err := f.service.ReviseModel(ctx, "talks", change); err != nil || revision.Version != 2 || revision.AuthorID == "" {
		t.Fatalf("ReviseModel() = %+v, %v", revision, err)
	}
	want := `{"abstract": "About Go", "level": "all", "title": "Go", "tracks": [{"label": "A"}]}`
	got := f.must(f.service.Entry(ctx, "talks", e.ID))
	if !sameDocument(t, got.Data, want) || got.SchemaVersion != 2 || got.Revision != 2 {
		t.Fatalf("working copy = %s at version %d revision %d, want %s", got.Data, got.SchemaVersion, got.Revision, want)
	}
	page, err := f.service.PublishedEntries(ctx, "talks", content.QueryParams{})
	if err != nil || len(page.Entries) != 1 || !sameDocument(t, page.Entries[0].Data, want) {
		t.Fatalf("published copy = %+v, %v; want %s", page.Entries, err, want)
	}
	revisions, _, err := f.service.Revisions(ctx, "talks", e.ID, 0, 10)
	if err != nil || len(revisions) != 2 || revisions[0].Reason != content.RevisionMigration {
		t.Fatalf("revisions = %+v, %v; want a migration revision", revisions, err)
	}

	// Undoing it is guarded like any change, and takes the reverse migration.
	_, err = f.service.RevertSchema(ctx, "talks", 2, 1)
	refused(t, err)
	reverted, err := f.service.RevertSchema(ctx, "talks", 2, 1,
		content.Migration{Op: content.RenameField, Field: "abstract", To: "summary"},
		content.Migration{Op: content.DropField, Field: "level"},
		content.Migration{Op: content.RenameField, Field: "tracks.label", To: "name"})
	if err != nil || reverted.Version != 3 {
		t.Fatalf("RevertSchema() = %+v, %v", reverted, err)
	}
	definition, err := f.service.Definition(ctx, "talks")
	if err != nil || definition.Version != 3 || len(definition.Fields.Blueprints[0].Fields) != 3 {
		t.Fatalf("Definition() = %+v, %v", definition, err)
	}
}

func sameDocument(t *testing.T, got json.RawMessage, want string) bool {
	t.Helper()
	var a, b any
	if json.Unmarshal(got, &a) != nil || json.Unmarshal([]byte(want), &b) != nil {
		t.Fatalf("not JSON: %s %s", got, want)
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestAChangeThatOnlyAsksForMoreIsAccepted(t *testing.T) {
	f, e := talks(t)
	ctx := t.Context()
	speaker := model.Field{Key: "speaker", Type: model.Text, Required: true}
	tracks := model.Field{Key: "tracks", Type: model.Repeater, Fields: []model.Field{{Key: "name", Type: model.Text}, {Key: "room", Type: model.Text}}}
	change := content.ModelChange{BasedOn: 1, Model: shape(titleField, summaryField, speaker, tracks)}
	preview, err := f.service.PreviewModel(ctx, "talks", change)
	if err != nil || preview.Refused != 0 || preview.Incomplete != 2 {
		t.Fatalf("PreviewModel() = %+v, %v; want two incomplete copies", preview, err)
	}
	if _, err := f.service.ReviseModel(ctx, "talks", change); err != nil {
		t.Fatal(err)
	}
	if got := f.must(f.service.Entry(ctx, "talks", e.ID)); got.SchemaVersion != 1 || got.Revision != 1 {
		t.Fatalf("an entry nothing rewrites moved: %+v", got)
	}
}

func TestAMigrationNeverOverwritesOrChangesAPlannedRevision(t *testing.T) {
	f, e := talks(t)
	ctx := t.Context()
	tracks := model.Field{Key: "tracks", Type: model.JSON}
	onlySummary := shape(model.Field{Key: "title", Type: model.Text}, tracks)
	_, err := f.service.ReviseModel(ctx, "talks", content.ModelChange{BasedOn: 1, Model: onlySummary,
		Migrations: []content.Migration{{Op: content.RenameField, Field: "summary", To: "title"}}})
	if got := refused(t, err); !strings.Contains(reasons(got), "working summary exists") {
		t.Errorf("rename onto a value: %s", reasons(got))
	}
	at := f.now.Add(time.Hour)
	f.must(f.service.Schedule(ctx, "talks", e.ID, content.Transition{PublishAt: at}))
	f.edit2(ctx, "talks", e.ID, `{"title": "Go 2"}`)
	_, err = f.service.ReviseModel(ctx, "talks", content.ModelChange{BasedOn: 1, Model: shape(titleField, tracks),
		Migrations: []content.Migration{{Op: content.DropField, Field: "summary"}}})
	if got := refused(t, err); !strings.Contains(reasons(got), "scheduled  scheduled") {
		t.Errorf("a planned revision: %s", reasons(got))
	}
}

func (f *flow) edit2(ctx context.Context, collection, id, data string) {
	f.t.Helper()
	f.must(f.service.UpdateEntry(ctx, content.Entry{Collection: collection, ID: id, Data: json.RawMessage(data)}))
}

func TestTheTrashNeverStopsAChange(t *testing.T) {
	f, e := talks(t)
	ctx := t.Context()
	if err := f.service.DeleteEntry(ctx, "talks", e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ReviseModel(ctx, "talks", content.ModelChange{BasedOn: 1, Model: shape(titleField)}); err != nil {
		t.Fatal(err)
	}
}

func TestSchemaChangesReportWhatIsWrong(t *testing.T) {
	f, _ := talks(t)
	ctx := t.Context()
	for name, c := range map[string]struct {
		collection string
		change     content.ModelChange
		want       error
	}{
		"bad model":     {"talks", content.ModelChange{BasedOn: 1}, content.ErrInvalid},
		"bad migration": {"talks", content.ModelChange{BasedOn: 1, Model: shape(titleField), Migrations: []content.Migration{{Op: "rename", Field: "a"}}}, content.ErrInvalid},
		"stale version": {"talks", content.ModelChange{BasedOn: 9, Model: shape(titleField)}, content.ErrConflict},
		"no collection": {"none", content.ModelChange{BasedOn: 1, Model: shape(titleField)}, content.ErrNotFound},
		"older version": {"news", content.ModelChange{BasedOn: 0, Model: shape(titleField)}, content.ErrConflict},
	} {
		if _, err := f.service.ReviseModel(ctx, c.collection, c.change); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	// A schema may carry its model only if it is the one compiled from it.
	schema, _ := f.service.CompileModel(ctx, shape(titleField))
	tampered := json.RawMessage(strings.Replace(string(schema), `"minLength":1`, `"minLength":3`, 1))
	if _, err := f.service.ReviseSchema(ctx, "news", 1, tampered); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("tampered model: %v", err)
	}
	broken := json.RawMessage(`{"x-rubrel-model": {"blueprints": [{"key": "A"}]}}`)
	if _, err := f.service.ReviseSchema(ctx, "news", 1, broken); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("broken model: %v", err)
	}
	if _, err := f.service.ReviseSchema(ctx, "news", 1, schema); err != nil {
		t.Errorf("its own schema: %v", err)
	}
}

func TestANewEntryTakesTheDefaultsOfItsBlueprint(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	m := model.Model{Blueprints: []model.Blueprint{
		{Key: "short", Fields: []model.Field{{Key: "size", Type: model.Number, Default: json.RawMessage(`1`)}}},
		{Key: "long", Fields: []model.Field{{Key: "size", Type: model.Number, Default: json.RawMessage(`9`)}}},
	}}
	schema, err := f.service.CompileModel(ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateCollection(ctx, content.Collection{Handle: "notes", Name: "Notes"}, schema); err != nil {
		t.Fatal(err)
	}
	for data, want := range map[string]string{
		`{}`: `{"size": 1}`, `{"size": 4}`: `{"size": 4}`, `{"_blueprint": "long"}`: `{"_blueprint": "long", "size": 9}`,
	} {
		e := f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "notes", Slug: "n" + strings.Repeat("a", len(data)), Data: json.RawMessage(data)}))
		if !sameDocument(t, e.Data, want) {
			t.Errorf("CreateEntry(%s) = %s, want %s", data, e.Data, want)
		}
	}
	if _, err := f.service.CreateEntry(ctx, content.Entry{Collection: "notes", Slug: "x", Data: json.RawMessage(`[]`)}); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("data that is no object: %v", err)
	}
}

// ADR 0013: a restricted field keeps its restriction when it changes its key.
func TestARenamedFieldKeepsItsFieldRules(t *testing.T) {
	f, _ := talks(t)
	ctx := t.Context()
	var role int64
	err := f.db.QueryRow(ctx, `WITH r AS (INSERT INTO roles (handle, name) VALUES ('reader', 'Reader') RETURNING id)
		INSERT INTO field_rules (role_id, collection, field, access)
		SELECT id, 'talks', unnest(ARRAY['summary','abstract']), unnest(ARRAY['hidden','read_only']) FROM r RETURNING role_id`).Scan(&role)
	if err != nil {
		t.Fatal(err)
	}
	tracks := model.Field{Key: "tracks", Type: model.JSON}
	_, err = f.service.ReviseModel(ctx, "talks", content.ModelChange{BasedOn: 1, Model: shape(titleField, model.Field{Key: "abstract", Type: model.Text}, tracks),
		Migrations: []content.Migration{{Op: content.RenameField, Field: "summary", To: "abstract"}}})
	if err != nil {
		t.Fatal(err)
	}
	var access string
	var version int
	err = f.db.QueryRow(ctx, `SELECT f.access, r.version FROM field_rules f JOIN roles r ON r.id = f.role_id
		WHERE r.id = $1 AND f.field = 'abstract'`, role).Scan(&access, &version)
	if err != nil || access != "hidden" || version != 2 {
		t.Fatalf("rule of the new key = %q at role version %d, %v; want hidden, version 2", access, version, err)
	}
}
