package wpimport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-IMP-01, ADR-0084: the files an ACF field names are brought in, a failure of the services ends
// the run as failed, and a refusal of one entry is a line.

func TestMediaFieldsFollowTheirFiles(t *testing.T) {
	j := &job{media: map[string]mediaResult{
		"101": {asset: Asset{ID: "a-101"}, ok: true},
		"102": {asset: Asset{ID: "a-102"}, ok: true},
	}, attach: map[string]Item{"101": {ID: "101"}, "102": {ID: "102", URL: "https://old.example.org/wp-content/uploads/shed.png"}},
		byURL: map[string]string{"https://old.example.org/wp-content/uploads/shed.png": "102"}, site: "old.example.org",
		report: newReport(false), opts: Options{Media: "referenced"}}
	j.s = &Service{Library: noLibrary{}}
	one, many := model.Field{Type: model.Media}, model.Field{Type: model.Media, Multiple: true}
	for name, tc := range map[string]struct {
		field model.Field
		in    any
		want  any
	}{
		"an ID":             {one, 101.0, "a-101"},
		"an ID as text":     {one, "101", "a-101"},
		"an address":        {one, "https://old.example.org/wp-content/uploads/shed-300x200.png", "a-102"},
		"ACF's array":       {one, map[string]any{"ID": 102.0, "url": "x"}, "a-102"},
		"a list":            {many, []any{101.0, "102", 101.0}, []string{"a-101", "a-102"}},
		"an array of lists": {many, []any{map[string]any{"ID": 101.0}}, []string{"a-101"}},
	} {
		got, why := j.mediaField(tc.field, tc.in)
		if why != "" || !equalJSON(got, tc.want) {
			t.Errorf("%s: mediaField() = %v, %q; want %v", name, got, why, tc.want)
		}
	}
	for name, in := range map[string]any{"an empty array": map[string]any{}, "a list with a bad item": []any{101.0, true}, "an unknown file": 999.0} {
		if _, why := j.mediaField(many, in); why == "" {
			t.Errorf("%s: no reason", name)
		}
	}
	if _, why := j.mediaField(one, 999.0); why == "" {
		t.Error("an unknown file was found")
	}
	if got, ok := j.attachmentFor(MediaRef{URL: "https://old.example.org/other.png?x=1"}); !ok || got.ID != "url:https://old.example.org/other.png" {
		t.Errorf("a file of the site the export does not list = %+v, %v", got, ok)
	}
	if _, ok := j.attachmentFor(MediaRef{URL: "https://elsewhere.example/a.png"}); ok {
		t.Error("a file of another site was taken")
	}
	if _, ok := j.attachmentFor(MediaRef{URL: "%zz"}); ok {
		t.Error("a bad address was taken")
	}
	if n, err := toNumber(true); err == nil {
		t.Errorf("toNumber(true) = %v", n)
	}
	if got := stripQuery("a.png?x#y"); got != "a.png" {
		t.Errorf("stripQuery = %q", got)
	}
	if got := hostOf("://bad"); got != "" {
		t.Errorf("hostOf(bad) = %q", got)
	}
}

type noLibrary struct{}

func (noLibrary) Ingest(context.Context, media.Upload) (media.Asset, error) {
	return media.Asset{}, errors.New("no")
}

func (noLibrary) Describe(context.Context, string, media.Description) (media.Asset, error) {
	return media.Asset{}, errors.New("no")
}

func (noLibrary) Asset(context.Context, string) (media.Asset, error) {
	return media.Asset{}, errors.New("no")
}

func TestTermsFindTheirFieldsAndParents(t *testing.T) {
	tg := &target{ok: true, handle: "posts", fields: map[string]model.Field{
		"topics": {Key: "topics", Type: model.Reference, To: []string{"categories"}, Multiple: true},
		"kind":   {Key: "kind", Type: model.Reference, To: []string{"genres"}},
		"title":  {Key: "title", Type: model.Text},
	}}
	for handle, want := range map[string]string{"categories": "topics", "genres": "kind", "tags": ""} {
		if got := referenceField(tg, handle, "x"); got != want {
			t.Errorf("referenceField(%s) = %q, want %q", handle, got, want)
		}
	}
	tg.fields["genre"] = model.Field{Key: "genre", Type: model.Reference, To: []string{"genres"}}
	if got := referenceField(tg, "genres", "genre"); got != "genre" {
		t.Errorf("a field named for the taxonomy = %q", got)
	}
}

// A service that fails, as a database that went away does, ends the run as failed; a refusal is a line.
type breaking struct {
	Entries
	create, update, entry error
}

// answer is the call's answer, or the failure set for it.
func answer[T any](failure error, v T, err error) (T, error) {
	if failure != nil {
		var zero T
		return zero, failure
	}
	return v, err
}

func (b breaking) CreateEntry(ctx context.Context, e content.Entry) (content.Entry, error) {
	if b.create != nil {
		return content.Entry{}, b.create
	}
	return b.Entries.CreateEntry(ctx, e)
}

func (b breaking) UpdateEntry(ctx context.Context, e content.Entry) (content.Entry, error) {
	switch {
	case b.update != nil:
		return content.Entry{}, b.update
	default:
		return b.Entries.UpdateEntry(ctx, e)
	}
}

func (b breaking) Entry(ctx context.Context, c, id string) (content.Entry, error) {
	e, err := b.Entries.Entry(ctx, c, id)
	return answer(b.entry, e, err)
}

func TestARunSurvivesWhatTheServicesRefuse(t *testing.T) {
	e := newEnv(t)
	real := e.imports.Entries
	// The database fails on the first write: the run is failed, and says that something internal stopped it.
	e.imports.Entries = breaking{Entries: real, create: errors.New("connection reset")}
	run := e.wxr(e.admin, Options{CreateCollections: true}, false)
	if run.Status != Failed || run.Error == "" || strings.Contains(run.Error, "connection reset") {
		t.Errorf("run = %+v", run)
	}
	// Every entry refused as invalid: lines, and the run is done.
	e.imports.Entries = breaking{Entries: real, create: errors.Join(content.ErrInvalid, errors.New("no"))}
	run = e.wxr(e.admin, Options{CreateCollections: true}, false)
	if run.Status != Done || counts(run, "item:post").Skipped < 2 || counts(run, "term:category").Skipped != 2 {
		t.Errorf("run = %+v; posts %+v", run.Status, counts(run, "item:post"))
	}
	// The parents cannot be set: a line each, not a failure.
	e.imports.Entries = breaking{Entries: real, update: errors.Join(content.ErrInvalid, errors.New("no"))}
	run = e.wxr(e.admin, Options{CreateCollections: true}, false)
	if run.Status != Done || !run.has(Rework, "item", "its parent could not be set") {
		t.Errorf("run = %+v; lines %+v", run.Status, run.Report.Lines)
	}
	// The entries cannot be read back to set the parent: left without one, not failed.
	e.imports.Entries = breaking{Entries: real, entry: content.ErrNotFound}
	e.store.mappings = map[string]Mapping{}
	if run = e.wxr(e.admin, Options{CreateCollections: true}, false); run.Status != Done {
		t.Errorf("run = %+v", run)
	}
	// Writes to the store that fail end the run, and the failure to record it is logged, not raised.
	e.imports.Entries = real
	e.imports.Store = failingStore{e.store}
	run = e.wxr(e.admin, Options{CreateCollections: true}, false)
	if run.Status != Running {
		t.Errorf("run = %+v", run.Status) // the end could not be recorded
	}
}

type failingStore struct{ *memoryStore }

func (failingStore) Map(context.Context, string, string, Mapping) error { return errors.New("down") }
func (failingStore) Finish(context.Context, string, string, string, *Report, audit.Event) error {
	return errors.New("down")
}

func TestSmallReaders(t *testing.T) {
	if seoMeta("%%title%% %%sep%%") != "" || seoMeta(" Title ") != "Title" {
		t.Error("seoMeta")
	}
	a, b := []Mark{{Type: "bold"}}, []Mark{{Type: "italic"}}
	if sameMarks(a, nil) || sameMarks(a, b) || !sameMarks(a, a) {
		t.Error("sameMarks")
	}
}

// planning is Entries with the collection calls made to fail.
type planning struct {
	Entries
	collection, definition, compile, create error
}

func (p planning) Collection(ctx context.Context, h string) (content.Collection, error) {
	c, err := p.Entries.Collection(ctx, h)
	return answer(p.collection, c, err)
}

func (p planning) Definition(ctx context.Context, c string) (content.Definition, error) {
	d, err := p.Entries.Definition(ctx, c)
	return answer(p.definition, d, err)
}

func (p planning) CompileModel(ctx context.Context, m model.Model) (json.RawMessage, error) {
	raw, err := p.Entries.CompileModel(ctx, m)
	return answer(p.compile, raw, err)
}

func (p planning) CreateCollection(ctx context.Context, c content.Collection, s json.RawMessage) (content.Collection, error) {
	if p.create != nil {
		return content.Collection{}, p.create
	}
	return p.Entries.CreateCollection(ctx, c, s)
}

// The collections cannot be read or made: a refusal is told in the report, a failure of the server ends the run.
func TestPlanningFailures(t *testing.T) {
	e := newEnv(t)
	real := e.imports.Entries
	down := errors.New("connection reset")
	refused := errors.Join(content.ErrInvalid, errors.New("no"))
	for name, p := range map[string]planning{
		"collection read": {collection: down},
		"compile":         {compile: down},
		"create":          {create: down},
	} {
		p.Entries = real
		e.imports.Entries = p
		if run := e.wxr(e.admin, Options{CreateCollections: true}, false); run.Status != Failed {
			t.Errorf("%s: status = %q", name, run.Status)
		}
		if run := e.wxr(e.admin, Options{CreateCollections: true}, true); name == "collection read" && run.Status != Failed {
			t.Errorf("%s dry: status = %q", name, run.Status)
		}
	}
	e.imports.Entries = planning{Entries: real, create: refused}
	run := e.wxr(e.admin, Options{CreateCollections: true}, false)
	if run.Status != Done || !run.has(Skipped, "item:post", "the collection could not be made") {
		t.Errorf("a refused collection: %q %+v", run.Status, run.Report.Lines)
	}
	// Collections exist, but their definition cannot be read.
	e.imports.Entries = real
	e.wxr(e.admin, Options{CreateCollections: true}, false)
	e.imports.Entries = planning{Entries: real, definition: down}
	if run := e.wxr(e.admin, Options{}, false); run.Status != Failed {
		t.Errorf("definition: status = %q", run.Status)
	}
}
