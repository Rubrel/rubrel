package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// F-EDIT-02, ADR 0080: blocks a template locks stay as they are for whoever does not manage templates.

func docWith(blocks ...string) json.RawMessage {
	return json.RawMessage(`{"title": "T", "body": {"type": "doc", "content": [` + strings.Join(blocks, ",") + `]}}`)
}

const (
	intro = `{"type": "paragraph", "attrs": {"id": "i"}, "content": [{"type": "text", "text": "Intro"}]}`
	band  = `{"type": "section", "attrs": {"id": "band", "locked": true}, "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Fixed"}]}]}`
	// The same band with its keys in another order and a number written another way: still the same band.
	bandReordered = `{"content": [{"content": [{"text": "Fixed", "type": "text"}], "type": "paragraph"}], "attrs": {"locked": true, "id": "band"}, "type": "section"}`
	bandChanged   = `{"type": "section", "attrs": {"id": "band", "locked": true}, "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Changed"}]}]}`
	bandUnlocked  = `{"type": "section", "attrs": {"id": "band"}, "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Fixed"}]}]}`
	otherBand     = `{"type": "section", "attrs": {"id": "other", "locked": true}, "content": []}`
	// A locked block inside a section that is not locked, and a lock inside a locked block.
	nested = `{"type": "section", "attrs": {"id": "outer"}, "content": [{"type": "group", "attrs": {"id": "inner", "locked": true}, "content": [{"type": "section", "attrs": {"id": "deep", "locked": true}}]}]}`
)

func templateManager() context.Context {
	role := permission.Role{Handle: "m", Name: "M", Grants: []permission.Grant{
		{Permission: capability.Permission{Resource: "templates", Action: capability.Manage}, Scope: permission.All}}}
	for _, a := range everything {
		role.Grants = append(role.Grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "news", Action: a}, Scope: permission.All})
	}
	return user(context.Background(), "manager", permission.Compile(role))
}

func TestLockedBlocksStayAsTheyAreForAnEditor(t *testing.T) {
	f := newFlow(t)
	editor := user(t.Context(), "editor", grants(permission.All, everything...))
	manager := templateManager()
	if _, err := f.service.ReviseSchema(t.Context(), "news", 1, json.RawMessage(`{"type": "object", "properties": {
		"title": {"type": "string"}, "body": {"type": "object"}}}`)); err != nil {
		t.Fatal(err)
	}
	// An entry comes with its locks: that is how a template is applied.
	e, err := f.service.CreateEntry(editor, content.Entry{Collection: "news", Slug: "a", Data: docWith(intro, band)})
	if err != nil {
		t.Fatalf("CreateEntry with locked blocks = %v", err)
	}
	save := func(ctx context.Context, data json.RawMessage) error {
		_, err := f.service.UpdateEntry(ctx, content.Entry{Collection: "news", ID: e.ID, Data: data})
		return err
	}
	for name, data := range map[string]json.RawMessage{
		"changed":      docWith(intro, bandChanged),
		"removed":      docWith(intro),
		"unlocked":     docWith(intro, bandUnlocked),
		"another lock": docWith(intro, band, otherBand),
		"no document":  json.RawMessage(`{"title": "T"}`),
		"not a doc":    json.RawMessage(`{"title": "T", "body": {"type": "paragraph"}}`),
	} {
		if err := save(editor, data); !errors.Is(err, content.ErrForbidden) {
			t.Errorf("%s: save = %v; want forbidden", name, err)
		}
	}
	// What is not locked is free, the lock may sit anywhere among it, and the same band written another way is the same band.
	for name, data := range map[string]json.RawMessage{
		"text before it":  docWith(strings.Replace(intro, "Intro", "Edited", 1), band),
		"a block between": docWith(intro, intro, band),
		"moved up":        docWith(band, intro),
		"reordered keys":  docWith(intro, bandReordered),
	} {
		if err := save(editor, data); err != nil {
			t.Errorf("%s: save = %v", name, err)
		}
	}
	// Restoring an older revision is no way round the lock.
	if err := save(manager, docWith(intro, bandChanged)); err != nil {
		t.Fatalf("a manager of templates changes the band: %v", err)
	}
	unlocked, err := f.service.UpdateEntry(manager, content.Entry{Collection: "news", ID: e.ID, Data: docWith(intro, bandUnlocked)})
	if err != nil {
		t.Fatalf("a manager of templates unlocks it: %v", err)
	}
	if err := save(manager, docWith(intro, band)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Restore(editor, "news", e.ID, unlocked.Revision, nil); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("an editor restored the revision without the lock: %v", err)
	}
	if _, err := f.service.Restore(manager, "news", e.ID, unlocked.Revision, nil); err != nil {
		t.Errorf("a manager of templates restored it: %v", err)
	}
}

func TestLocksInsideLocksAndTheServersOwnWrites(t *testing.T) {
	f := newFlow(t)
	editor := user(t.Context(), "editor", grants(permission.All, everything...))
	if _, err := f.service.ReviseSchema(t.Context(), "news", 1, json.RawMessage(`{"type": "object", "properties": {
		"title": {"type": "string"}, "body": {"type": "object"}}}`)); err != nil {
		t.Fatal(err)
	}
	e, err := f.service.CreateEntry(t.Context(), content.Entry{Collection: "news", Slug: "n", Data: docWith(nested)})
	if err != nil {
		t.Fatal(err)
	}
	// What is inside a locked block is part of it: it is the outer lock that is compared.
	changedDeep := strings.Replace(nested, `"id": "deep", "locked": true`, `"id": "deep"`, 1)
	if _, err := f.service.UpdateEntry(editor, content.Entry{Collection: "news", ID: e.ID, Data: docWith(changedDeep)}); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("changing the inside of a locked block = %v", err)
	}
	// A write with no caller is the server's own (a migration, a scheduler): it may.
	if _, err := f.service.UpdateEntry(t.Context(), content.Entry{Collection: "news", ID: e.ID, Data: docWith(changedDeep)}); err != nil {
		t.Errorf("the server's own write = %v", err)
	}
	// A field that is not a document, or holds text where blocks go, locks nothing.
	plain, err := f.service.CreateEntry(editor, content.Entry{Collection: "news", Slug: "plain", Data: docWith(intro)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.UpdateEntry(editor, content.Entry{Collection: "news", ID: plain.ID, Data: json.RawMessage(`{"title": "T", "body": {"type": "doc", "content": ["text", {"type": "paragraph"}]}}`)}); err != nil {
		t.Errorf("a document of plain text = %v", err)
	}
}
