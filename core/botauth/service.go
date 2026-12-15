package botauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Store keeps the rules, the settings and the counts. Every change of a rule or a setting is written
// with its audit line in one transaction.
type Store interface {
	Sink
	Agents(ctx context.Context) ([]Agent, error)
	CreateAgent(ctx context.Context, a Agent, e audit.Event) (Agent, error)
	UpdateAgent(ctx context.Context, a Agent, e audit.Event) (Agent, error)
	DeleteAgent(ctx context.Context, id string, e audit.Event) error
	Settings(ctx context.Context) (Settings, error)
	SaveSettings(ctx context.Context, s Settings, e audit.Event) error
	// Traffic sums the counts since a time, by agent, class, decision and reason.
	Traffic(ctx context.Context, since time.Time) ([]Traffic, error)
	// Prune forgets the counts of hours before the time.
	Prune(ctx context.Context, before time.Time) (int, error)
	// Record appends a line of the audit log: a refusal.
	Record(ctx context.Context, e audit.Event) error
}

// rulesTTL is how long a node keeps the rules it read; a change made through it is seen at once.
const rulesTTL = 30 * time.Second

// Service administers the rules and reads the log. The permission is the one of the "Search and agents"
// settings: settings.manage, which a token can never hold.
type Service struct {
	Store   Store
	Traffic *Recorder
	// OnChange runs after a rule or a setting changed: it forgets what was built from them.
	OnChange func()
	// Checking says whether signatures are verified, for the admin to tell.
	Checking bool
	Now      func() time.Time

	mu     sync.Mutex
	rules  Rules
	loaded time.Time
}

var manage = capability.Permission{Resource: "settings", Action: capability.Manage}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// run checks the permission, does the action and records a refusal.
func (s *Service) run(ctx context.Context, by auth.Session, name string, do func() error) error {
	if !by.Principal.Allows(manage) {
		err := fmt.Errorf("%s required: %w", manage, permission.ErrForbidden)
		e := audit.New(ctx, by.Principal.AuditActor(), name, "")
		e.Detail, _ = json.Marshal(map[string]string{"outcome": "refused", "reason": "permission"}) // strings always encode
		if lost := s.Store.Record(context.WithoutCancel(ctx), e); lost != nil {
			return errors.Join(err, lost)
		}
		return err
	}
	return do()
}

// Overview is what the screen shows.
type Overview struct {
	Agents   []Agent
	Settings Settings
	Traffic  []Traffic
	// Checking says whether signatures are verified on this server.
	Checking bool
	Days     int
}

// Overview returns the rules, the settings and the traffic of the last days.
func (s *Service) Overview(ctx context.Context, by auth.Session, days int) (o Overview, err error) {
	err = s.run(ctx, by, "botauth.list", func() error {
		rules, err := s.fresh(ctx)
		if err != nil {
			return err
		}
		days = min(max(days, 1), maxDays)
		o = Overview{Agents: rules.Agents, Settings: rules.Settings, Checking: s.Checking, Days: days}
		o.Traffic, err = s.Store.Traffic(ctx, s.now().Add(-time.Duration(days)*24*time.Hour))
		return err
	})
	return o, err
}

func (s *Service) fresh(ctx context.Context) (Rules, error) {
	agents, err := s.Store.Agents(ctx)
	if err != nil {
		return Rules{}, err
	}
	settings, err := s.Store.Settings(ctx)
	return Rules{Settings: settings, Agents: agents}, err
}

// Rules implements RulesSource, from a copy kept for a short time.
func (s *Service) Rules(ctx context.Context) (Rules, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded.IsZero() && s.now().Sub(s.loaded) < rulesTTL {
		return s.rules, nil
	}
	rules, err := s.fresh(ctx)
	if err != nil {
		return Rules{}, err
	}
	s.rules, s.loaded = rules, s.now()
	return rules, nil
}

func (s *Service) changed() {
	s.mu.Lock()
	s.loaded = time.Time{}
	s.mu.Unlock()
	if s.OnChange != nil {
		s.OnChange()
	}
}

// Blocked lists the User-Agent tokens of the blocked agents, for robots.txt.
func (s *Service) Blocked(ctx context.Context) ([]string, error) {
	rules, err := s.Rules(ctx)
	var tokens []string
	for _, a := range rules.Agents {
		if a.Policy == Block && a.Token != "" {
			tokens = append(tokens, a.Token)
		}
	}
	return tokens, err
}

func (s *Service) line(ctx context.Context, by auth.Session, name, target string, detail any) audit.Event {
	e := audit.New(ctx, by.Principal.AuditActor(), name, target)
	e.Detail, _ = json.Marshal(detail) // maps and structs of strings and numbers always encode
	return e
}

func agentDetail(a Agent) map[string]any {
	return map[string]any{"name": a.Name, "origin": a.Origin, "token": a.Token, "policy": a.Policy, "rate": a.Rate}
}

// CreateAgent adds a rule.
func (s *Service) CreateAgent(ctx context.Context, by auth.Session, a Agent) (out Agent, err error) {
	err = s.run(ctx, by, "botauth.agent.create", func() error {
		a, err := a.check()
		if err != nil {
			return err
		}
		if out, err = s.Store.CreateAgent(ctx, a, s.line(ctx, by, "botauth.agent.create", "", agentDetail(a))); err == nil {
			s.changed()
		}
		return err
	})
	return out, err
}

// UpdateAgent replaces a rule.
func (s *Service) UpdateAgent(ctx context.Context, by auth.Session, id string, a Agent) (out Agent, err error) {
	err = s.run(ctx, by, "botauth.agent.update", func() error {
		a, err := a.check()
		if err != nil {
			return err
		}
		a.ID = id
		if out, err = s.Store.UpdateAgent(ctx, a, s.line(ctx, by, "botauth.agent.update", id, agentDetail(a))); err == nil {
			s.changed()
		}
		return err
	})
	return out, err
}

// DeleteAgent removes a rule.
func (s *Service) DeleteAgent(ctx context.Context, by auth.Session, id string) error {
	return s.run(ctx, by, "botauth.agent.delete", func() error {
		err := s.Store.DeleteAgent(ctx, id, s.line(ctx, by, "botauth.agent.delete", id, map[string]string{}))
		if err == nil {
			s.changed()
		}
		return err
	})
}

// SaveSettings changes the defaults and the retention.
func (s *Service) SaveSettings(ctx context.Context, by auth.Session, in Settings) (out Settings, err error) {
	err = s.run(ctx, by, "botauth.settings.update", func() error {
		in, err := in.check()
		if err != nil {
			return err
		}
		if err = s.Store.SaveSettings(ctx, in, s.line(ctx, by, "botauth.settings.update", "", in)); err == nil {
			out = in
			s.changed()
		}
		return err
	})
	return out, err
}

// Maintain flushes the counts every few seconds and forgets old ones every hour, until the returned
// function is called, which flushes once more.
func (s *Service) Maintain(ctx context.Context, every time.Duration) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		flush, prune := time.NewTicker(every), time.NewTicker(max(every, time.Hour))
		defer flush.Stop()
		defer prune.Stop()
		s.retain(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-flush.C:
				s.Traffic.Flush(ctx)
			case <-prune.C:
				s.retain(ctx)
			}
		}
	}()
	return func() {
		cancel()
		<-done
		s.Traffic.Flush(context.WithoutCancel(ctx))
	}
}

// retain forgets the counts older than the retention.
func (s *Service) retain(ctx context.Context) {
	settings, err := s.Store.Settings(ctx)
	if err == nil {
		_, err = s.Store.Prune(ctx, s.now().Add(-time.Duration(settings.RetentionDays)*24*time.Hour))
	}
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "agent traffic not pruned", "error", err)
	}
}
