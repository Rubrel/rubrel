package permission

import (
	"fmt"
	"maps"

	"github.com/rubrel/rubrel/core/capability"
)

// Holder is anything that holds permissions: a compiled Set, or an authenticated principal whose token
// narrows its owner's Set.
type Holder interface {
	// Scope returns the widest scope with which p is held, and whether it is held at all.
	Scope(p capability.Permission) (Scope, bool)
	// Unrestricted reports whether every permission is held, including on future collections.
	Unrestricted() bool
	// FieldAccess returns the access to one field. It does not check the collection's permission.
	FieldAccess(collection, field string) FieldAccess
	// RestrictedFields returns the fields of a collection that are not ReadWrite.
	RestrictedFields(collection string) map[string]FieldAccess
}

// Set is the compiled union of a user's roles. It is immutable, so one Set serves concurrent requests.
type Set struct {
	unrestricted bool
	grants       map[capability.Permission]Scope
	// fields holds, per collection, the fields restricted by every role that grants the collection,
	// with the most open of their rules: a role without a rule for a field opens it (union of roles).
	fields map[string]map[string]FieldAccess
}

var _ Holder = (*Set)(nil)

// Compile returns the union of roles. No role means no permission (deny by default).
func Compile(roles ...Role) *Set {
	s := &Set{grants: map[capability.Permission]Scope{}, fields: map[string]map[string]FieldAccess{}}
	byCollection := map[string][]Role{}
	for _, r := range roles {
		s.unrestricted = s.unrestricted || r.Unrestricted
		for _, g := range r.Grants {
			if held, ok := s.grants[g.Permission]; !ok || !held.Includes(g.Scope) {
				s.grants[g.Permission] = g.Scope
			}
		}
		for c := range r.collections() {
			byCollection[c] = append(byCollection[c], r)
		}
	}
	for c, granting := range byCollection {
		if restricted := commonRestrictions(c, granting); len(restricted) > 0 {
			s.fields[c] = restricted
		}
	}
	return s
}

// commonRestrictions returns the fields of collection that every role restricts, at the most open rule.
func commonRestrictions(collection string, roles []Role) map[string]FieldAccess {
	out := map[string]FieldAccess{}
	for _, f := range roles[0].FieldRules {
		if f.Collection != collection {
			continue
		}
		access := f.Access
		for _, r := range roles[1:] {
			other, ok := r.fieldRule(collection, f.Field)
			if other.rank() > access.rank() {
				access = other
			}
			if !ok {
				break
			}
		}
		if access != ReadWrite {
			out[f.Field] = access
		}
	}
	return out
}

// Scope implements Holder.
func (s *Set) Scope(p capability.Permission) (Scope, bool) {
	if s.unrestricted {
		return All, true
	}
	scope, ok := s.grants[p]
	return scope, ok
}

// Allows reports whether p is held with any scope.
func (s *Set) Allows(p capability.Permission) bool {
	_, ok := s.Scope(p)
	return ok
}

// Unrestricted implements Holder.
func (s *Set) Unrestricted() bool { return s.unrestricted }

// FieldAccess implements Holder.
func (s *Set) FieldAccess(collection, field string) FieldAccess {
	if a, ok := s.fields[collection][field]; ok && !s.unrestricted {
		return a
	}
	return ReadWrite
}

// RestrictedFields implements Holder.
func (s *Set) RestrictedFields(collection string) map[string]FieldAccess {
	if s.unrestricted {
		return map[string]FieldAccess{}
	}
	return maps.Clone(s.fields[collection])
}

// Covers checks that holder may give role to someone: no role can grant what its editor does not hold
// (ADR 0013), neither a permission, nor a wider scope, nor a field the editor cannot see or write.
func Covers(holder Holder, role Role) error {
	if holder.Unrestricted() {
		return nil
	}
	if role.Unrestricted {
		return fmt.Errorf("role %q is unrestricted: %w", role.Handle, ErrForbidden)
	}
	for _, g := range role.Grants {
		if held, ok := holder.Scope(g.Permission); !ok || !held.Includes(g.Scope) {
			return fmt.Errorf("role %q grants %s (%s), which you do not hold: %w", role.Handle, g.Permission, g.Scope, ErrForbidden)
		}
	}
	for c := range role.collections() {
		for field, access := range holder.RestrictedFields(c) {
			if given, _ := role.fieldRule(c, field); given.rank() > access.rank() {
				return fmt.Errorf("role %q opens field %s.%s wider than you hold it: %w", role.Handle, c, field, ErrForbidden)
			}
		}
	}
	return nil
}
