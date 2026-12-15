package botauth

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// memoryStore is a Store in memory, for the tests of what sits on top of it.
type memoryStore struct {
	mu       sync.Mutex
	agents   []Agent
	settings Settings
	counts   map[Count]int64
	lines    []audit.Event
	failWith error
	pruned   time.Time
}

func newMemoryStore() *memoryStore {
	return &memoryStore{settings: DefaultSettings(), counts: map[Count]int64{}}
}

func (m *memoryStore) fail() error { return m.failWith }

func (m *memoryStore) Agents(context.Context) ([]Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.agents), m.fail()
}

func (m *memoryStore) CreateAgent(_ context.Context, a Agent, e audit.Event) (Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, other := range m.agents {
		if (a.Origin != "" && other.Origin == a.Origin) || (a.Token != "" && other.Token == a.Token) {
			return Agent{}, permission.ErrConflict
		}
	}
	a.ID = "agent-" + strconv.Itoa(len(m.agents)+1)
	m.agents, m.lines = append(m.agents, a), append(m.lines, e)
	return a, m.fail()
}

func (m *memoryStore) UpdateAgent(_ context.Context, a Agent, e audit.Event) (Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, other := range m.agents {
		if other.ID == a.ID {
			m.agents[i], m.lines = a, append(m.lines, e)
			return a, nil
		}
	}
	return Agent{}, permission.ErrNotFound
}

func (m *memoryStore) DeleteAgent(_ context.Context, id string, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, a := range m.agents {
		if a.ID == id {
			m.agents, m.lines = slices.Delete(m.agents, i, i+1), append(m.lines, e)
			return nil
		}
	}
	return permission.ErrNotFound
}

func (m *memoryStore) Settings(context.Context) (Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings, m.fail()
}

func (m *memoryStore) SaveSettings(_ context.Context, s Settings, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings, m.lines = s, append(m.lines, e)
	return nil
}

func (m *memoryStore) AddTraffic(_ context.Context, counts []Count) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range counts {
		n := c.Requests
		c.Requests = 0
		m.counts[c] += n
	}
	return m.fail()
}

func (m *memoryStore) Traffic(_ context.Context, since time.Time) ([]Traffic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Traffic
	for c, n := range m.counts {
		if !c.Bucket.Before(since) {
			out = append(out, Traffic{Agent: c.Agent, Class: c.Class, Decision: c.Decision, Reason: c.Reason, Requests: n, LastSeen: c.Bucket})
		}
	}
	return out, m.fail()
}

func (m *memoryStore) Prune(_ context.Context, before time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruned = before
	return 0, m.fail()
}

func (m *memoryStore) Record(_ context.Context, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lines = append(m.lines, e)
	return m.fail()
}

func (m *memoryStore) total(agent, class, decision string) (n int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for c, v := range m.counts {
		if c.Agent == agent && c.Class == class && c.Decision == decision {
			n += v
		}
	}
	return n
}

var errBroken = errors.New("the database is down")

func session(t testing.TB, grants ...string) auth.Session {
	t.Helper()
	var all []permission.Grant
	for _, g := range grants {
		p, err := capability.ParsePermission(g)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, permission.Grant{Permission: p, Scope: permission.All})
	}
	return auth.Session{Principal: auth.UserPrincipal("user-1", permission.Compile(permission.Role{Handle: "test", Grants: all}))}
}

func newService(t testing.TB) (*Service, *memoryStore) {
	t.Helper()
	store := newMemoryStore()
	clock := epoch
	return &Service{Store: store, Traffic: &Recorder{Sink: store}, Now: func() time.Time { return clock }}, store
}
