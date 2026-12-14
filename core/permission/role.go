// Package permission holds roles and the authorization decision of ADR 0013 (F-USR-01).
//
// A role is a named set of grants (a permission with an own/all scope) plus field rules. A user's
// effective permissions are the union of their roles, compiled once per role version into a Set, so
// that a check is a map lookup, never a query. Everything is denied unless a role grants it; only the
// technical administrator role is unrestricted, which also covers collections created later.
package permission

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/rubrel/rubrel/core/capability"
)

// Errors returned by the package; test them with errors.Is.
var (
	ErrInvalid   = errors.New("invalid role")
	ErrForbidden = errors.New("permission denied")
	ErrNotFound  = errors.New("not found")
	// ErrConflict reports a role changed by someone else since it was read.
	ErrConflict = errors.New("conflict")
	// ErrLastAdmin refuses a change that would leave the site without a technical administrator able to
	// sign in (ADR 0052). Stores check it in the transaction of the change.
	ErrLastAdmin = errors.New("the last technical administrator cannot be removed")
)

// Scope limits a grant to the entries the actor authored (Own) or extends it to all of them (All).
type Scope string

const (
	Own Scope = "own"
	All Scope = "all"
)

// Includes reports whether s is at least as wide as o.
func (s Scope) Includes(o Scope) bool { return s == All || o == Own }

func (s Scope) valid() bool { return s == Own || s == All }

// Grant is one permission a role gives, with its scope.
type Grant struct {
	Permission capability.Permission
	Scope      Scope
}

// FieldAccess is what a role may do with one field of a collection. A field without a rule follows its
// collection's permission (ReadWrite).
type FieldAccess string

const (
	// Hidden removes the field from responses, filters, sort keys, search results, AI prompts and exports.
	Hidden   FieldAccess = "hidden"
	ReadOnly FieldAccess = "read_only"
	// ReadWrite is the access of a field without a rule; it is never stored.
	ReadWrite FieldAccess = "read_write"
)

// CanRead reports whether the field may be read.
func (a FieldAccess) CanRead() bool { return a != Hidden }

// CanWrite reports whether the field may be written.
func (a FieldAccess) CanWrite() bool { return a == ReadWrite }

func (a FieldAccess) rank() int {
	switch a {
	case Hidden:
		return 0
	case ReadOnly:
		return 1
	}
	return 2
}

// FieldRule restricts one top-level field of a collection for a role.
type FieldRule struct {
	Collection string
	Field      string
	Access     FieldAccess
}

// Role is a named set of grants and field rules. The five default roles are seeded by the migration
// and can be edited; Version is bumped by every change, which takes effect on the next request.
type Role struct {
	ID     int64
	Handle string
	Name   string
	// Unrestricted holds every permission, including on collections created later. Only the technical
	// administrator role has it: no other wildcard exists (ADR 0013).
	Unrestricted bool
	// ForAgents marks a site agent role, which can never publish, delete, or touch users, settings,
	// schema or extensions (ADR 0016).
	ForAgents  bool
	Grants     []Grant
	FieldRules []FieldRule
	Version    int
}

var handlePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// Validate checks the role on its own; Covers checks it against the actor editing it.
func (r Role) Validate() error {
	if err := r.check(); err != nil {
		return fmt.Errorf("role %q: %w: %w", r.Handle, ErrInvalid, err)
	}
	return nil
}

func (r Role) check() error {
	switch {
	case !handlePattern.MatchString(r.Handle):
		return errors.New("the handle must be lower case letters, digits and underscores")
	case r.Name == "":
		return errors.New("missing name")
	case r.Unrestricted && r.ForAgents:
		return errors.New("an agent role cannot be unrestricted")
	}
	seen := map[capability.Permission]bool{}
	for _, g := range r.Grants {
		if err := r.checkGrant(g, seen); err != nil {
			return err
		}
	}
	rules := map[[2]string]bool{}
	for _, f := range r.FieldRules {
		key := [2]string{f.Collection, f.Field}
		switch {
		case !validCollection(f.Collection) || f.Field == "":
			return fmt.Errorf("field rule %s.%s: name a collection and a field", f.Collection, f.Field)
		case f.Access != Hidden && f.Access != ReadOnly:
			return fmt.Errorf("field rule %s.%s: access must be %s or %s", f.Collection, f.Field, Hidden, ReadOnly)
		case rules[key]:
			return fmt.Errorf("field rule %s.%s: declared twice", f.Collection, f.Field)
		}
		rules[key] = true
	}
	return nil
}

func (r Role) checkGrant(g Grant, seen map[capability.Permission]bool) error {
	if _, err := capability.ParsePermission(g.Permission.String()); err != nil {
		return err
	}
	switch {
	case !g.Scope.valid():
		return fmt.Errorf("%s: scope must be %s or %s", g.Permission, Own, All)
	case seen[g.Permission]:
		return fmt.Errorf("%s: granted twice", g.Permission)
	case r.ForAgents && g.Permission.ForbiddenToTokens():
		return fmt.Errorf("%s: an agent role can never hold it (ADR 0016)", g.Permission)
	}
	seen[g.Permission] = true
	return nil
}

// validCollection reuses the permission grammar, the single rule for collection handles in permissions.
func validCollection(handle string) bool {
	_, err := capability.ParsePermission("entries:" + handle + ".read")
	return err == nil
}

// collections returns the collections the role grants anything on.
func (r Role) collections() map[string]bool {
	out := map[string]bool{}
	for _, g := range r.Grants {
		if g.Permission.Resource == "entries" {
			out[g.Permission.Qualifier] = true
		}
	}
	return out
}

func (r Role) fieldRule(collection, field string) (FieldAccess, bool) {
	for _, f := range r.FieldRules {
		if f.Collection == collection && f.Field == field {
			return f.Access, true
		}
	}
	return ReadWrite, false
}
