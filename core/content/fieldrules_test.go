package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/permission"
)

// ADR 0013, F-USR-01: field rules apply to everything that leaves the service and comes into it.

const secret = "s3cret"

// restricted returns a caller holding every entry permission on news, who may not read "notes" and may
// not write "rank".
func restricted(t *testing.T, f *flow) (ctx context.Context, full content.Entry) {
	t.Helper()
	role := permission.Role{Handle: "r", Name: "R", FieldRules: []permission.FieldRule{
		{Collection: "news", Field: "notes", Access: permission.Hidden},
		{Collection: "news", Field: "rank", Access: permission.ReadOnly},
	}}
	for _, a := range everything {
		role.Grants = append(role.Grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "news", Action: a}, Scope: permission.All})
	}
	if _, err := f.service.ReviseSchema(t.Context(), "news", 1, json.RawMessage(`{"type": "object", "properties": {
		"title": {"type": "string"}, "notes": {"type": "string", "maxLength": 20}, "rank": {"type": "integer"}}}`)); err != nil {
		t.Fatal(err)
	}
	full, err := f.service.CreateEntry(t.Context(), content.Entry{Collection: "news", Slug: "a",
		Data: json.RawMessage(`{"title": "One", "notes": "` + secret + `", "rank": 9007199254740993}`)})
	if err != nil {
		t.Fatal(err)
	}
	return user(t.Context(), "limited", permission.Compile(role)), full
}

func clean(t *testing.T, what string, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) {
		t.Errorf("%s shows the hidden field: %s", what, raw)
	}
}

// stored is the data of the entry with every field.
func (f *flow) stored(id string) string {
	f.t.Helper()
	return string(f.must(f.service.Entry(f.t.Context(), "news", id)).Data)
}

func TestAHiddenFieldLeavesNoResponse(t *testing.T) {
	f := newFlow(t)
	ctx, e := restricted(t, f)
	f.must(f.service.Publish(t.Context(), "news", e.ID, content.Transition{}))

	got := f.must(f.service.Entry(ctx, "news", e.ID))
	clean(t, "Entry", got)
	page, err := f.service.Entries(ctx, "news", content.QueryParams{})
	if err != nil || len(page.Entries) != 1 {
		t.Fatal(page, err)
	}
	clean(t, "Entries", page.Entries)
	published, err := f.service.PublishedEntries(ctx, "news", content.QueryParams{})
	if err != nil {
		t.Fatal(err)
	}
	clean(t, "PublishedEntries", published.Entries)
	for name, query := range map[string]content.QueryParams{
		"filter": {Filter: `{"notes": "` + secret + `"}`},
		"fields": {Fields: "notes"},
		"sort":   {Sort: "notes"},
	} {
		var bad *content.QueryError
		if _, err := f.service.Entries(ctx, "news", query); !errors.As(err, &bad) || bad.Issues[0].Code != content.CodeUnknownField {
			t.Errorf("%s on a hidden field = %v, want unknown_field", name, err)
		}
	}
	if _, err := f.service.Fields(ctx, "news", "notes"); !errors.Is(err, content.ErrInvalidQuery) {
		t.Errorf("Fields(notes) = %v", err)
	}
	clean(t, "a transition", f.must(f.service.Submit(ctx, "news", f.edit(t.Context(), e, "Changed").ID, content.Transition{})))
	all, _, err := f.service.Revisions(ctx, "news", e.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	clean(t, "Revisions", all)
	one, err := f.service.Revision(ctx, "news", e.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	clean(t, "Revision", one)
	diff, err := f.service.Compare(ctx, "news", e.ID, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	clean(t, "Compare", diff)
	if got := content.HiddenFields(ctx, "news"); !slices.Equal(got, []string{"notes"}) {
		t.Errorf("HiddenFields() = %v", got)
	}
}

func TestAWriteKeepsWhatTheCallerMayNotWrite(t *testing.T) {
	f := newFlow(t)
	ctx, e := restricted(t, f)
	update := func(data string) (content.Entry, error) {
		return f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: e.ID, Data: json.RawMessage(data)})
	}
	kept := func(what string) {
		t.Helper()
		if got := f.stored(e.ID); !strings.Contains(got, secret) || !strings.Contains(got, "9007199254740993") {
			t.Fatalf("%s lost a restricted field: %s", what, got)
		}
	}

	out, err := update(`{"title": "Two"}`)
	if err != nil {
		t.Fatal(err)
	}
	clean(t, "UpdateEntry", out)
	kept("an update without the fields")
	// A read-only field may be sent back as it is.
	if _, err := update(`{"title": "Three", "rank": 9007199254740993}`); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{`{"notes": "` + secret + `"}`, `{"notes": "guess"}`, `{"rank": 9007199254740992}`} {
		var refused *content.ForbiddenFieldsError
		if _, err := update(data); !errors.As(err, &refused) || !errors.Is(err, content.ErrForbidden) || refused.Error() == "" {
			t.Errorf("update %s = %v, want the field refused", data, err)
		}
	}
	for _, data := range []string{`[1]`, `null`} {
		if _, err := update(data); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("update %s = %v", data, err)
		}
	}
}

func TestAutosaveRestoreAndCreateFollowTheFieldRules(t *testing.T) {
	f := newFlow(t)
	ctx, e := restricted(t, f)
	saved, err := f.service.Autosave(ctx, content.Entry{Collection: "news", ID: e.ID, Data: json.RawMessage(`{"title": "Typing"}`)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	clean(t, "Autosave", saved)
	if _, err := f.service.Autosave(ctx, content.Entry{Collection: "news", ID: e.ID, Data: json.RawMessage(`{"notes": "x"}`)}, 0); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("autosave of a hidden field = %v", err)
	}
	// A restore brings back what the caller may write, and keeps the rest as it now is.
	if _, err := f.service.UpdateEntry(t.Context(), content.Entry{Collection: "news", ID: e.ID, Data: json.RawMessage(`{"title": "Now", "notes": "newer", "rank": 2}`)}); err != nil {
		t.Fatal(err)
	}
	restored := f.must(f.service.Restore(ctx, "news", e.ID, 1, func(_ context.Context, stored, next json.RawMessage) error {
		clean(t, "the guard", []json.RawMessage{stored, next})
		return nil
	}))
	if title(restored.Data) != "One" || !strings.Contains(f.stored(e.ID), "newer") || !strings.Contains(f.stored(e.ID), `"rank": 2`) {
		t.Fatalf("restored = %s, stored %s", restored.Data, f.stored(e.ID))
	}
	created, err := f.service.CreateEntry(ctx, content.Entry{Collection: "news", Slug: "b", Data: json.RawMessage(`{"title": "B"}`)})
	if err != nil {
		t.Fatal(err)
	}
	clean(t, "CreateEntry", created)
	if _, err := f.service.CreateEntry(ctx, content.Entry{Collection: "news", Slug: "c", Data: json.RawMessage(`{"rank": 1}`)}); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("create with a read-only field = %v", err)
	}
}

func TestValidationFailuresDoNotDescribeHiddenFields(t *testing.T) {
	f := newFlow(t)
	ctx, e := restricted(t, f)
	// The schema tightens: the stored hidden value no longer fits.
	tighten(t, f.db, "news", 2, `{"type": "object", "properties": {
		"title": {"type": "string"}, "notes": {"type": "string", "maxLength": 2}}}`)
	_, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: e.ID, Data: json.RawMessage(`{"title": 1}`)})
	if !errors.Is(err, content.ErrInvalid) || strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "notes") {
		t.Fatalf("UpdateEntry() = %v", err)
	}
}

// The write of an AI is conditional on the draft status, in the statement that writes.
func TestAWriteCanBeConditionalOnStatusAndRevision(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	e := f.create(ctx, "a", "A")
	write := func(expect content.Expect) error {
		_, err := f.service.UpdateEntryIf(ctx, content.Entry{Collection: "news", ID: e.ID, Data: doc("B")}, expect)
		return err
	}
	if err := write(content.Expect{Status: content.Draft, Revision: 2}); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("stale revision = %v", err)
	}
	if err := write(content.Expect{Status: content.Draft, Revision: 1}); err != nil {
		t.Fatal(err)
	}
	f.must(f.service.Submit(ctx, "news", e.ID, content.Transition{}))
	if err := write(content.Expect{Status: content.Draft}); !errors.Is(err, content.ErrConflict) {
		t.Fatalf("write to an entry in review = %v", err)
	}
	if got := f.must(f.service.Entry(ctx, "news", e.ID)); got.Revision != 2 {
		t.Fatalf("a refused write changed the entry: %+v", got)
	}
}

// ADR 0013: the schema a restricted caller sees names no hidden field.
func TestTheVisibleSchemaNamesNoHiddenField(t *testing.T) {
	f := newFlow(t)
	ctx, _ := restricted(t, f)
	schema := json.RawMessage(`{"type": "object", "properties": {"title": {"type": "string"}, "notes": {"type": "string"}},
		"required": ["title", "notes"], "$defs": {"d": {}}, "dependentRequired": {"title": ["notes"]}}`)
	got := string(content.VisibleSchema(ctx, "news", schema))
	if strings.Contains(got, "notes") || !strings.Contains(got, `"required":["title"]`) || !strings.Contains(got, `"$defs"`) {
		t.Errorf("VisibleSchema() = %s", got)
	}
	if got := content.VisibleSchema(t.Context(), "news", schema); string(got) != string(schema) {
		t.Errorf("VisibleSchema() without rules = %s", got)
	}
	if got := content.ReadOnlyFields(ctx, "news"); !slices.Equal(got, []string{"rank"}) {
		t.Errorf("ReadOnlyFields() = %v", got)
	}
}

// tighten publishes a schema the stored entries need not fit, as a site could before F-CONT-09 was
// enforced.
func tighten(t *testing.T, db *database.Pool, collection string, basedOn int, schema string) {
	t.Helper()
	_, err := postgres.NewRepository(db).ApplySchema(t.Context(), []content.SchemaChange{{
		Kind: content.CollectionDefinition, Handle: collection, BasedOn: basedOn, Schema: json.RawMessage(schema),
		Event: audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "schema.update"},
	}}, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
}
