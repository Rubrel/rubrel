package accounts

import (
	"context"
	"fmt"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// SecondFactor is what an account has besides its passkeys (ADR 0096).
type SecondFactor struct {
	// Since is when the authenticator app was added, zero without one.
	Since time.Time
	// RecoveryCodes is how many are left.
	RecoveryCodes int
	// Required says the account may not go without a second factor.
	Required bool
}

// SecondFactor describes the second factor of an account.
func (s *Service) SecondFactor(ctx context.Context, by auth.Session, userID string) (f SecondFactor, err error) {
	a, err := s.read(ctx, by, "accounts.secondFactor", userID)
	if err != nil {
		return f, err
	}
	err = s.run(ctx, by, a, func() error {
		if f, err = s.Store.SecondFactor(ctx, userID); err != nil {
			return err
		}
		f.Required, err = s.Sessions.RequiresSecondFactor(ctx, userID)
		return err
	})
	return f, err
}

// RemoveSecondFactor removes the authenticator app of an account: one's own, or the one a person lost, by
// whoever may manage their account. One's own stays while a role asks for it and no passkey stands in:
// the next sign-in would let whoever holds a token add an app. A new app replaces it instead.
func (s *Service) RemoveSecondFactor(ctx context.Context, by auth.Session, userID string) error {
	const name = "accounts.secondFactorRemove"
	if userID != by.Principal.UserID() {
		return s.manage(ctx, by, name, userID, func(e audit.Event) error { return s.Store.RemoveSecondFactor(ctx, userID, "", e) })
	}
	return s.run(ctx, by, action{name: name, target: userID, sensitive: true}, func() error {
		keys, err := s.Store.Passkeys(ctx, userID)
		if err != nil {
			return err
		}
		if err := s.keepsAFactor(ctx, userID, len(keys) > 0); err != nil {
			return err
		}
		return s.Store.RemoveSecondFactor(ctx, userID, by.ID, audit.New(ctx, by.Principal.AuditActor(), name, userID))
	})
}

// keepsAFactor refuses to remove the last factor of an account that needs one.
func (s *Service) keepsAFactor(ctx context.Context, userID string, another bool) error {
	required, err := s.Sessions.RequiresSecondFactor(ctx, userID)
	if err == nil && required && !another {
		return fmt.Errorf("%w: your role needs a second factor: add another passkey or authenticator app first", permission.ErrInvalid)
	}
	return err
}

// RequireSecondFactor chooses whether the holders of a role need a second factor; nil follows the rule.
// Like every change of a role, it takes someone who holds all the role does, so that nobody lowers the
// protection of an account above their own.
func (s *Service) RequireSecondFactor(ctx context.Context, by auth.Session, handle string, required *bool) error {
	const name = "roles.secondFactor"
	a := action{name: name, target: handle, needs: []capability.Permission{manageSettings}, sensitive: true}
	return s.run(ctx, by, a, func() error {
		r, err := s.Roles.RoleByHandle(ctx, handle)
		if err != nil {
			return err
		}
		if r.ForAgents {
			return fmt.Errorf("%w: agents do not sign in", permission.ErrInvalid)
		}
		if err := permission.Covers(by.Principal, r); err != nil {
			return err
		}
		e := audit.New(ctx, by.Principal.AuditActor(), name, handle)
		e.Detail = []byte(`{"required":"` + choice(required) + `"}`)
		return s.Store.RequireSecondFactor(ctx, r.ID, required, e)
	})
}

func choice(required *bool) string {
	switch {
	case required == nil:
		return "default"
	case *required:
		return "yes"
	}
	return "no"
}
