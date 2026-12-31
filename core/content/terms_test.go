package content_test

import (
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-IA-02, ADR-0082: the fields of an entry that hold terms, and the terms they may take.
func TestTheTermsAnEntryMayTake(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	post := m.add("posts", "one", about(m.go1, m.web))
	fields, err := m.service.TermFields(ctx, post)
	if err != nil || len(fields) != 2 || fields[0].Key != "topics" || !fields[0].Multiple || !slices.Equal(fields[0].Terms, idsOf([]content.Entry{m.go1, m.web})) ||
		fields[1].Key != "main" || fields[1].Multiple || !slices.Equal(fields[1].To, []string{"topics"}) {
		t.Errorf("fields = %+v, %v", fields, err)
	}
	if fields, err := m.service.TermFields(ctx, m.css); err != nil || len(fields) != 0 {
		t.Errorf("the parent of a term is a term: %+v, %v", fields, err)
	}
	limited := user(ctx, "u", permission.Compile(permission.Role{Handle: "r", Grants: []permission.Grant{
		{Permission: capability.Permission{Resource: "entries", Qualifier: "posts", Action: capability.Read}, Scope: permission.All},
	}, FieldRules: []permission.FieldRule{{Collection: "posts", Field: "topics", Access: permission.Hidden}}}))
	if fields, err := m.service.TermFields(limited, post); err != nil || len(fields) != 1 || fields[0].Key != "main" {
		t.Errorf("with a hidden field: %+v, %v", fields, err)
	}

	terms, err := m.service.Terms(ctx, "topics", "en")
	if err != nil || len(terms) != 3 || !slices.Contains(terms, content.Term{ID: m.go1.ID, Name: "go"}) {
		t.Errorf("terms = %+v, %v", terms, err)
	}
	if terms, err := m.service.Terms(ctx, "topics", "fr"); err != nil || len(terms) != 0 {
		t.Errorf("in another language: %+v, %v", terms, err)
	}
	if _, err := m.service.Terms(ctx, "nothing", "en"); err == nil {
		t.Error("a classification that does not exist has terms")
	}
	f := newFlow(t)
	if fields, err := f.service.TermFields(ctx, f.create(ctx, "a", "A")); err != nil || fields != nil {
		t.Errorf("a site without a classification: %+v, %v", fields, err)
	}
}
