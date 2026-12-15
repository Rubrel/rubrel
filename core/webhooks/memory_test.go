package webhooks

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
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
	mu         sync.Mutex
	hooks      map[string]Webhook
	secrets    map[string][]byte
	deliveries []*Job
	lines      []audit.Event
	failWith   error
	finishErr  error
}

func newMemoryStore() *memoryStore {
	return &memoryStore{hooks: map[string]Webhook{}, secrets: map[string][]byte{}}
}

func (m *memoryStore) fail() error { return m.failWith }

func (m *memoryStore) Webhooks(context.Context) ([]Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []Webhook
	for _, w := range m.hooks {
		all = append(all, w)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all, m.fail()
}

func (m *memoryStore) Webhook(_ context.Context, id string) (Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.hooks[id]
	if !ok {
		return Webhook{}, permission.ErrNotFound
	}
	return w, nil
}

func (m *memoryStore) Create(_ context.Context, w Webhook, sealed []byte, e audit.Event) (Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.ID = fmt.Sprint("hook-", len(m.hooks)+1)
	m.hooks[w.ID], m.secrets[w.ID] = w, sealed
	m.lines = append(m.lines, e)
	return w, nil
}

func (m *memoryStore) Update(_ context.Context, w Webhook, e audit.Event) (Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hooks[w.ID] = w
	m.lines = append(m.lines, e)
	return w, nil
}

func (m *memoryStore) Rotate(_ context.Context, id, prefix string, sealed []byte, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.hooks[id]; !ok {
		return permission.ErrNotFound
	}
	w := m.hooks[id]
	w.SecretPrefix = prefix
	m.hooks[id], m.secrets[id] = w, sealed
	m.lines = append(m.lines, e)
	return nil
}

func (m *memoryStore) Delete(_ context.Context, id string, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.hooks[id]; !ok {
		return permission.ErrNotFound
	}
	delete(m.hooks, id)
	m.lines = append(m.lines, e)
	return nil
}

func (m *memoryStore) Record(_ context.Context, e audit.Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lines = append(m.lines, e)
	return m.fail()
}

func (m *memoryStore) Enqueue(_ context.Context, q Enqueue) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.fail(); err != nil {
		return 0, err
	}
	var n int
	for id, w := range m.hooks {
		asked := w.Enabled && slices.Contains(w.Events, q.Event) && (q.Collection == "" || len(w.Collections) == 0 || slices.Contains(w.Collections, q.Collection))
		if (q.WebhookID == "" && !asked) || (q.WebhookID != "" && q.WebhookID != id) {
			continue
		}
		n++
		deliveryID := fmt.Sprint("delivery-", len(m.deliveries)+1)
		var body map[string]any
		_ = json.Unmarshal(q.Payload, &body)
		body["id"] = deliveryID
		raw, _ := json.Marshal(body)
		m.deliveries = append(m.deliveries, &Job{
			Delivery: Delivery{ID: deliveryID, WebhookID: id, Event: q.Event, Status: Pending},
			URL:      w.URL, Body: raw, Sealed: m.secrets[id],
		})
	}
	return n, nil
}

func (m *memoryStore) Deliveries(_ context.Context, id string, limit int) ([]Delivery, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Delivery
	for _, j := range m.deliveries {
		if j.WebhookID == id && len(out) < limit {
			out = append(out, j.Delivery)
		}
	}
	return out, nil
}

func (m *memoryStore) Claim(_ context.Context, now time.Time, lease time.Duration, limit int) ([]Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.fail(); err != nil {
		return nil, err
	}
	var out []Job
	for _, j := range m.deliveries {
		if j.Status == Pending && !j.NextAttemptAt.After(now) && len(out) < limit {
			j.Attempts++
			j.NextAttemptAt = now.Add(lease)
			out = append(out, *j)
		}
	}
	return out, nil
}

func (m *memoryStore) Finish(_ context.Context, id string, r Result) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.finishErr != nil {
		return m.finishErr
	}
	for _, j := range m.deliveries {
		if j.ID == id {
			j.Status, j.NextAttemptAt, j.ResponseStatus, j.Error, j.Duration = r.State, r.Next, r.Status, r.Error, r.Duration
			j.AttemptedAt = r.At
		}
	}
	return nil
}

func (m *memoryStore) Prune(_ context.Context, before time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.deliveries)
	m.deliveries = slices.DeleteFunc(m.deliveries, func(j *Job) bool { return j.Status != Pending && j.AttemptedAt.Before(before) })
	return n - len(m.deliveries), m.fail()
}

func (m *memoryStore) actions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, e := range m.lines {
		out = append(out, e.Action)
	}
	return out
}

// session returns a signed-in session holding the permissions, which nothing narrows.
func session(t *testing.T, grants ...string) auth.Session {
	t.Helper()
	var all []permission.Grant
	for _, g := range grants {
		p, err := capability.ParsePermission(g)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, permission.Grant{Permission: p, Scope: permission.All})
	}
	role := permission.Role{Handle: "test", Grants: all}
	return auth.Session{Principal: auth.UserPrincipal("user-1", permission.Compile(role))}
}

type freshness bool

func (f freshness) Fresh(auth.Session) bool { return bool(f) }

// newService returns a service on a memory store with a client that allows 127.0.0.1 and the ports.
func newService(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	store := newMemoryStore()
	sealer, err := NewSealer(string(randomText(t)))
	if err != nil {
		t.Fatal(err)
	}
	return &Service{Store: store, Sealer: sealer, URLs: outbound.New(outbound.Policy{Ports: []int{80, 443, 8080}}), Sessions: freshness(true)}, store
}
