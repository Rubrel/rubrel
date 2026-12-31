package accounts

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// RoleSummary is a role with how many accounts hold it.
type RoleSummary struct {
	permission.Role
	Accounts int
	// SecondFactor is the choice made for the role, nil when it follows the rule of ADR 0096;
	// NeedsSecondFactor is what results of it.
	SecondFactor      *bool
	NeedsSecondFactor bool
}

// defaultRoles are the five roles of the product, which are edited but never deleted.
var defaultRoles = []string{"technical_admin", "site_admin", "managing_editor", "editor", "ai_agent"}

// IsDefaultRole reports whether handle names one of the five default roles.
func IsDefaultRole(handle string) bool { return slices.Contains(defaultRoles, handle) }

// AllRoles returns every role.
func (s *Service) AllRoles(ctx context.Context, by auth.Session) (all []RoleSummary, err error) {
	a := action{name: "roles.list", needs: []capability.Permission{readUsers, manageAgents}}
	err = s.run(ctx, by, a, func() error {
		all, err = s.Store.RoleSummaries(ctx)
		return err
	})
	return all, err
}

func (s *Service) editRole(ctx context.Context, by auth.Session, name, handle string, do func() error) error {
	return s.run(ctx, by, action{name: name, target: handle, needs: []capability.Permission{manageUsers}, sensitive: true}, do)
}

// CreateRole adds a role holding no more than its creator. No role is created unrestricted.
func (s *Service) CreateRole(ctx context.Context, by auth.Session, r permission.Role) (created permission.Role, err error) {
	err = s.editRole(ctx, by, "roles.create", r.Handle, func() error {
		r.Unrestricted = false
		if err := checkName(r.Name); err != nil {
			return err
		}
		created, err = s.Permissions.CreateRole(ctx, by.Principal, r)
		return err
	})
	return created, err
}

// UpdateRole replaces the name, grants and field rules of a role read at version r.Version. The
// unrestricted role cannot be edited, and the kind of a role never changes.
func (s *Service) UpdateRole(ctx context.Context, by auth.Session, r permission.Role) (updated permission.Role, err error) {
	err = s.editRole(ctx, by, "roles.update", r.Handle, func() error {
		current, err := s.Roles.RoleByHandle(ctx, r.Handle)
		if err != nil {
			return err
		}
		if current.Unrestricted {
			return fmt.Errorf("the role %s holds every permission and cannot be edited: %w", r.Handle, permission.ErrForbidden)
		}
		r.Unrestricted, r.ForAgents = false, current.ForAgents
		if err := checkName(r.Name); err != nil {
			return err
		}
		updated, err = s.Permissions.UpdateRole(ctx, by.Principal, r)
		return err
	})
	return updated, err
}

// DeleteRole removes a role nobody holds. The default roles stay.
func (s *Service) DeleteRole(ctx context.Context, by auth.Session, handle string) error {
	return s.editRole(ctx, by, "roles.delete", handle, func() error {
		r, err := s.Roles.RoleByHandle(ctx, handle)
		if err != nil {
			return err
		}
		if IsDefaultRole(handle) {
			return fmt.Errorf("a default role cannot be deleted: %w", permission.ErrForbidden)
		}
		if err := permission.Covers(by.Principal, r); err != nil {
			return err
		}
		return s.Store.DeleteRole(ctx, r.ID, audit.New(ctx, by.Principal.AuditActor(), "roles.delete", handle))
	})
}

// randomName is a random label for the address of an agent's account.
func randomName() string { return rand.Text() }
