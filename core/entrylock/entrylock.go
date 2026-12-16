// Package entrylock tells a person that someone else has the entry open (F-EDIT-05, ADR 0080).
//
// The lock is soft: it informs and never prevents. Saving an entry does not look at it, so a stale or
// disputed lock cannot make anyone lose work; the revision check of ADR 0044 stays what protects a
// save. A window holds the lock by repeating its claim (the heartbeat), the lock expires when the
// claims stop, and another window may take it over on purpose. The record is in the database, so
// that several instances of the server agree, and its time is the database's own.
package entrylock

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// TTL is how long a lock lasts without a heartbeat. The editor repeats its claim three times as often.
const TTL = 45 * time.Second

// Who is a window of the admin.
type Who struct {
	UserID string
	// Tab names the window, so that a person who opens an entry twice is told.
	Tab  string
	Name string
}

// Lock is the record of who has an entry open.
type Lock struct {
	Who
	Since time.Time
	Beat  time.Time
}

// Store keeps the locks. Every method names the entry's collection: an entry that is not in it does
// not exist for the caller.
type Store interface {
	// Claim gives who the lock when it is free, expired or already theirs, and refreshes it. When another
	// window holds it, nothing changes: it returns that lock and false.
	Claim(ctx context.Context, collection, entryID string, who Who, ttl time.Duration) (Lock, bool, error)
	// Take gives who the lock whoever holds it.
	Take(ctx context.Context, collection, entryID string, who Who) (Lock, error)
	// Release forgets the lock of the window, if it still holds it.
	Release(ctx context.Context, entryID string, who Who) error
}

// Service claims, takes over and releases locks for signed-in people who may edit the entry.
type Service struct {
	Store Store
	// Author returns who wrote the entry, read with the caller's own permissions: an entry the caller may
	// not read is permission.ErrNotFound, as one that is not there.
	Author func(ctx context.Context, collection, entryID string) (string, error)
}

var tabPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

// ErrTab reports a window name that is not one the editor makes.
var ErrTab = fmt.Errorf("%w: the window name is not one the editor makes", permission.ErrInvalid)

func who(by auth.Session, tab string) (Who, error) {
	if !tabPattern.MatchString(tab) {
		return Who{}, ErrTab
	}
	return Who{UserID: by.Principal.UserID(), Tab: tab, Name: by.Name}, nil
}

// allow answers as for a missing entry when the caller may not edit this entry, as a person limited to
// their own entries may not edit another's: who is editing is not for someone who could not edit it either.
func (s *Service) allow(ctx context.Context, by auth.Session, collection, entryID string) error {
	scope, held := by.Principal.Scope(capability.Permission{Resource: "entries", Qualifier: collection, Action: capability.Update})
	if !held {
		return fmt.Errorf("entry: %w", permission.ErrNotFound)
	}
	author, err := s.Author(ctx, collection, entryID)
	if err == nil && scope != permission.All && author != by.Principal.UserID() {
		err = fmt.Errorf("entry: %w", permission.ErrNotFound)
	}
	return err
}

// State is what a window is told: whether it holds the lock, and who does when it does not.
type State struct {
	Held   bool
	Holder Lock
}

// Claim takes the lock, or refreshes it: the editor calls it when an entry opens and then at each beat.
func (s *Service) Claim(ctx context.Context, by auth.Session, collection, entryID, tab string) (State, error) {
	w, err := who(by, tab)
	if err == nil {
		err = s.allow(ctx, by, collection, entryID)
	}
	if err != nil {
		return State{}, err
	}
	lock, held, err := s.Store.Claim(ctx, collection, entryID, w, TTL)
	return State{Held: held, Holder: lock}, err
}

// Take makes the window the holder, on purpose: the previous holder learns at its next beat.
func (s *Service) Take(ctx context.Context, by auth.Session, collection, entryID, tab string) (State, error) {
	w, err := who(by, tab)
	if err == nil {
		err = s.allow(ctx, by, collection, entryID)
	}
	if err != nil {
		return State{}, err
	}
	lock, err := s.Store.Take(ctx, collection, entryID, w)
	return State{Held: true, Holder: lock}, err
}

// Release lets go of the lock when the window closes. Releasing a lock one does not hold is not an error.
func (s *Service) Release(ctx context.Context, by auth.Session, collection, entryID, tab string) error {
	w, err := who(by, tab)
	if err == nil {
		err = s.allow(ctx, by, collection, entryID)
	}
	if err != nil {
		return err
	}
	return s.Store.Release(ctx, entryID, w)
}
