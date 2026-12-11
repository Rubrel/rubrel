package permission

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
)

// RoleRef names one version of a role.
type RoleRef struct {
	ID      int64
	Version int
}

// Store persists roles and role assignments. Every write appends its audit event in the same
// transaction, so a change is never committed without its line in the log.
type Store interface {
	// RolesOf returns the roles of a user, with their current versions; none for an unknown user.
	RolesOf(ctx context.Context, userID string) ([]RoleRef, error)
	Role(ctx context.Context, id int64) (Role, error)
	RoleByHandle(ctx context.Context, handle string) (Role, error)
	CreateRole(ctx context.Context, r Role, e audit.Event) (Role, error)
	// UpdateRole stores r if r.Version is still the current version and bumps it; otherwise it returns
	// ErrConflict, so concurrent edits never overwrite each other.
	UpdateRole(ctx context.Context, r Role, e audit.Event) (Role, error)
	// SetUserRoles replaces the roles of a user.
	SetUserRoles(ctx context.Context, userID string, roleIDs []int64, e audit.Event) error
}

// Actor is who changes roles: a holder of permissions with an identity for the audit log.
type Actor interface {
	Holder
	AuditActor() audit.Actor
}

// manageUsers is what editing roles and assigning them requires: roles are part of user management,
// and both are "permission changes" for the audit log (ADR 0013).
var manageUsers = capability.Permission{Resource: "users", Action: capability.Manage}

// maxCachedSets bounds the compiled sets kept in memory; old role versions are never asked for again.
const maxCachedSets = 1024

// Service compiles permission sets and manages roles. It is safe for concurrent use.
type Service struct {
	store Store
	mu    sync.Mutex
	roles map[RoleRef]Role
	sets  map[string]*Set
}

// NewService returns a service using store.
func NewService(store Store) *Service {
	return &Service{store: store, roles: map[RoleRef]Role{}, sets: map[string]*Set{}}
}

// For returns the compiled permissions of a user. It costs one query for the user's role versions;
// roles are compiled once per version, so a role change takes effect on the next request.
func (s *Service) For(ctx context.Context, userID string) (*Set, error) {
	refs, err := s.store.RolesOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(refs, func(a, b RoleRef) int { return cmp.Compare(a.ID, b.ID) })
	key := cacheKey(refs)
	s.mu.Lock()
	set, ok := s.sets[key]
	s.mu.Unlock()
	if ok {
		return set, nil
	}
	roles, err := s.load(ctx, refs)
	if err != nil {
		return nil, err
	}
	set = Compile(roles...)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sets) >= maxCachedSets {
		s.sets, s.roles = map[string]*Set{}, map[RoleRef]Role{}
	}
	s.sets[key] = set
	return set, nil
}

// RolesOf returns the roles of a user, from the cache when their versions are known.
func (s *Service) RolesOf(ctx context.Context, userID string) ([]Role, error) {
	refs, err := s.store.RolesOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.load(ctx, refs)
}

func (s *Service) load(ctx context.Context, refs []RoleRef) ([]Role, error) {
	roles := make([]Role, 0, len(refs))
	for _, ref := range refs {
		r, err := s.role(ctx, ref)
		if err != nil {
			return nil, err
		}
		roles = append(roles, r)
	}
	return roles, nil
}

func (s *Service) role(ctx context.Context, ref RoleRef) (Role, error) {
	s.mu.Lock()
	r, ok := s.roles[ref]
	s.mu.Unlock()
	if ok {
		return r, nil
	}
	r, err := s.store.Role(ctx, ref.ID)
	if err != nil {
		return Role{}, err
	}
	s.mu.Lock()
	s.roles[RoleRef{ID: r.ID, Version: r.Version}] = r
	s.mu.Unlock()
	return r, nil
}

func cacheKey(refs []RoleRef) string {
	var b strings.Builder
	for _, r := range refs {
		b.WriteString(strconv.FormatInt(r.ID, 10) + ":" + strconv.Itoa(r.Version) + ",")
	}
	return b.String()
}

// CreateRole stores a new role, which by may only hold permissions it holds itself.
func (s *Service) CreateRole(ctx context.Context, by Actor, r Role) (Role, error) {
	if err := s.mayGive(by, r); err != nil {
		return Role{}, err
	}
	return s.store.CreateRole(ctx, r, audit.New(ctx, by.AuditActor(), "roles.create", r.Handle))
}

// UpdateRole replaces a role read at version r.Version. by must cover both the current role and the
// new one, so nobody strips a role of permissions they could not have given.
func (s *Service) UpdateRole(ctx context.Context, by Actor, r Role) (Role, error) {
	current, err := s.store.RoleByHandle(ctx, r.Handle)
	if err != nil {
		return Role{}, err
	}
	if err := s.mayGive(by, r, current); err != nil {
		return Role{}, err
	}
	r.ID = current.ID
	return s.store.UpdateRole(ctx, r, audit.New(ctx, by.AuditActor(), "roles.update", r.Handle))
}

// AssignRoles replaces the roles of a user. by must cover the roles given and the roles taken away.
func (s *Service) AssignRoles(ctx context.Context, by Actor, userID string, handles ...string) error {
	if _, ok := by.Scope(manageUsers); !ok {
		return fmt.Errorf("assign roles: %s required: %w", manageUsers, ErrForbidden)
	}
	refs, err := s.store.RolesOf(ctx, userID)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(handles))
	for _, h := range handles {
		r, err := s.store.RoleByHandle(ctx, h)
		if err != nil {
			return err
		}
		if err := Covers(by, r); err != nil {
			return err
		}
		ids = append(ids, r.ID)
	}
	for _, ref := range refs {
		r, err := s.role(ctx, ref)
		if err != nil {
			return err
		}
		if err := Covers(by, r); err != nil {
			return err
		}
	}
	return s.store.SetUserRoles(ctx, userID, ids, audit.New(ctx, by.AuditActor(), "roles.assign", userID))
}

func (s *Service) mayGive(by Actor, roles ...Role) error {
	if _, ok := by.Scope(manageUsers); !ok {
		return fmt.Errorf("edit roles: %s required: %w", manageUsers, ErrForbidden)
	}
	if err := roles[0].Validate(); err != nil {
		return err
	}
	for _, r := range roles {
		if err := Covers(by, r); err != nil {
			return err
		}
	}
	return nil
}
