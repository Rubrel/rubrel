package permission

import (
	"errors"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
)

func perm(t *testing.T, s string) capability.Permission {
	t.Helper()
	p, err := capability.ParsePermission(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func grants(t *testing.T, spec ...string) []Grant {
	t.Helper()
	out := make([]Grant, 0, len(spec))
	for _, s := range spec {
		p, scope, _ := strings.Cut(s, " ")
		out = append(out, Grant{Permission: perm(t, p), Scope: Scope(scope)})
	}
	return out
}

// ADR 0013: roles are validated on their own; an agent role never holds a forbidden permission.
func TestRoleValidate(t *testing.T) {
	ok := Role{Handle: "editor", Name: "Editor", Grants: grants(t, "entries:articles.update own", "assets.read all"),
		FieldRules: []FieldRule{{Collection: "articles", Field: "notes", Access: Hidden}}}
	if err := ok.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	cases := map[string]func(r *Role){
		"bad handle":            func(r *Role) { r.Handle = "Editor" },
		"no name":               func(r *Role) { r.Name = "" },
		"agent unrestricted":    func(r *Role) { r.ForAgents, r.Unrestricted = true, true },
		"bad scope":             func(r *Role) { r.Grants[0].Scope = "some" },
		"unknown resource":      func(r *Role) { r.Grants[0].Permission.Resource = "pages" },
		"granted twice":         func(r *Role) { r.Grants = append(r.Grants, r.Grants[0]) },
		"agent publishes":       func(r *Role) { r.ForAgents = true; r.Grants = grants(t, "entries:articles.publish all") },
		"agent manages users":   func(r *Role) { r.ForAgents = true; r.Grants = grants(t, "users.read all") },
		"field rule collection": func(r *Role) { r.FieldRules[0].Collection = "Bad" },
		"field rule field":      func(r *Role) { r.FieldRules[0].Field = "" },
		"field rule access":     func(r *Role) { r.FieldRules[0].Access = ReadWrite },
		"field rule twice":      func(r *Role) { r.FieldRules = append(r.FieldRules, r.FieldRules[0]) },
	}
	for name, mutate := range cases {
		r := ok
		r.Grants = append([]Grant(nil), ok.Grants...)
		r.FieldRules = append([]FieldRule(nil), ok.FieldRules...)
		mutate(&r)
		if err := r.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Validate() = %v, want ErrInvalid", name, err)
		}
	}
}

// ADR 0013: deny by default, union of roles with the widest scope, no wildcard but the unrestricted role.
func TestCompileDecisions(t *testing.T) {
	editor := Role{Handle: "editor", Grants: grants(t, "entries:articles.update own", "entries:articles.read all")}
	managing := Role{Handle: "managing", Grants: grants(t, "entries:articles.update all", "entries:articles.publish all")}
	cases := []struct {
		name      string
		roles     []Role
		perm      string
		wantScope Scope
		wantOK    bool
	}{
		{"no role denies", nil, "entries:articles.read", "", false},
		{"granted own", []Role{editor}, "entries:articles.update", Own, true},
		{"not granted", []Role{editor}, "entries:articles.publish", "", false},
		{"other collection", []Role{editor}, "entries:pages.read", "", false},
		{"union widens scope", []Role{editor, managing}, "entries:articles.update", All, true},
		{"union order does not matter", []Role{managing, editor}, "entries:articles.update", All, true},
		{"union adds", []Role{editor, managing}, "entries:articles.publish", All, true},
		{"unrestricted covers future collections", []Role{{Handle: "admin", Unrestricted: true}}, "entries:later.delete", All, true},
	}
	for _, c := range cases {
		s := Compile(c.roles...)
		scope, ok := s.Scope(perm(t, c.perm))
		if scope != c.wantScope || ok != c.wantOK || s.Allows(perm(t, c.perm)) != c.wantOK {
			t.Errorf("%s: Scope(%s) = %q, %v; want %q, %v", c.name, c.perm, scope, ok, c.wantScope, c.wantOK)
		}
	}
}

// ADR 0013: a field without a rule follows its collection; with several roles, the most open rule of
// the roles granting the collection wins, and a role granting nothing on the collection does not count.
func TestCompileFieldRules(t *testing.T) {
	hides := Role{Handle: "a", Grants: grants(t, "entries:articles.read all"), FieldRules: []FieldRule{
		{Collection: "articles", Field: "notes", Access: Hidden},
		{Collection: "articles", Field: "price", Access: Hidden},
		{Collection: "pages", Field: "notes", Access: Hidden},
	}}
	readsPrice := Role{Handle: "b", Grants: grants(t, "entries:articles.read all"), FieldRules: []FieldRule{
		{Collection: "articles", Field: "price", Access: ReadOnly},
		{Collection: "articles", Field: "notes", Access: Hidden},
	}}
	opens := Role{Handle: "c", Grants: grants(t, "entries:articles.read all")}
	elsewhere := Role{Handle: "d", Grants: grants(t, "assets.read all")}

	cases := []struct {
		name  string
		roles []Role
		field string
		want  FieldAccess
	}{
		{"no rule", []Role{hides}, "title", ReadWrite},
		{"hidden", []Role{hides}, "notes", Hidden},
		{"most open rule", []Role{hides, readsPrice}, "price", ReadOnly},
		{"both hide", []Role{hides, readsPrice}, "notes", Hidden},
		{"a role without rule opens", []Role{hides, opens}, "notes", ReadWrite},
		{"a role without rule opens, first", []Role{opens, hides}, "notes", ReadWrite},
		{"unrelated role does not open", []Role{hides, elsewhere}, "notes", Hidden},
		{"unrestricted sees all", []Role{hides, {Handle: "x", Unrestricted: true}}, "notes", ReadWrite},
	}
	for _, c := range cases {
		s := Compile(c.roles...)
		if got := s.FieldAccess("articles", c.field); got != c.want {
			t.Errorf("%s: FieldAccess(articles, %s) = %s, want %s", c.name, c.field, got, c.want)
		}
	}
	if got := Compile(hides).RestrictedFields("articles"); len(got) != 2 {
		t.Errorf("RestrictedFields() = %v, want notes and price", got)
	}
	if got := Compile(hides).RestrictedFields("pages"); len(got) != 0 {
		t.Errorf("RestrictedFields(pages) = %v: the role grants nothing on pages", got)
	}
	if got := Compile(Role{Unrestricted: true}).RestrictedFields("articles"); len(got) != 0 {
		t.Errorf("unrestricted RestrictedFields() = %v, want none", got)
	}
	if Hidden.CanRead() || Hidden.CanWrite() || ReadOnly.CanWrite() || !ReadOnly.CanRead() || !ReadWrite.CanWrite() {
		t.Error("FieldAccess predicates are inconsistent")
	}
}

// ADR 0013: no role can grant what its editor does not hold.
func TestCovers(t *testing.T) {
	editor := Compile(Role{Handle: "e", Grants: grants(t, "entries:articles.update own", "entries:articles.read all"),
		FieldRules: []FieldRule{{Collection: "articles", Field: "notes", Access: ReadOnly}}})
	cases := []struct {
		name string
		role Role
		ok   bool
	}{
		{"subset", Role{Grants: grants(t, "entries:articles.read own"), FieldRules: []FieldRule{{Collection: "articles", Field: "notes", Access: Hidden}}}, true},
		{"same field rule", Role{Grants: grants(t, "entries:articles.read all"), FieldRules: []FieldRule{{Collection: "articles", Field: "notes", Access: ReadOnly}}}, true},
		{"permission not held", Role{Grants: grants(t, "entries:articles.publish all")}, false},
		{"wider scope", Role{Grants: grants(t, "entries:articles.update all")}, false},
		{"opens a field", Role{Grants: grants(t, "entries:articles.read all")}, false},
		{"unrestricted", Role{Unrestricted: true}, false},
	}
	for _, c := range cases {
		err := Covers(editor, c.role)
		if (err == nil) != c.ok || (err != nil && !errors.Is(err, ErrForbidden)) {
			t.Errorf("%s: Covers() = %v, want ok=%v", c.name, err, c.ok)
		}
	}
	if err := Covers(Compile(Role{Unrestricted: true}), Role{Unrestricted: true}); err != nil {
		t.Errorf("unrestricted editor: Covers() = %v", err)
	}
}
