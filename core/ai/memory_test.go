package ai

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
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
	settings  json.RawMessage
	version   int
	jobs      []*Job
	calls     map[string]Call
	outcomes  []Outcome
	mu        sync.Mutex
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
	for _, j := range m.jobs {
		j.Status = Cancelled
	}
	return m.put(p, e)
}

func (m *memoryStore) Settings(context.Context) (json.RawMessage, int, error) {
	return m.settings, m.version, m.failWith
}

func (m *memoryStore) SaveSettings(_ context.Context, raw json.RawMessage, version int, e audit.Event) error {
	if version != m.version {
		return permission.ErrConflict
	}
	m.settings, m.version = raw, version+1
	return m.Record(context.Background(), e)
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
	store := &memoryStore{calls: map[string]Call{}, providers: map[string]Provider{}, sealed: map[string][]byte{}}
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

// jobsInMemory is a JobStore in memory that follows the PostgreSQL one.
type jobsInMemory struct {
	*memoryStore
	// lost fails what records a call or a job.
	lost error
}

func (m jobsInMemory) Enqueue(_ context.Context, j Job) (string, error) {
	j.ID, j.Status = newID(), Queued
	m.jobs = append(m.jobs, &j)
	return j.ID, m.lost
}

func (m jobsInMemory) Claim(_ context.Context, _ time.Time, _ time.Duration, limit int) ([]Job, error) {
	var taken []Job
	for _, j := range m.jobs {
		if j.Status == Queued && len(taken) < limit {
			j.Status = Running
			j.Attempts++
			taken = append(taken, *j)
		}
	}
	return taken, m.failWith
}

func (m jobsInMemory) Reserve(_ context.Context, c Call, _ time.Time, site, task Limit) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	asked := Totals{int64(c.Usage.Input + c.Usage.Output), c.Micros}
	if m.job(c.JobID).Status != Running {
		return ErrStopped
	}
	if !site.Allows(Totals{}, asked) || !task.Allows(Totals{}, asked) {
		return ErrBudget
	}
	m.calls[c.ID] = c
	return nil
}

func (m jobsInMemory) Settle(ctx context.Context, _ string, o Outcome, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.outcomes = append(m.outcomes, o)
	return errors.Join(m.lost, m.Record(ctx, e))
}

func (m jobsInMemory) Release(_ context.Context, id string) error {
	delete(m.calls, id)
	return m.lost
}

// job returns a job by its identifier; the tests only ask for those they made.
func (m jobsInMemory) job(id string) *Job {
	return m.jobs[slices.IndexFunc(m.jobs, func(j *Job) bool { return j.ID == id })]
}

func (m jobsInMemory) set(id, status string, result json.RawMessage, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j := m.job(id); j.Status == Running {
		j.Status, j.Result, j.Reason = status, result, reason
	}
	return nil
}

func (m jobsInMemory) Retry(_ context.Context, id string, at time.Time, reason string) error {
	return m.set(id, "waiting until "+at.Format(time.TimeOnly), nil, reason)
}

func (m jobsInMemory) End(_ context.Context, id, status string, result json.RawMessage, reason string) error {
	return m.set(id, status, result, reason)
}

func (m jobsInMemory) Cancel(ctx context.Context, id string, e audit.Event) error {
	m.job(id).Status = Cancelled
	return m.Record(ctx, e)
}

func (m jobsInMemory) Jobs(context.Context, int) ([]Job, error) {
	all := make([]Job, len(m.jobs))
	for i, j := range m.jobs {
		all[i] = *j
	}
	return all, m.lost
}

func (m jobsInMemory) Use(context.Context, time.Time) ([]TaskUse, error) {
	return []TaskUse{{Task: EntrySummary, Calls: 1}}, m.failWith
}

func (m jobsInMemory) About(context.Context, string) ([]Job, []Suggestion, error) {
	return nil, nil, nil
}

func (m jobsInMemory) Suggestion(context.Context, string) (Suggestion, error) {
	return Suggestion{}, nil
}

func (m jobsInMemory) Decide(context.Context, string, string, audit.Event) error { return nil }

func (m jobsInMemory) Prune(_ context.Context, before time.Time) error {
	m.jobs = slices.DeleteFunc(m.jobs, func(j *Job) bool { return j.Created.Before(before) })
	return nil
}
