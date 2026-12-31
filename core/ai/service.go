package ai

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Store keeps the providers, their sealed keys and the consents. Every change is written with its audit
// line in one transaction. A write that no longer applies, because the provider changed since it was
// read, is permission.ErrConflict.
type Store interface {
	Providers(ctx context.Context) ([]Provider, error)
	// Provider returns one provider with its sealed key, nil without one.
	Provider(ctx context.Context, id string) (p Provider, sealed []byte, err error)
	Create(ctx context.Context, p Provider, e audit.Event) error
	// Update changes a provider. When its kind or address changes, the same transaction forgets its key
	// and ends its consent: both were given for the old destination.
	Update(ctx context.Context, p Provider, by string, e audit.Event) error
	Delete(ctx context.Context, id, by string, e audit.Event) error
	// SetKey stores a key sealed for the destination p has, or forgets it when sealed is nil.
	SetKey(ctx context.Context, p Provider, sealed []byte, hint string, e audit.Event) error
	// Consent records an agreement for the destination p has, ending the one before.
	Consent(ctx context.Context, p Provider, classes []Class, by string, e audit.Event) error
	// Revoke ends the current consent, if there is one. Whatever ends a consent cancels the provider's
	// jobs in the same transaction: the answer to a request under way is not kept.
	Revoke(ctx context.Context, id, by string, e audit.Event) error
	// Settings returns the settings as saved and their version, 0 when they never were.
	Settings(ctx context.Context) (raw json.RawMessage, version int, err error)
	// SaveSettings replaces the settings when they are at version.
	SaveSettings(ctx context.Context, raw json.RawMessage, version int, e audit.Event) error
	// Record appends a line of the audit log.
	Record(ctx context.Context, e audit.Event) error
}

// Freshness tells whether a session proved the identity of its user recently; *auth.Sessions does.
type Freshness interface {
	Fresh(auth.Session) bool
}

// Service administers the providers and opens the way to them. It is safe for concurrent use.
type Service struct {
	Store Store
	// Sealer is nil on a server without RUBREL_SECRET_KEY, which stores no key.
	Sealer   *Sealer
	EnvKeys  EnvKeys
	Clients  Clients
	Sessions Freshness
}

// The providers are settings of the site: whoever manages those, which no token ever may.
var manage = capability.Permission{Resource: "settings", Action: capability.Manage}

// Every action but reading, cancelling and revoking asks for a fresh proof of identity: it decides where the
// content of the site may go. Taking the consent back never waits.
var unhurried = map[string]bool{"ai.providers.list": true, "ai.consent.revoke": true, "ai.use.read": true, "ai.jobs.cancel": true}

func (s *Service) allow(by auth.Session, action string) (reason string, err error) {
	if scope, ok := by.Principal.Scope(manage); !ok || scope != permission.All {
		return "permission", fmt.Errorf("%s required: %w", manage, permission.ErrForbidden)
	}
	if !unhurried[action] && !s.Sessions.Fresh(by) {
		return "reauthentication", accounts.ErrReauth
	}
	return "", nil
}

// run does an action if the session may, and records the refusal otherwise.
func (s *Service) run(ctx context.Context, by auth.Session, action, target string, do func() error) error {
	reason, err := s.allow(by, action)
	if err == nil {
		return do()
	}
	e := line(ctx, by, action, target, map[string]any{"outcome": "refused", "reason": reason})
	return errors.Join(err, s.Store.Record(context.WithoutCancel(ctx), e))
}

// line is an audit line of the AI category. It names a provider by its host, never by its address,
// which may hold a secret, and holds neither a key nor content.
func line(ctx context.Context, by auth.Session, action, target string, detail map[string]any) audit.Event {
	e := audit.New(ctx, by.Principal.AuditActor(), action, target)
	detail["ai"] = true
	e.Detail, _ = json.Marshal(detail) // strings, booleans and lists always encode
	return e
}

func describe(p Provider) map[string]any {
	host := ""
	if u, err := url.Parse(p.BaseURL); err == nil {
		host = u.Host
	}
	return map[string]any{"name": p.Name, "kind": p.Kind, "host": host, "model": p.Model}
}

// newID draws a UUID (version 4). It is drawn here and not by the database because a key is sealed for it.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// List returns every provider.
func (s *Service) List(ctx context.Context, by auth.Session) (all []Provider, err error) {
	err = s.run(ctx, by, "ai.providers.list", "", func() (err error) {
		all, err = s.Store.Providers(ctx)
		return err
	})
	return all, err
}

// Create adds a provider, without a key and without a consent: nothing is sent to it yet.
func (s *Service) Create(ctx context.Context, by auth.Session, in Input) (id string, err error) {
	const action = "ai.providers.create"
	err = s.run(ctx, by, action, "", func() error {
		in, err := in.check(s.Clients)
		if err != nil {
			return err
		}
		p := Provider{ID: newID(), Name: in.Name, Kind: in.Kind, BaseURL: in.BaseURL, Model: in.Model}
		id = p.ID
		return s.Store.Create(ctx, p, line(ctx, by, action, p.ID, describe(p)))
	})
	return id, err
}

// Update changes a provider. A new kind or address drops the key and the consent.
func (s *Service) Update(ctx context.Context, by auth.Session, id string, in Input) error {
	const action = "ai.providers.update"
	return s.run(ctx, by, action, id, func() error {
		in, err := in.check(s.Clients)
		if err != nil {
			return err
		}
		p := Provider{ID: id, Name: in.Name, Kind: in.Kind, BaseURL: in.BaseURL, Model: in.Model}
		return s.Store.Update(ctx, p, by.Principal.UserID(), line(ctx, by, action, id, describe(p)))
	})
}

// Delete removes a provider and its key, and ends its consent, whose record stays.
func (s *Service) Delete(ctx context.Context, by auth.Session, id string) error {
	return s.end(ctx, by, "ai.providers.delete", id, s.Store.Delete)
}

// end does an action that takes something away, which needs no more than the provider's identifier.
func (s *Service) end(ctx context.Context, by auth.Session, action, id string, do func(ctx context.Context, id, by string, e audit.Event) error) error {
	return s.run(ctx, by, action, id, func() error {
		return do(ctx, id, by.Principal.UserID(), line(ctx, by, action, id, map[string]any{}))
	})
}

// SetKey stores the key of a provider, in place of the one before.
func (s *Service) SetKey(ctx context.Context, by auth.Session, id, raw string) error {
	const action = "ai.key.set"
	return s.run(ctx, by, action, id, func() error {
		if s.Sealer == nil {
			return ErrUnavailable
		}
		key, err := NewKey(raw)
		if err != nil {
			return err
		}
		p, _, err := s.Store.Provider(ctx, id)
		if err != nil {
			return err
		}
		if !secure(p) {
			return invalid("a key is sent over HTTPS only: this provider's address starts with http://")
		}
		return s.Store.SetKey(ctx, p, s.Sealer.seal(key, p), key.hint(), line(ctx, by, action, id, describe(p)))
	})
}

// RemoveKey forgets the stored key of a provider.
func (s *Service) RemoveKey(ctx context.Context, by auth.Session, id string) error {
	const action = "ai.key.remove"
	return s.run(ctx, by, action, id, func() error {
		p, _, err := s.Store.Provider(ctx, id)
		if err != nil {
			return err
		}
		return s.Store.SetKey(ctx, p, nil, "", line(ctx, by, action, id, describe(p)))
	})
}

func secure(p Provider) bool {
	u, err := url.Parse(p.BaseURL)
	return err == nil && u.Scheme == "https"
}

// Agreement is a consent as a person gives it: to these kinds of data, for the address they were shown.
type Agreement struct {
	BaseURL string
	Classes []Class
}

// Consent records that the person agrees to send the kinds of data to the provider. It turns the
// provider on.
func (s *Service) Consent(ctx context.Context, by auth.Session, id string, a Agreement) error {
	const action = "ai.consent.give"
	return s.run(ctx, by, action, id, func() error {
		classes, err := checkClasses(a.Classes)
		if err != nil {
			return err
		}
		p, _, err := s.Store.Provider(ctx, id)
		if err != nil {
			return err
		}
		if p.BaseURL != a.BaseURL {
			return fmt.Errorf("the provider's address changed since it was shown: %w", permission.ErrConflict)
		}
		detail := describe(p)
		detail["classes"] = classes
		return s.Store.Consent(ctx, p, classes, by.Principal.UserID(), line(ctx, by, action, id, detail))
	})
}

// Revoke takes the consent back. No call starts after it.
func (s *Service) Revoke(ctx context.Context, by auth.Session, id string) error {
	return s.end(ctx, by, "ai.consent.revoke", id, s.Store.Revoke)
}

// Connect opens the way to a provider for the kinds of data a call carries. It is the only way, and it
// reads the consent every time: call it for each request, right before sending, and keep nothing of it.
func (s *Service) Connect(ctx context.Context, id string, classes ...Class) (Client, Provider, error) {
	p, sealed, err := s.Store.Provider(ctx, id)
	if err != nil {
		return nil, p, err
	}
	if !p.Consent.Covers(classes...) {
		return nil, p, ErrNoConsent
	}
	key, err := s.keyOf(p, sealed)
	if err != nil {
		return nil, p, err
	}
	sender, _, err := s.Clients.For(p.BaseURL)
	if err != nil {
		return nil, p, err
	}
	return newClient(p, key, sender), p, nil
}

// keyOf returns the key to call a provider with: the one stored for it, else the operator's. A server
// on the operator's own network may need none.
func (s *Service) keyOf(p Provider, sealed []byte) (Key, error) {
	switch {
	case !secure(p):
		return Key{}, nil
	case len(sealed) > 0 && s.Sealer == nil:
		return Key{}, ErrUnavailable
	case len(sealed) > 0:
		return s.Sealer.open(sealed, p)
	}
	key, ok := s.EnvKeys.For(p)
	if !ok && p.Kind == Anthropic {
		return Key{}, ErrNoKey
	}
	return key, nil
}

// Test asks a provider for the names of its models: it proves the address and the key, and sends no
// content. It needs the consent all the same, since the provider learns that the site exists.
func (s *Service) Test(ctx context.Context, by auth.Session, id string) (models []string, err error) {
	const action = "ai.providers.test"
	err = s.run(ctx, by, action, id, func() error {
		client, p, err := s.Connect(ctx, id)
		if err != nil {
			return err
		}
		models, err = client.Models(ctx)
		detail := describe(p)
		detail["outcome"] = "answered"
		if err != nil {
			detail["outcome"], detail["reason"] = "failed", err.Error()
		}
		return errors.Join(err, s.Store.Record(context.WithoutCancel(ctx), line(ctx, by, action, id, detail)))
	})
	return models, err
}
