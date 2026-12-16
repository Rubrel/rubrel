package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Store keeps webhooks and their deliveries. Every change of a webhook is written with its audit line
// in one transaction.
type Store interface {
	Webhooks(ctx context.Context) ([]Webhook, error)
	Webhook(ctx context.Context, id string) (Webhook, error)
	// Create stores a webhook with its sealed secret and returns it as stored.
	Create(ctx context.Context, w Webhook, sealed []byte, e audit.Event) (Webhook, error)
	Update(ctx context.Context, w Webhook, e audit.Event) (Webhook, error)
	Rotate(ctx context.Context, id, prefix string, sealed []byte, e audit.Event) error
	Delete(ctx context.Context, id string, e audit.Event) error
	// Record appends a line of the audit log: a refusal.
	Record(ctx context.Context, e audit.Event) error

	// Enqueue adds a delivery for every enabled webhook that asked for the event and the collection, or
	// for the one webhook named, whatever it asked for. It returns how many it added.
	Enqueue(ctx context.Context, q Enqueue) (int, error)
	Deliveries(ctx context.Context, webhookID string, limit int) ([]Delivery, error)
	// Claim takes the deliveries that are due and not held by another worker, holds them until
	// now+lease and counts the attempt.
	Claim(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]Job, error)
	// Finish records the end of an attempt.
	Finish(ctx context.Context, id string, r Result) error
	// Prune forgets the deliveries that ended before the time.
	Prune(ctx context.Context, before time.Time) (int, error)
}

// Enqueue is one event to queue.
type Enqueue struct {
	Event      Event
	Collection string
	// WebhookID restricts the delivery to one webhook, and skips what it asked for.
	WebhookID string
	// Payload is the body, without the delivery ID.
	Payload []byte
}

// Job is a delivery to attempt, with what it takes to send it.
type Job struct {
	Delivery
	URL    string
	Body   []byte
	Sealed []byte
}

// Result is how an attempt ended.
type Result struct {
	At       time.Time
	Status   int
	Duration time.Duration
	Error    string
	// State is Delivered, Failed (no more attempts), or Pending with Next.
	State string
	Next  time.Time
}

// Freshness tells whether a session proved the identity of its user recently; *auth.Sessions does.
type Freshness interface {
	Fresh(auth.Session) bool
}

// Service administers webhooks and queues their deliveries. It is safe for concurrent use.
type Service struct {
	Store    Store
	Sealer   Sealer
	URLs     URLPolicy
	Sessions Freshness
	Now      func() time.Time
}

var manage = capability.Permission{Resource: "webhooks", Action: capability.Manage}

// action is one thing a caller asks for, as the audit log names it.
type action struct {
	name, target string
	// sensitive asks for a fresh proof of identity: whatever sends data to another system.
	sensitive bool
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// run checks an action, does it, and records a refusal. Webhooks send data out of the site, so they
// are administered by signed-in people holding the permission: a token cannot hold it
// (capability.Permission.ForbiddenToTokens), and the routes answer sessions only.
func (s *Service) run(ctx context.Context, by auth.Session, a action, do func() error) error {
	err := s.allow(by, a)
	if err == nil {
		err = do()
	}
	reason := ""
	switch {
	case errors.Is(err, accounts.ErrReauth):
		reason = "reauthentication"
	case errors.Is(err, permission.ErrForbidden):
		reason = "permission"
	}
	if reason == "" {
		return err
	}
	e := audit.New(ctx, by.Principal.AuditActor(), a.name, a.target)
	e.Detail, _ = json.Marshal(map[string]string{"outcome": "refused", "reason": reason}) // strings always encode
	if lost := s.Store.Record(context.WithoutCancel(ctx), e); lost != nil {
		return errors.Join(err, lost)
	}
	return err
}

func (s *Service) allow(by auth.Session, a action) error {
	scope, ok := by.Principal.Scope(manage)
	switch {
	case !ok || scope != permission.All:
		return fmt.Errorf("%s required: %w", manage, permission.ErrForbidden)
	case a.sensitive && !s.Sessions.Fresh(by):
		return accounts.ErrReauth
	}
	return nil
}

// ready refuses to make a secret when there is nothing to seal it with.
func (s *Service) ready() error {
	if s.Sealer == nil {
		return ErrUnavailable
	}
	return nil
}

// List returns every webhook.
func (s *Service) List(ctx context.Context, by auth.Session) (all []Webhook, err error) {
	err = s.run(ctx, by, action{name: "webhooks.list"}, func() (err error) {
		all, err = s.Store.Webhooks(ctx)
		return err
	})
	return all, err
}

// Get returns one webhook.
func (s *Service) Get(ctx context.Context, by auth.Session, id string) (w Webhook, err error) {
	err = s.run(ctx, by, action{name: "webhooks.get", target: id}, func() (err error) {
		w, err = s.Store.Webhook(ctx, id)
		return err
	})
	return w, err
}

// detail is what the audit log keeps of a webhook: where it goes by host, never the whole URL, which
// may hold the receiver's secret.
func detail(w Webhook) json.RawMessage {
	host := ""
	if u, err := url.Parse(w.URL); err == nil {
		host = u.Host
	}
	d, _ := json.Marshal(map[string]any{"name": w.Name, "host": host, "events": w.Events, "collections": w.Collections, "enabled": w.Enabled})
	return d
}

func (s *Service) line(ctx context.Context, by auth.Session, name, target string, w *Webhook) audit.Event {
	e := audit.New(ctx, by.Principal.AuditActor(), name, target)
	if w != nil {
		e.Detail = detail(*w)
	}
	return e
}

// Create makes a webhook and its signing secret, which is returned this once.
func (s *Service) Create(ctx context.Context, by auth.Session, in Input) (w Webhook, secret Secret, err error) {
	err = s.run(ctx, by, action{name: "webhooks.create", sensitive: true}, func() error {
		if err := s.ready(); err != nil {
			return err
		}
		in, err := in.check(s.URLs)
		if err != nil {
			return err
		}
		secret = newSecret()
		w = Webhook{Name: in.Name, URL: in.URL, Events: in.Events, Collections: in.Collections, Enabled: in.Enabled, SecretPrefix: secret.prefix()}
		w, err = s.Store.Create(ctx, w, s.Sealer.Seal([]byte(secret.value)), s.line(ctx, by, "webhooks.create", "", &w))
		return err
	})
	if err != nil {
		return Webhook{}, Secret{}, err
	}
	return w, secret, nil
}

// Update replaces what a webhook asks for, and where it goes. Its secret stays.
func (s *Service) Update(ctx context.Context, by auth.Session, id string, in Input) (w Webhook, err error) {
	err = s.run(ctx, by, action{name: "webhooks.update", target: id, sensitive: true}, func() error {
		in, err := in.check(s.URLs)
		if err != nil {
			return err
		}
		stored, err := s.Store.Webhook(ctx, id)
		if err != nil {
			return err
		}
		stored.Name, stored.URL, stored.Events, stored.Collections, stored.Enabled = in.Name, in.URL, in.Events, in.Collections, in.Enabled
		w, err = s.Store.Update(ctx, stored, s.line(ctx, by, "webhooks.update", id, &stored))
		return err
	})
	return w, err
}

// Delete removes a webhook and its deliveries.
func (s *Service) Delete(ctx context.Context, by auth.Session, id string) error {
	return s.run(ctx, by, action{name: "webhooks.delete", target: id, sensitive: true}, func() error {
		return s.Store.Delete(ctx, id, s.line(ctx, by, "webhooks.delete", id, nil))
	})
}

// Rotate makes a new signing secret, returned this once. The old one stops working at once.
func (s *Service) Rotate(ctx context.Context, by auth.Session, id string) (secret Secret, err error) {
	err = s.run(ctx, by, action{name: "webhooks.rotate", target: id, sensitive: true}, func() error {
		if err := s.ready(); err != nil {
			return err
		}
		secret = newSecret()
		return s.Store.Rotate(ctx, id, secret.prefix(), s.Sealer.Seal([]byte(secret.value)), s.line(ctx, by, "webhooks.rotate", id, nil))
	})
	if err != nil {
		return Secret{}, err
	}
	return secret, nil
}

// Test queues a ping to one webhook, to see the receiver verify it.
func (s *Service) Test(ctx context.Context, by auth.Session, id string) error {
	return s.run(ctx, by, action{name: "webhooks.test", target: id}, func() error {
		if _, err := s.Store.Webhook(ctx, id); err != nil {
			return err
		}
		_, err := s.Store.Enqueue(ctx, Enqueue{Event: Ping, WebhookID: id, Payload: payload(Notice{Event: Ping}, s.now())})
		return err
	})
}

// Deliveries returns the log of one webhook, newest first.
func (s *Service) Deliveries(ctx context.Context, by auth.Session, id string, limit int) (all []Delivery, err error) {
	err = s.run(ctx, by, action{name: "webhooks.deliveries", target: id}, func() error {
		if _, err := s.Store.Webhook(ctx, id); err != nil {
			return err
		}
		all, err = s.Store.Deliveries(ctx, id, limit)
		return err
	})
	return all, err
}

// Notify queues what happened for the webhooks that asked for it. It runs after the write that
// caused the event has committed and cannot fail it: a lost event is logged, and the write stands.
func (s *Service) Notify(n Notice) {
	// The writer's request may end before the queue is written.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := s.Store.Enqueue(ctx, Enqueue{Event: n.Event, Collection: n.Collection, Payload: payload(n, s.now())}); err != nil {
		slog.Error("webhook event lost", "event", n.Event, "error", err)
	}
}
