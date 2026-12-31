package ai

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/permission"
)

// memoryStore is a Store in memory that follows the PostgreSQL one; its tests are in postgres/.
type memoryStore struct {
	providers map[string]Provider
	sealed    map[string][]byte
	lines     []audit.Event
	failWith  error
}

func (m *memoryStore) Providers(context.Context) ([]Provider, error) {
	var all []Provider
	for _, p := range m.providers {
		all = append(all, p)
	}
	slices.SortFunc(all, func(a, b Provider) int { return strings.Compare(a.Name, b.Name) })
	return all, m.failWith
}

func (m *memoryStore) Provider(_ context.Context, id string) (Provider, []byte, error) {
	p, ok := m.providers[id]
	if !ok {
		return p, nil, permission.ErrNotFound
	}
	return p, m.sealed[id], m.failWith
}

func (m *memoryStore) put(p Provider, e audit.Event) error {
	m.providers[p.ID] = p
	return m.Record(context.Background(), e)
}

func (m *memoryStore) Create(_ context.Context, p Provider, e audit.Event) error { return m.put(p, e) }

func (m *memoryStore) Update(_ context.Context, p Provider, _ string, e audit.Event) error {
	old, ok := m.providers[p.ID]
	if !ok {
		return permission.ErrNotFound
	}
	if old.Kind == p.Kind && old.BaseURL == p.BaseURL {
		p.HasKey, p.KeyHint, p.Consent = old.HasKey, old.KeyHint, old.Consent
	} else {
		delete(m.sealed, p.ID)
	}
	return m.put(p, e)
}

func (m *memoryStore) Delete(_ context.Context, id, _ string, e audit.Event) error {
	delete(m.providers, id)
	return m.Record(context.Background(), e)
}

func (m *memoryStore) SetKey(_ context.Context, p Provider, sealed []byte, hint string, e audit.Event) error {
	m.sealed[p.ID], p.HasKey, p.KeyHint = sealed, sealed != nil, hint
	return m.put(p, e)
}

func (m *memoryStore) Consent(_ context.Context, p Provider, classes []Class, by string, e audit.Event) error {
	p.Consent = &Consent{Classes: classes, GivenBy: by, GivenByName: "Ada", GivenAt: time.Unix(1, 0)}
	return m.put(p, e)
}

func (m *memoryStore) Revoke(_ context.Context, id, _ string, e audit.Event) error {
	p := m.providers[id]
	p.Consent = nil
	return m.put(p, e)
}

func (m *memoryStore) Record(_ context.Context, e audit.Event) error {
	m.lines = append(m.lines, e)
	return nil
}

// fakeSender answers instead of a provider and keeps what it was sent.
type fakeSender struct {
	answer outbound.Response
	err    error
	sent   []outbound.Request
}

func (f *fakeSender) Do(_ context.Context, r outbound.Request) (outbound.Response, error) {
	f.sent = append(f.sent, r)
	return f.answer, f.err
}

func (f *fakeSender) Check(raw string) (*url.URL, error) {
	return outbound.New(outbound.AI(outbound.Policy{})).Check(raw)
}

type fresh bool

func (f fresh) Fresh(auth.Session) bool { return bool(f) }

// admin is a session of someone who manages the settings; nobody holds nothing.
func admin(t *testing.T) auth.Session {
	t.Helper()
	p, err := capability.ParsePermission("settings.manage")
	if err != nil {
		t.Fatal(err)
	}
	return sessionOf(permission.Role{Handle: "admin", Grants: []permission.Grant{{Permission: p, Scope: permission.All}}})
}

func sessionOf(r permission.Role) auth.Session {
	return auth.Session{Principal: auth.UserPrincipal("user-1", permission.Compile(r))}
}

type fixture struct {
	*testing.T
	*Service
	store  *memoryStore
	sender *fakeSender
	by     auth.Session
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	sealer, err := NewSealer(rand.Text() + rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	store := &memoryStore{providers: map[string]Provider{}, sealed: map[string][]byte{}}
	sender := &fakeSender{answer: outbound.Response{Status: 200, Body: []byte(`{"data":[{"id":"b"},{"id":"a"},{"id":""}]}`)}}
	return &fixture{T: t, store: store, sender: sender, by: admin(t), Service: &Service{
		Store: store, Sealer: sealer, EnvKeys: EnvKeys{}, Sessions: fresh(true),
		Clients: Clients{Secure: sender, Local: sender},
	}}
}

// fakeKey is long enough to have a hint, and is nobody's.
const fakeKey = "not-a-real-key-0000-wxyz"

// provider adds one, with a key and a consent for everything.
func (f *fixture) provider(in Input) Provider {
	f.Helper()
	id, err := f.Create(f.Context(), f.by, in)
	if err != nil {
		f.Fatal(err)
	}
	f.must(f.SetKey(f.Context(), f.by, id, fakeKey))
	f.must(f.Consent(f.Context(), f.by, id, Agreement{BaseURL: in.BaseURL, Classes: Classes}))
	return f.store.providers[id]
}

func (f *fixture) must(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func (f *fixture) want(err, wanted error) {
	f.Helper()
	if !errors.Is(err, wanted) {
		f.Errorf("got %v, want %v", err, wanted)
	}
}

var claude = Input{Name: "Claude", Kind: Anthropic, BaseURL: "https://api.anthropic.com", Model: "some-model"}
