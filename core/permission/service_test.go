package permission

import (
	"context"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
)

// memoryStore is an in-memory Store that counts role loads, to show compiled sets are cached.
type memoryStore struct {
	roles  map[int64]Role
	users  map[string][]int64
	events []audit.Event
	loads  int
	fail   error
}

func newMemoryStore(roles ...Role) *memoryStore {
	m := &memoryStore{roles: map[int64]Role{}, users: map[string][]int64{}}
	for _, r := range roles {
		m.roles[r.ID] = r
	}
	return m
}

func (m *memoryStore) RolesOf(_ context.Context, userID string) ([]RoleRef, error) {
	var refs []RoleRef
	for _, id := range m.users[userID] {
		refs = append(refs, RoleRef{ID: id, Version: m.roles[id].Version})
	}
	return refs, m.fail
}

func (m *memoryStore) Role(_ context.Context, id int64) (Role, error) {
	m.loads++
	r, ok := m.roles[id]
	if !ok {
		return Role{}, ErrNotFound
	}
	return r, nil
}

func (m *memoryStore) RoleByHandle(_ context.Context, handle string) (Role, error) {
	for _, r := range m.roles {
		if r.Handle == handle {
			return r, nil
		}
	}
	return Role{}, ErrNotFound
}

func (m *memoryStore) CreateRole(_ context.Context, r Role, e audit.Event) (Role, error) {
	r.ID, r.Version = int64(len(m.roles)+1), 1
	m.roles[r.ID] = r
	m.events = append(m.events, e)
	return r, nil
}

func (m *memoryStore) UpdateRole(_ context.Context, r Role, e audit.Event) (Role, error) {
	if m.roles[r.ID].Version != r.Version {
		return Role{}, ErrConflict
	}
	r.Version++
	m.roles[r.ID] = r
	m.events = append(m.events, e)
	return r, nil
}

func (m *memoryStore) SetUserRoles(_ context.Context, userID string, ids []int64, e audit.Event) error {
	m.users[userID] = ids
	m.events = append(m.events, e)
	return nil
}

type actor struct {
	*Set
	id string
}

func (a actor) AuditActor() audit.Actor { return audit.Actor{Kind: audit.User, ID: a.id} }

func fixture(t *testing.T) (*memoryStore, *Service) {
	t.Helper()
	store := newMemoryStore(
		Role{ID: 1, Handle: "admin", Name: "Admin", Unrestricted: true, Version: 1},
		Role{ID: 2, Handle: "editor", Name: "Editor", Grants: grants(t, "entries:articles.update own"), Version: 1},
		Role{ID: 3, Handle: "manager", Name: "Manager", Grants: grants(t, "users.manage all", "entries:articles.update all"), Version: 1},
	)
	return store, NewService(store)
}

// ADR 0013: a set is compiled once per role version; a role change takes effect on the next request.
func TestForCachesPerRoleVersion(t *testing.T) {
	store, s := fixture(t)
	store.users["u1"] = []int64{2}
	ctx := t.Context()
	first, err := s.For(ctx, "u1")
	if err != nil || first.Allows(perm(t, "entries:articles.publish")) || !first.Allows(perm(t, "entries:articles.update")) {
		t.Fatalf("For() = %v, %v", first, err)
	}
	if again, _ := s.For(ctx, "u1"); again != first || store.loads != 1 {
		t.Fatalf("second For() reloaded roles (%d loads) or recompiled", store.loads)
	}
	r := store.roles[2]
	r.Grants = append(grants(t, "entries:articles.publish all"), r.Grants...)
	r.Version++
	store.roles[2] = r
	if next, _ := s.For(ctx, "u1"); !next.Allows(perm(t, "entries:articles.publish")) {
		t.Fatal("role change not applied on the next request")
	}
	if roles, err := s.RolesOf(ctx, "u1"); err != nil || len(roles) != 1 || roles[0].Handle != "editor" {
		t.Fatalf("RolesOf() = %+v, %v", roles, err)
	}
	if none, err := s.For(ctx, "nobody"); err != nil || none.Allows(perm(t, "entries:articles.read")) {
		t.Fatalf("user without roles: %v, %v; want an empty set", none, err)
	}
}

func TestForReportsStoreFailures(t *testing.T) {
	store, s := fixture(t)
	store.users["u1"] = []int64{9}
	if _, err := s.For(t.Context(), "u1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("For() with a missing role = %v, want ErrNotFound", err)
	}
	store.fail = errors.New("down")
	if _, err := s.For(t.Context(), "u1"); err == nil {
		t.Fatal("For() with a failing store = nil")
	}
	if _, err := s.RolesOf(t.Context(), "u1"); err == nil {
		t.Fatal("RolesOf() with a failing store = nil")
	}
}

func TestForBoundsItsCache(t *testing.T) {
	store, s := fixture(t)
	store.users["u1"] = []int64{2}
	for v := range maxCachedSets + 1 {
		r := store.roles[2]
		r.Version = v + 1
		store.roles[2] = r
		if _, err := s.For(t.Context(), "u1"); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.sets) > maxCachedSets {
		t.Fatalf("%d cached sets, want at most %d", len(s.sets), maxCachedSets)
	}
}

// ADR 0013: editing and assigning roles needs users.manage and may only give what the editor holds;
// every change is audited with the request ID.
func TestRoleManagement(t *testing.T) {
	store, s := fixture(t)
	ctx := audit.WithRequestID(t.Context(), "req-7")
	manager := actor{Compile(store.roles[3]), "m"}
	editor := actor{Compile(store.roles[2]), "e"}
	admin := actor{Compile(store.roles[1]), "a"}

	reviewer := Role{Handle: "reviewer", Name: "Reviewer", Grants: grants(t, "entries:articles.update all")}
	if _, err := s.CreateRole(ctx, editor, reviewer); !errors.Is(err, ErrForbidden) {
		t.Fatalf("CreateRole() without users.manage = %v, want ErrForbidden", err)
	}
	if _, err := s.CreateRole(ctx, manager, Role{Handle: "Bad", Name: "x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("CreateRole() of an invalid role = %v, want ErrInvalid", err)
	}
	created, err := s.CreateRole(ctx, manager, reviewer)
	if err != nil {
		t.Fatal(err)
	}
	if e := store.events[len(store.events)-1]; e.Action != "roles.create" || e.RequestID != "req-7" || e.Actor.ID != "m" {
		t.Fatalf("audit event = %+v", e)
	}

	created.Grants = grants(t, "entries:articles.publish all")
	if _, err := s.UpdateRole(ctx, manager, created); !errors.Is(err, ErrForbidden) {
		t.Fatalf("UpdateRole() granting publish = %v, want ErrForbidden", err)
	}
	if _, err := s.UpdateRole(ctx, manager, Role{Handle: "admin", Name: "Admin", Version: 1}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("UpdateRole() stripping the unrestricted role = %v, want ErrForbidden", err)
	}
	if _, err := s.UpdateRole(ctx, manager, Role{Handle: "missing", Name: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateRole() of a missing role = %v, want ErrNotFound", err)
	}
	created.Grants = nil
	if _, err := s.UpdateRole(ctx, admin, created); err != nil {
		t.Fatalf("UpdateRole() = %v", err)
	}
	if _, err := s.UpdateRole(ctx, admin, created); !errors.Is(err, ErrConflict) {
		t.Fatalf("UpdateRole() on a stale version = %v, want ErrConflict", err)
	}
}

func TestAssignRoles(t *testing.T) {
	store, s := fixture(t)
	ctx := t.Context()
	manager := actor{Compile(store.roles[3]), "m"}
	editor := actor{Compile(store.roles[2]), "e"}

	cases := []struct {
		name    string
		by      actor
		before  []int64
		handles []string
		want    error
	}{
		{"without users.manage", editor, nil, []string{"editor"}, ErrForbidden},
		{"gives what it holds", manager, nil, []string{"editor"}, nil},
		{"cannot give unrestricted", manager, nil, []string{"admin"}, ErrForbidden},
		{"cannot take unrestricted away", manager, []int64{1}, []string{"editor"}, ErrForbidden},
		{"unknown role", manager, nil, []string{"ghost"}, ErrNotFound},
		{"unknown current role", manager, []int64{9}, nil, ErrNotFound},
	}
	for _, c := range cases {
		store.users["u"] = c.before
		err := s.AssignRoles(ctx, c.by, "u", c.handles...)
		if (c.want == nil && err != nil) || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: AssignRoles() = %v, want %v", c.name, err, c.want)
		}
	}
	store.fail = errors.New("down")
	if err := s.AssignRoles(ctx, manager, "u"); err == nil {
		t.Error("AssignRoles() with a failing store = nil")
	}
}
