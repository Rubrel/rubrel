package extension

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/permission"
)

// Acceptance is what an administrator accepted of a module.
type Acceptance struct {
	Capabilities []string `json:"capabilities"`
	// Version is the one that was read; it decides nothing.
	Version string    `json:"version"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
}

// Store keeps the acceptances. A change is written with its audit line in one transaction.
type Store interface {
	// Acceptances returns an object with an Acceptance for each accepted module, nil when there is none.
	Acceptances(ctx context.Context) (json.RawMessage, error)
	// Accept writes or replaces the Acceptance of a module, and leaves the others alone.
	Accept(ctx context.Context, module string, acceptance json.RawMessage, e audit.Event) error
	// Withdraw returns permission.ErrNotFound for a module that was not accepted.
	Withdraw(ctx context.Context, module string, e audit.Event) error
	// Record appends a line of the audit log: a refusal.
	Record(ctx context.Context, e audit.Event) error
}

// Administration lets administrators see the modules and accept what they do (F-EXT-02). It is safe for
// concurrent use.
type Administration struct {
	Host  *Host
	Store Store
	// Sessions tells whether a person proved their identity recently; *auth.Sessions does.
	Sessions interface{ Fresh(auth.Session) bool }
	// Changed, when set, is called when a module starts or stops running: what it had a hand in may be cached.
	Changed func()

	mu       sync.Mutex
	accepted map[string]Acceptance
}

// refreshEvery is how soon an instance follows what was accepted on another.
const refreshEvery = 30 * time.Second

// Refreshing keeps this instance up to date with the others.
func (s *Administration) Refreshing() foundation.Tick {
	return foundation.Tick{Name: "extensions", Every: refreshEvery, Run: s.Load}
}

// Load reads the acceptances and makes them take effect. When they cannot be read, the last ones stay.
func (s *Administration) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := s.Store.Acceptances(ctx)
	stored := map[string]Acceptance{}
	if err == nil && raw != nil {
		err = json.Unmarshal(raw, &stored)
	}
	if err != nil {
		return fmt.Errorf("read the accepted modules: %w", err)
	}
	before := s.Host.running()
	s.accepted = stored
	if err := s.Host.Apply(s.capabilities()); err != nil {
		return err
	}
	if s.Changed != nil && !slices.Equal(before, s.Host.running()) {
		s.Changed()
	}
	return nil
}

// capabilities is the part of the acceptances that decides. The caller holds the lock.
func (s *Administration) capabilities() Accepted {
	out := Accepted{}
	for id, a := range s.accepted {
		out[id] = a.Capabilities
	}
	return out
}

// Overview is every module, and what was accepted of each.
type Overview struct {
	Modules  []Status
	Accepted map[string]Acceptance
}

var manage = capability.Permission{Resource: "extensions", Action: capability.Manage}

// Modules lists the modules to a person who may manage them.
func (s *Administration) Modules(ctx context.Context, by auth.Session) (Overview, error) {
	if err := s.allow(ctx, by, "extensions.list", "", false); err != nil {
		return Overview{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return Overview{Modules: s.Host.Modules(s.capabilities()), Accepted: maps.Clone(s.accepted)}, nil
}

// Accept accepts everything a module does. seen is what the person read: when the module does something
// else by now, permission.ErrConflict asks them to read it again.
func (s *Administration) Accept(ctx context.Context, by auth.Session, id string, seen []string) error {
	m, err := s.administer(ctx, by, "extensions.accept", id)
	if err != nil {
		return err
	}
	does := texts(m.manifest.Capabilities)
	seen = slices.Sorted(slices.Values(seen))
	if !slices.Equal(does, seen) {
		return fmt.Errorf("the module does something else than what was read: %w", permission.ErrConflict)
	}
	a := Acceptance{Capabilities: does, Version: m.manifest.Version, By: by.Principal.UserID(), At: time.Now().UTC()}
	line := s.line(ctx, by, "extensions.accept", id, a)
	if err := s.Store.Accept(ctx, id, line.Detail, line); err != nil {
		return err
	}
	return s.Load(ctx)
}

// Withdraw stops a module.
func (s *Administration) Withdraw(ctx context.Context, by auth.Session, id string) error {
	m, err := s.administer(ctx, by, "extensions.withdraw", id)
	if err != nil {
		return err
	}
	if err := s.Store.Withdraw(ctx, id, s.line(ctx, by, "extensions.withdraw", id, map[string]string{"version": m.manifest.Version})); err != nil {
		return err
	}
	return s.Load(ctx)
}

// administer allows a change to a module of the site, and returns the module.
func (s *Administration) administer(ctx context.Context, by auth.Session, action, id string) (*module, error) {
	if err := s.allow(ctx, by, action, id, true); err != nil {
		return nil, err
	}
	switch m := s.Host.module(id); {
	case m == nil:
		return nil, fmt.Errorf("module %q: %w", id, permission.ErrNotFound)
	case m.core:
		return nil, fmt.Errorf("%w: %s is part of Rubrel and always runs", errCore, m.manifest.Name)
	default:
		return m, nil
	}
}

// errCore refuses to switch a module of the core.
var errCore = fmt.Errorf("module of the core: %w", permission.ErrConflict)

// allow checks the permission, and a recent proof of identity for a change; it records a refusal.
func (s *Administration) allow(ctx context.Context, by auth.Session, action, id string, change bool) error {
	var err error
	reason := "permission"
	if scope, ok := by.Principal.Scope(manage); !ok || scope != permission.All {
		err = fmt.Errorf("%s required: %w", manage, permission.ErrForbidden)
	} else if change && !s.Sessions.Fresh(by) {
		err, reason = auth.ErrReauth, "reauthentication"
	}
	if err == nil {
		return nil
	}
	lost := s.Store.Record(context.WithoutCancel(ctx), s.line(ctx, by, action, id, map[string]string{"outcome": "refused", "reason": reason}))
	return errors.Join(err, lost)
}

func (s *Administration) line(ctx context.Context, by auth.Session, action, id string, detail any) audit.Event {
	e := audit.New(ctx, by.Principal.AuditActor(), action, "extensions/"+id)
	e.Detail, _ = json.Marshal(detail) // texts and a time always encode
	return e
}

func texts(capabilities []Capability) []string {
	out := make([]string, len(capabilities))
	for i, c := range capabilities {
		out[i] = c.String()
	}
	return out
}
