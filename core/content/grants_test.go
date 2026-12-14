package content_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-USR-01, F-USR-03, ADR-0013: the default roles receive their grants on a new collection,
// never more than its creator holds, and every change of the collections is in the audit log.

// held lists "role action scope" for the grants on a collection.
func (f *flow) held(handle string) []string {
	f.t.Helper()
	rows, err := f.db.Query(f.t.Context(), `SELECT r.handle || ' ' || split_part(p.permission, '.', 2) || ' ' || p.scope
		FROM permissions p JOIN roles r ON r.id = p.role_id WHERE p.permission LIKE 'entries:' || $1 || '.%' ORDER BY 1`, handle)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, line)
	}
	return out
}

func of(lines []string, role string) string {
	var out []string
	for _, l := range lines {
		if rest, ok := strings.CutPrefix(l, role+" "); ok {
			out = append(out, rest)
		}
	}
	return strings.Join(out, ", ")
}

func (f *flow) collect(ctx context.Context, c content.Collection) {
	f.t.Helper()
	c.Name = c.Handle
	if _, err := f.service.CreateCollection(ctx, c, json.RawMessage(`{"type": "object"}`)); err != nil {
		f.t.Fatal(err)
	}
}

func TestDefaultRolesFollowTheRolesTable(t *testing.T) {
	f := newFlow(t)
	f.collect(t.Context(), content.Collection{Handle: "posts"})
	f.collect(t.Context(), content.Collection{Handle: "tags", Classification: true})
	all := "create all, delete all, publish all, read all, update all"
	for handle, want := range map[string]map[string]string{
		"posts": {"site_admin": all, "managing_editor": all,
			"editor": "create all, read own, update own", "ai_agent": "create all, read all, update all"},
		"tags": {"site_admin": all, "managing_editor": all, "editor": "read all", "ai_agent": "read all"},
	} {
		lines := f.held(handle)
		for role, grants := range want {
			if got := of(lines, role); got != grants {
				t.Errorf("%s on %s = %q, want %q", role, handle, got, grants)
			}
		}
	}
	c, err := f.service.Collection(t.Context(), "tags")
	if err != nil || !c.Classification {
		t.Fatalf("Collection() = %+v, %v; want a classification", c, err)
	}
	c.Classification, c.Name = false, "Tags"
	if c, err = f.service.UpdateCollection(t.Context(), c); err != nil || !c.Classification {
		t.Fatalf("UpdateCollection() = %+v, %v; it stays a classification", c, err)
	}
}

func TestACreatorGivesNoMoreThanTheyHold(t *testing.T) {
	f := newFlow(t)
	grant := func(action capability.Action, scope permission.Scope) permission.Grant {
		return permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "notes", Action: action}, Scope: scope}
	}
	modeller := permission.Compile(permission.Role{Handle: "modeller",
		Grants: []permission.Grant{grant(capability.Read, permission.Own), grant(capability.Create, permission.All)}})
	f.collect(auth.WithPrincipal(t.Context(), auth.UserPrincipal("m", modeller)), content.Collection{Handle: "notes"})
	lines := f.held("notes")
	for _, line := range lines {
		if !slices.Contains([]string{"read own", "create all"}, line[strings.Index(line, " ")+1:]) {
			t.Errorf("granted beyond the creator: %s", line)
		}
	}
	if got := of(lines, "site_admin"); got != "create all, read own" {
		t.Errorf("site_admin = %q", got)
	}
}

func TestCollectionChangesAreAuditedAndDeletionTakesTheGrantsBack(t *testing.T) {
	f := newFlow(t)
	f.collect(t.Context(), content.Collection{Handle: "posts"})
	c, err := f.service.Collection(t.Context(), "posts")
	if err == nil {
		_, err = f.service.UpdateCollection(t.Context(), c)
	}
	if err == nil {
		err = f.service.DeleteCollection(t.Context(), "posts")
	}
	if err != nil {
		t.Fatal(err)
	}
	if left := f.held("posts"); len(left) != 0 {
		t.Errorf("grants left on a deleted collection: %v", left)
	}
	var actions string
	if err := f.db.QueryRow(t.Context(), `SELECT string_agg(action, ' ' ORDER BY id) FROM audit_log WHERE target = 'posts'`).
		Scan(&actions); err != nil || actions != "collection.create collection.update collection.delete" {
		t.Fatalf("audit = %q, %v", actions, err)
	}
}
