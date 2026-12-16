package entrylock

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// memory is a store that follows the rules of the database one, on a clock the test moves.
type memory struct {
	mu    sync.Mutex
	now   time.Time
	locks map[string]Lock
}

func (m *memory) Claim(_ context.Context, collection, entryID string, who Who, ttl time.Duration) (Lock, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if entryID != "entry-1" || collection != "articles" {
		return Lock{}, false, permission.ErrNotFound
	}
	held, ok := m.locks[entryID]
	if ok && (held.UserID != who.UserID || held.Tab != who.Tab) && m.now.Sub(held.Beat) < ttl {
		return held, false, nil
	}
	if !ok || held.UserID != who.UserID || held.Tab != who.Tab {
		held.Since = m.now
	}
	held.Who, held.Beat = who, m.now
	m.locks[entryID] = held
	return held, true, nil
}

func (m *memory) Take(_ context.Context, _, entryID string, who Who) (Lock, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.locks[entryID] = Lock{Who: who, Since: m.now, Beat: m.now}
	return m.locks[entryID], nil
}

func (m *memory) Release(_ context.Context, entryID string, who Who) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if held := m.locks[entryID]; held.UserID == who.UserID && held.Tab == who.Tab {
		delete(m.locks, entryID)
	}
	return nil
}

func session(t *testing.T, user, name string, grants ...string) auth.Session {
	t.Helper()
	return scoped(t, user, name, permission.All, grants...)
}

func scoped(t *testing.T, user, name string, scope permission.Scope, grants ...string) auth.Session {
	t.Helper()
	var all []permission.Grant
	for _, g := range grants {
		p, err := capability.ParsePermission(g)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, permission.Grant{Permission: p, Scope: scope})
	}
	return auth.Session{Name: name, Principal: auth.UserPrincipal(user, permission.Compile(permission.Role{Handle: "test", Grants: all}))}
}

const (
	tabA = "tab-aaaaaaaa"
	tabB = "tab-bbbbbbbb"
)

func newService() (*Service, *memory) {
	m := &memory{now: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC), locks: map[string]Lock{}}
	// Ana wrote entry-1; any other entry is not there.
	author := func(_ context.Context, _, id string) (string, error) {
		if id != "entry-1" {
			return "", permission.ErrNotFound
		}
		return "ana", nil
	}
	return &Service{Store: m, Author: author}, m
}

// ADR 0080: a person limited to their own entries is answered as for an entry that is not there, by every
// route, so that the name of whoever has someone else's entry open is not theirs to learn.
func TestAnEntryOfSomeoneElseIsNotThereForAPersonLimitedToTheirOwn(t *testing.T) {
	s, m := newService()
	ctx := t.Context()
	ana := session(t, "ana", "Ana", "entries:articles.update")
	eve := scoped(t, "eve", "Eve", permission.Own, "entries:articles.update")
	if _, err := s.Claim(ctx, ana, "articles", "entry-1", tabA); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Claim(ctx, eve, "articles", "entry-1", tabB); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Eve's claim = %v; want not found", err)
	}
	if _, err := s.Take(ctx, eve, "articles", "entry-1", tabB); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Eve's take-over = %v; want not found", err)
	}
	if err := s.Release(ctx, eve, "articles", "entry-1", tabB); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Eve's release = %v; want not found", err)
	}
	if _, err := s.Claim(ctx, eve, "articles", "unknown", tabB); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Eve on an unknown entry = %v; want the same answer", err)
	}
	if held := m.locks["entry-1"]; held.UserID != "ana" {
		t.Errorf("the lock after Eve's calls = %+v; want Ana's", held)
	}
	// Her own entries are hers: the same person, as their author, is let in.
	if _, err := s.Claim(ctx, scoped(t, "ana", "Ana", permission.Own, "entries:articles.update"), "articles", "entry-1", tabA); err != nil {
		t.Errorf("an author limited to their own entries = %v", err)
	}
}

// F-EDIT-05: the first window holds the lock; another person is told who, and may take it over.
func TestAnotherPersonIsToldWhoHasTheEntryAndMayTakeItOver(t *testing.T) {
	s, m := newService()
	ctx := t.Context()
	ana := session(t, "ana", "Ana", "entries:articles.update")
	ben := session(t, "ben", "Ben", "entries:articles.update")

	st, err := s.Claim(ctx, ana, "articles", "entry-1", tabA)
	if err != nil || !st.Held {
		t.Fatalf("Ana's claim = %+v, %v", st, err)
	}
	if st, err = s.Claim(ctx, ben, "articles", "entry-1", tabB); err != nil || st.Held || st.Holder.Name != "Ana" {
		t.Fatalf("Ben's claim = %+v, %v; want Ana's lock", st, err)
	}
	// The heartbeat keeps Ana's lock past the time it would have expired.
	m.now = m.now.Add(30 * time.Second)
	if st, _ = s.Claim(ctx, ana, "articles", "entry-1", tabA); !st.Held {
		t.Fatal("Ana's heartbeat lost the lock")
	}
	m.now = m.now.Add(30 * time.Second)
	if st, _ = s.Claim(ctx, ben, "articles", "entry-1", tabB); st.Held {
		t.Fatal("Ben got a lock that was refreshed 30 seconds ago")
	}
	// Ana's second window is told about her first one.
	if st, _ = s.Claim(ctx, ana, "articles", "entry-1", "tab-cccccccc"); st.Held || st.Holder.UserID != "ana" {
		t.Fatalf("Ana's second window = %+v", st)
	}
	// Taking over is on purpose, and the previous holder learns it at its next beat.
	if st, err = s.Take(ctx, ben, "articles", "entry-1", tabB); err != nil || !st.Held {
		t.Fatalf("Take = %+v, %v", st, err)
	}
	if st, _ = s.Claim(ctx, ana, "articles", "entry-1", tabA); st.Held || st.Holder.Name != "Ben" {
		t.Fatalf("Ana after the take-over = %+v", st)
	}
}

func TestALockExpiresWhenTheBeatsStop(t *testing.T) {
	s, m := newService()
	ana := session(t, "ana", "Ana", "entries:articles.update")
	ben := session(t, "ben", "Ben", "entries:articles.update")
	_, _ = s.Claim(t.Context(), ana, "articles", "entry-1", tabA)
	m.now = m.now.Add(TTL + time.Second)
	if st, err := s.Claim(t.Context(), ben, "articles", "entry-1", tabB); err != nil || !st.Held {
		t.Fatalf("Ben's claim after the expiry = %+v, %v", st, err)
	}
}

func TestReleasingLetsGoOnlyOfOwnLock(t *testing.T) {
	s, m := newService()
	ctx := t.Context()
	ana := session(t, "ana", "Ana", "entries:articles.update")
	ben := session(t, "ben", "Ben", "entries:articles.update")
	_, _ = s.Claim(ctx, ana, "articles", "entry-1", tabA)
	if err := s.Release(ctx, ben, "articles", "entry-1", tabB); err != nil || len(m.locks) != 1 {
		t.Fatalf("Ben released Ana's lock: %v, %v", err, m.locks)
	}
	if err := s.Release(ctx, ana, "articles", "entry-1", tabA); err != nil || len(m.locks) != 0 {
		t.Fatalf("Ana's release: %v, %v", err, m.locks)
	}
}

// Who is editing is not for a person who could not edit the entry: the answer is the one for a missing entry.
func TestWhoMayNotEditIsToldTheEntryIsNotThere(t *testing.T) {
	s, _ := newService()
	reader := session(t, "rae", "Rae", "entries:articles.read")
	for name, call := range map[string]func() error{
		"claim":   func() error { _, err := s.Claim(t.Context(), reader, "articles", "entry-1", tabA); return err },
		"take":    func() error { _, err := s.Take(t.Context(), reader, "articles", "entry-1", tabA); return err },
		"release": func() error { return s.Release(t.Context(), reader, "articles", "entry-1", tabA) },
	} {
		if err := call(); !errors.Is(err, permission.ErrNotFound) {
			t.Errorf("%s by a reader = %v; want not found", name, err)
		}
	}
}

func TestAWindowNameIsOneTheEditorMakes(t *testing.T) {
	s, _ := newService()
	ana := session(t, "ana", "Ana", "entries:articles.update")
	for _, tab := range []string{"", "short", "has a space in it", strings.Repeat("a", 65)} {
		if _, err := s.Claim(t.Context(), ana, "articles", "entry-1", tab); !errors.Is(err, ErrTab) || !errors.Is(err, permission.ErrInvalid) {
			t.Errorf("Claim(%q) = %v; want ErrTab", tab, err)
		}
	}
}

const lockRoute = "/api/v1/admin/collections/{collection}/entries/{id}/lock"

type call struct {
	t *testing.T
	s *Service
}

// do calls a route the way the account handler does: with a session, a body and the path's values.
func (c call) do(by auth.Session, route, body string) (map[string]any, error) {
	c.t.Helper()
	handler := Routes(c.s).SignedIn[route]
	if handler == nil {
		c.t.Fatalf("no route %q", route)
	}
	method, target, _ := strings.Cut(route, " ")
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.SetPathValue("collection", "articles")
	r.SetPathValue("id", "entry-1")
	out, err := handler(r, by)
	if err != nil || out == nil {
		return nil, err
	}
	raw, _ := json.Marshal(out)
	var view map[string]any
	_ = json.Unmarshal(raw, &view)
	return view, nil
}

func TestTheRoutes(t *testing.T) {
	s, _ := newService()
	c := call{t, s}
	ana := session(t, "ana", "Ana", "entries:articles.update")
	ben := session(t, "ben", "Ben", "entries:articles.update")
	mine, err := c.do(ana, "POST "+lockRoute, `{"tab":"`+tabA+`"}`)
	if err != nil || mine["held"] != true || mine["beat"] != float64(15) || mine["holder"] != nil {
		t.Fatalf("claim = %v, %v", mine, err)
	}
	theirs, err := c.do(ben, "POST "+lockRoute, `{"tab":"`+tabB+`"}`)
	holder, _ := theirs["holder"].(map[string]any)
	if err != nil || theirs["held"] != false || holder["name"] != "Ana" || holder["you"] != false {
		t.Fatalf("claim by another = %v, %v", theirs, err)
	}
	second, _ := c.do(ana, "POST "+lockRoute, `{"tab":"tab-cccccccc"}`)
	if holder, _ := second["holder"].(map[string]any); holder["you"] != true {
		t.Fatalf("a second window of the same person = %v", second)
	}
	if took, err := c.do(ben, "POST "+lockRoute+"/take", `{"tab":"`+tabB+`"}`); err != nil || took["held"] != true {
		t.Fatalf("take = %v, %v", took, err)
	}
	if out, err := c.do(ben, "DELETE "+lockRoute, `{"tab":"`+tabB+`"}`); err != nil || out != nil {
		t.Fatalf("release = %v, %v", out, err)
	}
}

func TestTheRoutesRefuseWhatIsWrong(t *testing.T) {
	s, _ := newService()
	c := call{t, s}
	ana := session(t, "ana", "Ana", "entries:articles.update")
	for _, route := range []string{"POST " + lockRoute, "POST " + lockRoute + "/take", "DELETE " + lockRoute} {
		if _, err := c.do(ana, route, `{"unknown":1}`); err == nil {
			t.Errorf("%s accepted a body with an unknown field", route)
		}
		if _, err := c.do(ana, route, `{"tab":"no"}`); !errors.Is(err, ErrTab) {
			t.Errorf("%s with a bad window name = %v", route, err)
		}
	}
}
