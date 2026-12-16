package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-CONT-08, F-USR-01, ADR-0050: references, "used in" and the confirmation of a deletion.

// library is a flow with people, and books pointing to them in every way a field can.
func library(t *testing.T) (f *flow, ada, secret content.Entry) {
	t.Helper()
	f = newFlow(t)
	ctx := t.Context()
	collection := func(handle string, fields ...model.Field) {
		schema, err := f.service.CompileModel(ctx, shape(fields...))
		if err == nil {
			_, err = f.service.CreateCollection(ctx, content.Collection{Handle: handle, Name: handle}, schema)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	people := []string{"people"}
	one := model.Field{Key: "author", Type: model.Reference, To: people}
	collection("people", titleField)
	collection("books", titleField, one,
		model.Field{Key: "editors", Type: model.Reference, To: []string{"people", "news"}, Multiple: true},
		model.Field{Key: "about", Type: model.Group, Fields: []model.Field{one}},
		model.Field{Key: "credits", Type: model.Repeater, Fields: []model.Field{one}})
	person := func(slug string) content.Entry {
		return f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "people", Slug: slug, Data: json.RawMessage(`{"title": "` + slug + `"}`)}))
	}
	return f, person("ada"), person("secret")
}

func book(f *flow, ctx context.Context, slug, data string) (content.Entry, error) {
	return f.service.CreateEntry(ctx, content.Entry{Collection: "books", Slug: slug, Data: json.RawMessage(data)})
}

func TestAReferenceMustPointWhereItsFieldSays(t *testing.T) {
	f, ada, _ := library(t)
	ctx := t.Context()
	news := f.create(ctx, "n", "N")
	for name, data := range map[string]string{
		"not an entry":     `{"title": "B", "author": "00000000-0000-0000-0000-000000000000"}`,
		"wrong collection": `{"title": "B", "author": "` + news.ID + `"}`,
		"in a list":        `{"title": "B", "editors": ["00000000-0000-0000-0000-000000000000"]}`,
		"in a repeater":    `{"title": "B", "credits": [{"author": "` + news.ID + `"}]}`,
	} {
		if _, err := book(f, ctx, "bad", data); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	e, err := book(f, ctx, "good", `{"title": "B", "author": "`+ada.ID+`", "editors": ["`+news.ID+`"], "about": {"author": "`+ada.ID+`"}}`)
	if err != nil {
		t.Fatal(err)
	}
	// An ID a field holds does not pass into a field with other targets.
	moved := `{"title": "B", "editors": ["` + news.ID + `"], "author": "` + news.ID + `"}`
	e.Data = json.RawMessage(moved)
	if _, err := f.service.UpdateEntry(ctx, e); !errors.Is(err, content.ErrInvalid) {
		t.Errorf("a held ID moved to a stricter field: %v", err)
	}
	// A reference already stored stays, even once its target is gone.
	if err := f.service.DeleteEntry(ctx, "news", news.ID, content.Confirmed()); err != nil {
		t.Fatal(err)
	}
	f.edit2(ctx, "books", e.ID, `{"title": "B2", "editors": ["`+news.ID+`"]}`)
	if _, err := f.service.Restore(ctx, "books", e.ID, 1, nil); err != nil {
		t.Errorf("Restore() = %v", err)
	}
}

func TestAnEntryShowsWhereItIsUsedAndIsNotDeletedByAccident(t *testing.T) {
	f, ada, secret := library(t)
	ctx := t.Context()
	for slug, data := range map[string]string{
		"direct": `{"title": "Direct", "author": "` + ada.ID + `"}`,
		"listed": `{"title": "Listed", "editors": ["` + ada.ID + `"]}`,
		"nested": `{"title": "Nested", "about": {"author": "` + ada.ID + `"}}`,
		"rows":   `{"title": "Rows", "credits": [{"author": "` + secret.ID + `"}, {"author": "` + ada.ID + `"}]}`,
	} {
		if _, err := book(f, ctx, slug, data); err != nil {
			t.Fatal(err)
		}
	}
	usage, err := f.service.UsedIn(ctx, "people", ada.ID)
	if err != nil || len(usage.Entries) != 4 || usage.Others != 0 {
		t.Fatalf("UsedIn() = %+v, %v; want the four books", usage, err)
	}
	var referenced *content.ReferencedError
	err = f.service.DeleteEntry(ctx, "people", ada.ID)
	if !errors.As(err, &referenced) || referenced.Count != 4 || !errors.Is(err, content.ErrReferenced) || referenced.Error() == "" {
		t.Fatalf("DeleteEntry() = %v, want four referrers", err)
	}
	if err := f.service.DeleteEntry(ctx, "people", ada.ID, content.Confirmed()); err != nil {
		t.Fatal(err)
	}
	unused := f.must(f.service.CreateEntry(ctx, content.Entry{Collection: "people", Slug: "new", Data: json.RawMessage(`{"title": "N"}`)}))
	if err := f.service.DeleteEntry(ctx, "people", unused.ID); err != nil {
		t.Errorf("an entry nothing points to: %v", err)
	}
}

// A caller sees the referrers it may read; the others are only counted.
func TestUsedInKeepsWhatTheCallerMayNotRead(t *testing.T) {
	f, ada, _ := library(t)
	ctx := t.Context()
	if _, err := book(f, ctx, "one", `{"title": "One", "author": "`+ada.ID+`"}`); err != nil {
		t.Fatal(err)
	}
	reader := func(rules []permission.FieldRule, collections ...string) context.Context {
		var grants []permission.Grant
		for _, c := range collections {
			grants = append(grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: c, Action: capability.Read}, Scope: permission.All})
		}
		set := permission.Compile(permission.Role{Grants: grants, FieldRules: rules})
		return auth.WithPrincipal(ctx, auth.UserPrincipal("reader", set))
	}
	for name, tc := range map[string]struct {
		ctx           context.Context
		shown, others int
		title         string
	}{
		"both collections": {reader(nil, "people", "books"), 1, 0, "One"},
		"people only":      {reader(nil, "people"), 0, 1, ""},
		"hidden field":     {reader([]permission.FieldRule{{Collection: "books", Field: "author", Access: permission.Hidden}}, "people", "books"), 0, 1, ""},
		"hidden title":     {reader([]permission.FieldRule{{Collection: "books", Field: "title", Access: permission.Hidden}}, "people", "books"), 1, 0, ""},
	} {
		usage, err := f.service.UsedIn(tc.ctx, "people", ada.ID)
		if err != nil || len(usage.Entries) != tc.shown || usage.Others != tc.others || (tc.shown > 0 && usage.Entries[0].Title != tc.title) {
			t.Errorf("%s: UsedIn() = %+v, %v", name, usage, err)
		}
	}
	if _, err := f.service.UsedIn(reader(nil, "books"), "people", ada.ID); err == nil {
		t.Error("an entry the caller may not read has no usage to show")
	}
}

// Spec: F-CONT-06, ADR-0082: a term page finds the fields that attach terms to content: the top-level
// reference fields that may point to the classification, in collections of entries.
func TestTheFieldsThatPointToAClassification(t *testing.T) {
	f, _, _ := library(t)
	got, err := f.service.ReferenceFields(t.Context(), "people")
	want := []content.ReferenceField{{Collection: "books", Key: "author"}, {Collection: "books", Key: "editors", Multiple: true}}
	if err != nil || len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("ReferenceFields(people) = %v, %v; want %v (nothing in a group or a repeater)", got, err, want)
	}
	// Global content points to entries without being tagged with terms.
	schema, err := f.service.CompileModel(t.Context(), shape(model.Field{Key: "author", Type: model.Reference, To: []string{"people"}}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.CreateCollection(t.Context(), content.Collection{Handle: "banner", Name: "Banner", Kind: content.KindGlobal}, schema); err != nil {
		t.Fatal(err)
	}
	if got, err := f.service.ReferenceFields(t.Context(), "people"); err != nil || len(got) != 2 {
		t.Errorf("ReferenceFields(people) with a global = %v, %v", got, err)
	}
}
