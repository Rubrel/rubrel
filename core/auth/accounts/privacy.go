package accounts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
)

// ErrNotErasable refuses to erase an account that is still in use, or an agent's, which is nobody's.
var ErrNotErasable = errors.New("this account cannot be erased")

// The names of what this file does, in the audit log.
const (
	ActionExport = "privacy.export"
	ActionErase  = "privacy.erase"
	ActionPurge  = "privacy.purge"
)

// Erasure is what erasing a person changes, or changed.
type Erasure struct {
	// Pseudonym stands for the person from then on: random, so nothing leads back from it. A preview has none.
	Pseudonym string
	// Changed counts the rows by what they hold.
	Changed map[string]int64
}

// Retention is how long what is kept for a time is kept.
type Retention struct {
	Audit   time.Duration
	Imports time.Duration
}

// MinAuditRetention is the least time the log is kept; the database refuses to forget sooner too.
const MinAuditRetention = 30 * 24 * time.Hour

// PrivacyStore reads and removes what the site knows of a person (ADR 0101, docs/PRIVACY.md).
type PrivacyStore interface {
	// PersonalData returns everything the site holds about an account, as a JSON object without any
	// secret, and appends e; permission.ErrNotFound for no such account.
	PersonalData(ctx context.Context, id string, e audit.Event) ([]byte, error)
	// PreviewErasure does what Erase does and undoes it, whether or not the account is disabled.
	PreviewErasure(ctx context.Context, id string) (Erasure, error)
	// Erase deletes an account with all it signs in with, and replaces it with a pseudonym wherever it is
	// named. It sets the target of e to the pseudonym. It returns ErrNotErasable unless the account is a
	// disabled person's.
	Erase(ctx context.Context, id string, e audit.Event) (Erasure, error)
}

var managePrivacy = capability.Permission{Resource: "privacy", Action: capability.Manage}

// personal is a sensitive action on what the site knows of an account the caller covers.
func (s *Service) personal(ctx context.Context, by auth.Session, name, id string, do func() error) error {
	a := action{name: name, target: id, needs: []capability.Permission{managePrivacy}, sensitive: true}
	return s.run(ctx, by, a, func() error {
		if err := s.covers(ctx, by, id); err != nil {
			return err
		}
		return do()
	})
}

// Export returns what the site knows of a person, as JSON. Everyone may export their own.
func (s *Service) Export(ctx context.Context, by auth.Session, id string) (data []byte, err error) {
	do := func() error {
		data, err = s.Store.PersonalData(ctx, id, audit.New(ctx, by.Principal.AuditActor(), ActionExport, id))
		return err
	}
	if id == by.Principal.UserID() {
		err = s.run(ctx, by, action{name: ActionExport, target: id, sensitive: true}, do)
	} else {
		err = s.personal(ctx, by, ActionExport, id, do)
	}
	return data, err
}

// PreviewErasure tells what erasing an account would change, and changes nothing.
func (s *Service) PreviewErasure(ctx context.Context, by auth.Session, id string) (e Erasure, err error) {
	err = s.personal(ctx, by, ActionErase, id, func() error {
		e, err = s.Store.PreviewErasure(ctx, id)
		return err
	})
	return e, err
}

// Erase erases a person for good. confirm repeats the email of the account, so that a wrong identifier
// erases nobody. The account is disabled first, which nobody does to their own: nothing it started is then
// still running, and the change that cannot be undone comes after one that can.
func (s *Service) Erase(ctx context.Context, by auth.Session, id, confirm string) (e Erasure, err error) {
	err = s.personal(ctx, by, ActionErase, id, func() error {
		account, err := s.Store.Account(ctx, id)
		if err != nil {
			return err
		}
		if !strings.EqualFold(strings.TrimSpace(confirm), account.Email) {
			return fmt.Errorf("%w: repeat its email address to confirm", ErrNotErasable)
		}
		e, err = s.Store.Erase(ctx, id, audit.New(ctx, by.Principal.AuditActor(), ActionErase, ""))
		return err
	})
	return e, err
}
