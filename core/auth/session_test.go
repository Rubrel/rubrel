package auth

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// memorySessions is an in-memory SessionStore over the tokens of a fixture.
type memorySessions struct {
	tokens *memoryTokens
	rows   map[string]storedSession
	events []audit.Event
	// fail names the method that fails.
	fail string
}

type storedSession struct {
	tokenID           string
	lastSeen, expires time.Time
}

var errStore = errors.New("store down")

func (m *memorySessions) err(method string) error {
	if m.fail == method {
		return errStore
	}
	return nil
}

func (m *memorySessions) CreateSession(_ context.Context, h []byte, tokenID string, at, expires time.Time, e audit.Event) error {
	if err := m.err("create"); err != nil {
		return err
	}
	m.rows[string(h)] = storedSession{tokenID: tokenID, lastSeen: at, expires: expires}
	m.events = append(m.events, e)
	return nil
}

func (m *memorySessions) Session(_ context.Context, h []byte) (SessionRecord, error) {
	row, ok := m.rows[string(h)]
	if err := m.err("session"); err != nil {
		return SessionRecord{}, err
	}
	if !ok {
		return SessionRecord{}, ErrNotFound
	}
	_, c, _ := m.tokens.find(row.tokenID)
	c.OwnerDisabled = m.tokens.disabled[c.OwnerID]
	return SessionRecord{LastSeenAt: row.lastSeen, ExpiresAt: row.expires, Email: c.OwnerID + "@example.com", Name: c.OwnerID, Credential: c}, nil
}

func (m *memorySessions) TouchSession(_ context.Context, h []byte, at time.Time) error {
	row := m.rows[string(h)]
	row.lastSeen = at
	m.rows[string(h)] = row
	return m.err("touch")
}

func (m *memorySessions) DeleteSession(_ context.Context, h []byte, e audit.Event) error {
	delete(m.rows, string(h))
	m.events = append(m.events, e)
	return m.err("delete")
}

func (m *memorySessions) Append(_ context.Context, e audit.Event) error {
	m.events = append(m.events, e)
	return m.err("append")
}

type sessionFixture struct {
	fixture
	rows     *memorySessions
	sessions *Sessions
	clock    time.Time
}

func newSessionFixture(t *testing.T) *sessionFixture {
	t.Helper()
	f := &sessionFixture{fixture: newFixture(t), clock: now}
	f.svc.now = func() time.Time { return f.clock }
	f.rows = &memorySessions{tokens: f.store, rows: map[string]storedSession{}}
	f.sessions = NewSessions(f.svc, f.rows)
	return f
}

var client = netip.MustParseAddr("192.0.2.7")

func (f *sessionFixture) signIn(t *testing.T, req NewToken) (string, Session, Token) {
	t.Helper()
	token, secret := f.create(t, req)
	cookie, session, err := f.sessions.SignIn(t.Context(), secret.Reveal(), client)
	if err != nil {
		t.Fatalf("SignIn() = %v", err)
	}
	return cookie, session, token
}

// F-USR-01, ADR 0046: a personal token opens a session that acts for its owner, keeps the token's
// restrictions, and cannot mint tokens.
func TestSignInOpensASession(t *testing.T) {
	f := newSessionFixture(t)
	cookie, session, _ := f.signIn(t, NewToken{Kind: Personal, Restrictions: Restrictions{Collections: []string{"articles"}}})
	if session.Principal.UserID() != "admin" || session.Email != "admin@example.com" || !session.ExpiresAt.Equal(now.Add(SessionLifetime)) {
		t.Fatalf("session = %+v", session)
	}
	if actor := session.Principal.AuditActor(); actor != (audit.Actor{Kind: audit.User, ID: "admin"}) {
		t.Fatalf("actor = %+v, want the user", actor)
	}
	if !session.Principal.Allows(perm(t, "entries:articles.read")) || session.Principal.Allows(perm(t, "entries:pages.read")) {
		t.Fatal("the session does not keep the token's collection restriction")
	}
	if _, _, err := f.svc.CreateToken(t.Context(), session.Principal, NewToken{Kind: Personal, Name: "x", ExpiresAt: now.Add(time.Hour)}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("CreateToken() from a token's session = %v, want ErrForbidden", err)
	}
	if !session.ChecksCSRF(session.CSRF) || session.ChecksCSRF("") || session.ChecksCSRF(cookie) || session.CSRF == cookie {
		t.Fatal("wrong CSRF check")
	}
	for h := range f.rows.rows {
		if h == cookie || h != string(hash(cookie)) {
			t.Fatal("the store holds something other than the hash of the secret")
		}
	}
	if e := f.rows.events[0]; e.Action != "session.signIn" || e.Actor.ID != "admin" || e.Address != client {
		t.Fatalf("event = %+v", e)
	}
}

func TestSignInRefusesOtherTokens(t *testing.T) {
	f := newSessionFixture(t)
	_, agent := f.create(t, NewToken{Kind: Agent, OwnerID: "agent"})
	_, public := f.create(t, NewToken{Kind: PublicRead})
	for name, raw := range map[string]string{"agent": agent.Reveal(), "public": public.Reveal(), "garbage": "nope"} {
		if _, _, err := f.sessions.SignIn(t.Context(), raw, client); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: SignIn() = %v, want ErrInvalidToken", name, err)
		}
	}
	if len(f.rows.rows) != 0 || len(f.rows.events) != 3 {
		t.Fatalf("sessions %d, events %+v", len(f.rows.rows), f.rows.events)
	}
	for _, e := range f.rows.events {
		if e.Action != "session.signInRefused" || e.Address != client {
			t.Fatalf("event = %+v", e)
		}
	}
}

// A session never outlives its token, ends after its lifetime or when idle, and follows the token.
func TestSessionEnds(t *testing.T) {
	cases := map[string]func(f *sessionFixture, token Token){
		"idle":     func(f *sessionFixture, _ Token) { f.clock = now.Add(SessionIdle) },
		"lifetime": func(f *sessionFixture, _ Token) { f.clock = now.Add(SessionLifetime) },
		"revoked": func(f *sessionFixture, token Token) {
			if err := f.svc.RevokeToken(context.Background(), f.admin, token.ID); err != nil {
				panic(err)
			}
		},
		"disabled owner": func(f *sessionFixture, _ Token) { f.store.disabled["admin"] = true },
	}
	for name, end := range cases {
		f := newSessionFixture(t)
		cookie, _, token := f.signIn(t, NewToken{Kind: Personal})
		end(f, token)
		if _, err := f.sessions.Resume(t.Context(), cookie, client); !errors.Is(err, ErrNoSession) {
			t.Errorf("%s: Resume() = %v, want ErrNoSession", name, err)
		}
	}
	f := newSessionFixture(t)
	cookie, session, _ := f.signIn(t, NewToken{Kind: Personal, ExpiresAt: now.Add(time.Hour)})
	if !session.ExpiresAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("expiry = %v, want the token's", session.ExpiresAt)
	}
	// Each request slides the idle window; signing out closes the session at once.
	f.clock = now.Add(30 * time.Minute)
	if _, err := f.sessions.Resume(t.Context(), cookie, client); err != nil || !f.rows.rows[string(hash(cookie))].lastSeen.Equal(f.clock) {
		t.Fatalf("Resume() = %v, last use not recorded", err)
	}
	if err := f.sessions.SignOut(t.Context(), cookie, session); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sessions.Resume(t.Context(), cookie, client); !errors.Is(err, ErrNoSession) {
		t.Fatalf("Resume() after sign-out = %v", err)
	}
	if e := f.rows.events[len(f.rows.events)-1]; e.Action != "session.signOut" || e.Actor.Kind != audit.User {
		t.Fatalf("event = %+v", e)
	}
}

// ADR 0046: ten failures per client in a quarter of an hour; successes are not counted, and an IPv6
// client is its whole /64.
func TestSignInIsRateLimited(t *testing.T) {
	f := newSessionFixture(t)
	_, secret := f.create(t, NewToken{Kind: Personal})
	for range signInAttempts + 2 {
		if _, _, err := f.sessions.SignIn(t.Context(), secret.Reveal(), client); err != nil {
			t.Fatalf("a successful sign-in was limited: %v", err)
		}
	}
	for i := range signInAttempts {
		from := netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, 15: byte(i)})
		if _, _, err := f.sessions.SignIn(t.Context(), "guess", from); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("attempt %d = %v", i, err)
		}
	}
	events := len(f.rows.events)
	var limited RateLimitError
	_, _, err := f.sessions.SignIn(t.Context(), secret.Reveal(), netip.MustParseAddr("2001:db8::ffff"))
	if !errors.As(err, &limited) || limited.RetryAfter != signInWindow || limited.Error() == "" {
		t.Fatalf("SignIn() = %v, want a rate limit", err)
	}
	if len(f.rows.events) != events {
		t.Fatal("a limited attempt is still logged")
	}
	if _, _, err := f.sessions.SignIn(t.Context(), secret.Reveal(), client); err != nil {
		t.Fatalf("another client = %v", err)
	}
	f.clock = now.Add(signInWindow)
	if _, _, err := f.sessions.SignIn(t.Context(), "guess", netip.MustParseAddr("2001:db8::1")); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("after the window = %v", err)
	}
}

func TestLimiterForgetsClientsWhenFull(t *testing.T) {
	l := newLimiter()
	address := netip.MustParseAddr("10.0.0.0")
	next := func() netip.Addr { address = address.Next(); return address }
	for range maxTracked {
		l.take(next(), now)
	}
	l.take(next(), now) // full of live windows: one is dropped
	if len(l.clients) != maxTracked {
		t.Fatalf("%d clients tracked, want %d", len(l.clients), maxTracked)
	}
	l.take(next(), now.Add(signInWindow)) // every window ended
	if len(l.clients) != 1 {
		t.Fatalf("%d clients tracked after the window, want 1", len(l.clients))
	}
}

func TestSessionStoreFailures(t *testing.T) {
	for _, method := range []string{"create", "session", "append"} {
		f := newSessionFixture(t)
		_, secret := f.create(t, NewToken{Kind: Personal})
		f.rows.fail = method
		raw := secret.Reveal()
		if method == "append" {
			raw = "guess"
		}
		if _, _, err := f.sessions.SignIn(t.Context(), raw, client); !errors.Is(err, errStore) {
			t.Errorf("%s: SignIn() = %v", method, err)
		}
	}
	f := newSessionFixture(t)
	cookie, _, _ := f.signIn(t, NewToken{Kind: Personal})
	f.clock = now.Add(sessionSeenEvery)
	f.rows.fail = "touch"
	if _, err := f.sessions.Resume(t.Context(), cookie, client); !errors.Is(err, errStore) {
		t.Errorf("touch: Resume() = %v", err)
	}
	delete(f.perms, "admin")
	if _, err := f.sessions.Resume(t.Context(), cookie, client); err == nil || errors.Is(err, ErrNoSession) {
		t.Errorf("permissions: Resume() = %v", err)
	}
	f.store.fail = errStore
	if _, _, err := f.sessions.SignIn(t.Context(), newSecret(Personal).Reveal(), client); !errors.Is(err, errStore) {
		t.Errorf("tokens: SignIn() = %v", err)
	}
}
