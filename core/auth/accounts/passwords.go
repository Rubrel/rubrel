package accounts

import (
	"context"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
)

// Password says when the password of an account was set (ADR 0097), zero without one.
func (s *Service) Password(ctx context.Context, by auth.Session, userID string) (since time.Time, err error) {
	a, err := s.read(ctx, by, "accounts.password", userID)
	if err != nil {
		return since, err
	}
	err = s.run(ctx, by, a, func() error {
		since, err = s.Store.Password(ctx, userID)
		return err
	})
	return since, err
}

// RemovePassword removes a password, one's own or of an account the caller covers.
func (s *Service) RemovePassword(ctx context.Context, by auth.Session, userID string) error {
	return s.removeOwn(ctx, by, "accounts.passwordRemove", userID, func(e audit.Event) error {
		return s.Store.RemovePassword(ctx, userID, e)
	})
}

// TurnPasswords chooses whether the site signs people in with passwords.
func (s *Service) TurnPasswords(ctx context.Context, by auth.Session, on bool) error {
	name := "accounts.passwordsOff"
	if on {
		name = "accounts.passwordsOn"
	}
	return s.run(ctx, by, action{name: name, needs: []capability.Permission{manageSettings}, sensitive: true}, func() error {
		return s.Store.TurnPasswords(ctx, on, audit.New(ctx, by.Principal.AuditActor(), name, ""))
	})
}
