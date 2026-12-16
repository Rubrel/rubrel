package help

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// memoryStore is a Store in memory that follows the PostgreSQL one; its tests are in postgres/.
type memoryStore struct {
	mu       sync.Mutex
	rows     map[[2]string]Override
	seen     map[string][]string
	lines    []audit.Event
	failWith error
}

func newMemoryStore() *memoryStore {
	return &memoryStore{rows: map[[2]string]Override{}, seen: map[string][]string{}}
}

func (m *memoryStore) Overrides(_ context.Context, locales []string) ([]Override, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Override
	for _, o := range m.rows {
		if slices.Contains(locales, o.Locale) {
			out = append(out, o)
		}
	}
	return out, m.failWith
}

func (m *memoryStore) Put(_ context.Context, o Override, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[[2]string{o.Key, o.Locale}] = o
	m.lines = append(m.lines, e)
	return m.failWith
}

func (m *memoryStore) Reset(_ context.Context, key, locale string, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rows[[2]string{key, locale}]; !ok {
		return permission.ErrNotFound
	}
	delete(m.rows, [2]string{key, locale})
	m.lines = append(m.lines, e)
	return nil
}

func (m *memoryStore) Seen(_ context.Context, user string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.seen[user]), m.failWith
}

func (m *memoryStore) See(_ context.Context, user, tour string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.Contains(m.seen[user], tour) {
		m.seen[user] = append(m.seen[user], tour)
	}
	return nil
}

func (m *memoryStore) Unsee(_ context.Context, user, tour string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seen[user] = slices.DeleteFunc(m.seen[user], func(t string) bool { return t == tour })
	return nil
}

func (m *memoryStore) Record(_ context.Context, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lines = append(m.lines, e)
	return m.failWith
}

func (m *memoryStore) actions() []string {
	var out []string
	for _, l := range m.lines {
		out = append(out, l.Action)
	}
	return out
}

// fixedSchema is a Schema that answers with what a test gives it.
type fixedSchema struct {
	collections []Collection
	err         error
}

func (f fixedSchema) Collections(context.Context, auth.Session) ([]Collection, error) {
	return f.collections, f.err
}

func session(t *testing.T, grants ...string) auth.Session { return sessionOf(t, "user-1", grants...) }

func sessionOf(t *testing.T, user string, grants ...string) auth.Session {
	t.Helper()
	var all []permission.Grant
	for _, g := range grants {
		p, err := capability.ParsePermission(g)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, permission.Grant{Permission: p, Scope: permission.All})
	}
	return auth.Session{Principal: auth.UserPrincipal(user, permission.Compile(permission.Role{Handle: "test", Grants: all}))}
}

var errBroken = errors.New("the store is broken")

// newService returns a service on a memory store, the core's help, and the schema of one collection.
func newService(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	store := newMemoryStore()
	schema := fixedSchema{collections: []Collection{{Handle: "articles", Fields: []Field{
		{Path: "title", Help: "What readers see first."}, {Path: "seo", Help: ""}, {Path: "seo.title", Help: "Shown in search results."},
	}}}}
	return &Service{Registry: NewCoreRegistry(), Store: store, Schema: schema}, store
}
