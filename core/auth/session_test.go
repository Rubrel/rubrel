package auth

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/ratelimit"
)

// memorySessions is an in-memory SessionStore over the tokens of a fixture.
type memorySessions struct {
	tokens *memoryTokens
	rows   map[string]storedSession
	events []audit.Event
	// codes maps the hash of a sign-in code to its account.
	codes map[string]string
	// fail names the method that fails.
	fail string
	// factors are what the accounts have, by user.
	factors    map[string]Factors
	challenges map[string]*storedChallenge
}

type storedChallenge struct {
	Challenge
	attempts int
}

func (m *memorySessions) Factors(_ context.Context, userID string) (Factors, error) {
	return m.factors[userID], m.err("factors")
}

func (m *memorySessions) SaveChallenge(_ context.Context, c Challenge, _ time.Time) error {
	m.challenges[string(c.Hash)] = &storedChallenge{Challenge: c}
	return m.err("challenge")
}

func (m *memorySessions) TryChallenge(_ context.Context, h []byte, limit int, now time.Time) (Challenge, error) {
	c, ok := m.challenges[string(h)]
	if err := m.err("try"); err != nil {
		return Challenge{}, err
	}
	if !ok || c.attempts >= limit || !now.Before(c.ExpiresAt) {
		return Challenge{}, ErrNotFound
	}
	c.attempts++
	return c.Challenge, nil
}

func (m *memorySessions) CloseChallenge(_ context.Context, h []byte) error {
	if err := m.err("close"); err != nil {
		return err
	}
	if _, ok := m.challenges[string(h)]; !ok {
		return ErrNotFound
	}
	delete(m.challenges, string(h))
	return nil
}

type storedSession struct {
	id, tokenID               string
	lastSeen, expires, proven time.Time
	opened                    NewSession
}

var errStore = errors.New("store down")

func (m *memorySessions) err(method string) error {
	if m.fail == method {
		return errStore
	}
	return nil
}

func (m *memorySessions) CreateSession(_ context.Context, n NewSession, e audit.Event) error {
	if err := m.err("create"); err != nil {
		return err
	}
	m.rows[string(n.Hash)] = storedSession{id: fmt.Sprintf("s%d", len(m.rows)+1), tokenID: n.TokenID, lastSeen: n.CreatedAt,
		expires: n.ExpiresAt, proven: n.CreatedAt, opened: n}
	m.events = append(m.events, e)
	return nil
}

func (m *memorySessions) RedeemInvitation(ctx context.Context, code []byte, _ time.Time, t Token, h []byte, e audit.Event) error {
	if err := m.err("redeem"); err != nil {
		return err
	}
	owner, ok := m.codes[string(code)]
	if !ok {
		return ErrNotFound
	}
	delete(m.codes, string(code))
	t.OwnerID, e.Actor.ID = owner, owner
	_, err := m.tokens.CreateToken(ctx, t, h, e)
	return err
}

func (m *memorySessions) Reauthenticated(_ context.Context, id string, at time.Time, e audit.Event) error {
	for h, row := range m.rows {
		if row.id == id {
			row.proven = at
			m.rows[h] = row
		}
	}
	m.events = append(m.events, e)
	return m.err("reauth")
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
	if row.tokenID == "" { // a passkey or a password session
		c = Credential{Token: Token{OwnerID: row.opened.UserID}}
	}
	c.OwnerDisabled = m.tokens.disabled[c.OwnerID]
	return SessionRecord{ID: row.id, ReauthenticatedAt: row.proven, LastSeenAt: row.lastSeen, ExpiresAt: row.expires, Email: c.OwnerID + "@example.com", Name: c.OwnerID, Credential: c,
		Factors: m.factors[c.OwnerID], Proven: !row.opened.SecondFactorAt.IsZero(), OneFactor: row.opened.PasswordID+row.opened.IdentityID != ""}, nil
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
	f.rows = &memorySessions{tokens: f.store, rows: map[string]storedSession{}, factors: map[string]Factors{}, challenges: map[string]*storedChallenge{}}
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

// F-USR-01, ADR 0046, ADR 0052: a personal token opens a session that acts for its owner, keeps the
// token's restrictions, and, narrowed, cannot mint tokens.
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

// ADR 0052: a session opened with an unrestricted personal token acts as its user, so it creates
// tokens, none of which outlives the token it was opened with.
func TestFullAccessSessionCreatesBoundedTokens(t *testing.T) {
	f := newSessionFixture(t)
	_, session, token := f.signIn(t, NewToken{Kind: Personal})
	by := session.Principal
	if !by.FullAccess() {
		t.Fatal("an unrestricted token opens a full-access session")
	}
	if _, _, err := f.svc.CreateToken(t.Context(), by, NewToken{Kind: Personal, Name: "x", ExpiresAt: token.ExpiresAt}); err != nil {
		t.Fatalf("CreateToken() = %v", err)
	}
	for _, expires := range []time.Time{token.ExpiresAt.Add(time.Second), {}} {
		_, _, err := f.svc.CreateToken(t.Context(), by, NewToken{Kind: PublicRead, Name: "x", ExpiresAt: expires})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("CreateToken() expiring %v = %v, want ErrInvalid", expires, err)
		}
	}
	for _, r := range []Restrictions{{Collections: []string{"a"}}, {Actions: []capability.Action{capability.Read}},
		{Networks: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}} {
		_, narrowed, _ := f.signIn(t, NewToken{Kind: Personal, Restrictions: r})
		if narrowed.Principal.FullAccess() || narrowed.Principal.Unrestricted() {
			t.Errorf("%+v: a restricted token opens a full-access session", r)
		}
	}
	bearer, err := f.svc.Authenticate(t.Context(), f.mustSecret(t), client)
	if err != nil || bearer.FullAccess() {
		t.Fatalf("a bearer token has full access: %v", err)
	}
}

func (f *sessionFixture) mustSecret(t *testing.T) string {
	t.Helper()
	_, secret := f.create(t, NewToken{Kind: Personal})
	return secret.Reveal()
}

// F-USR-02, ADR 0052: signing in is a proof of identity for ten minutes; renewing it takes a
// full-access token of the same user, and failures are limited and audited.
func TestReauthentication(t *testing.T) {
	f := newSessionFixture(t)
	ctx := WithUserAgent(t.Context(), strings.Repeat("a", 500))
	_, secret := f.create(t, NewToken{Kind: Personal})
	_, narrow := f.create(t, NewToken{Kind: Personal, Restrictions: Restrictions{Collections: []string{"articles"}}})
	cookie, session, err := f.sessions.SignIn(ctx, secret.Reveal(), client)
	if err != nil || !f.sessions.Fresh(session) {
		t.Fatalf("SignIn() = %v", err)
	}
	if got := f.rows.rows[string(hash(cookie))].opened; len(got.UserAgent) != maxUserAgent || got.UserID != "admin" || got.Address != client {
		t.Fatalf("stored session = %+v", got)
	}
	f.clock = now.Add(ReauthWindow)
	if f.sessions.Fresh(session) {
		t.Fatal("a proof older than the window is still fresh")
	}
	for name, raw := range map[string]string{"garbage": "nope", "restricted": narrow.Reveal()} {
		if err := f.sessions.Reauthenticate(ctx, session, raw, client); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: Reauthenticate() = %v, want ErrInvalidToken", name, err)
		}
	}
	if e := f.rows.events[len(f.rows.events)-1]; e.Action != "session.reauthRefused" || e.Actor.ID != "admin" {
		t.Fatalf("event = %+v", e)
	}
	if err := f.sessions.Reauthenticate(ctx, session, secret.Reveal(), client); err != nil {
		t.Fatalf("Reauthenticate() = %v", err)
	}
	if again, err := f.sessions.Resume(ctx, cookie, client); err != nil || !f.sessions.Fresh(again) {
		t.Fatalf("Resume() = %+v, %v", again, err)
	}
	f.reauthenticationFailures(ctx, t, session, secret.Reveal())
}

// reauthenticationFailures: the context carries the session, store failures are reported and the
// attempts are limited.
func (f *sessionFixture) reauthenticationFailures(ctx context.Context, t *testing.T, session Session, raw string) {
	t.Helper()
	var err error
	ctx = WithSession(ctx, session)
	if got, ok := SessionFrom(ctx); !ok || got.ID != session.ID {
		t.Fatalf("SessionFrom() = %+v, %v", got, ok)
	}
	if p, ok := PrincipalFrom(ctx); !ok || p != session.Principal {
		t.Fatal("WithSession does not carry the principal")
	}
	f.rows.fail = "append"
	if err := f.sessions.Reauthenticate(ctx, session, "nope", client); !errors.Is(err, errStore) {
		t.Fatalf("Reauthenticate() on a failing store = %v", err)
	}
	f.store.fail = errStore
	if err := f.sessions.Reauthenticate(ctx, session, raw, client); !errors.Is(err, errStore) {
		t.Fatalf("Reauthenticate() on a failing token store = %v", err)
	}
	f.store.fail = nil
	var limited RateLimitError
	for range signInAttempts + 1 {
		f.rows.fail = ""
		err = f.sessions.Reauthenticate(ctx, session, "nope", client)
	}
	if !errors.As(err, &limited) {
		t.Fatalf("Reauthenticate() past the limit = %v", err)
	}
}

// ADR 0052: a sign-in code works once and is exchanged for a personal token; anything else is refused,
// audited and rate limited.
func TestRedeemSignInCode(t *testing.T) {
	f := newSessionFixture(t)
	code, codeHash := NewInviteCode()
	f.rows.codes = map[string]string{string(codeHash): "admin"}
	ctx := t.Context()
	secret, err := f.sessions.Redeem(ctx, " "+code.Reveal()+"\n", client)
	if err != nil {
		t.Fatalf("Redeem() = %v", err)
	}
	p, err := f.svc.Authenticate(ctx, secret.Reveal(), client)
	if err != nil || p.UserID() != "admin" {
		t.Fatalf("Authenticate() = %v", err)
	}
	for _, raw := range []string{code.Reveal(), secret.Reveal(), ""} {
		if _, err := f.sessions.Redeem(ctx, raw, client); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("Redeem() = %v, want ErrInvalidToken", err)
		}
	}
	f.rows.fail = "append"
	if _, err := f.sessions.Redeem(ctx, "", client); !errors.Is(err, errStore) {
		t.Fatalf("Redeem() on a failing log = %v", err)
	}
	f.rows.fail = "redeem"
	if _, err := f.sessions.Redeem(ctx, code.Reveal(), client); !errors.Is(err, errStore) {
		t.Fatalf("Redeem() on a failing store = %v", err)
	}
	f.rows.fail = ""
	var limited RateLimitError
	for range signInAttempts + 1 {
		_, err = f.sessions.Redeem(ctx, "", client)
	}
	if !errors.As(err, &limited) {
		t.Fatalf("Redeem() past the limit = %v", err)
	}
}

// ADR 0052: a passkey session has no token: it is its user, with full access.
func TestPasskeySession(t *testing.T) {
	f := newSessionFixture(t)
	ctx := t.Context()
	cookie, session, err := f.sessions.OpenWithPasskey(ctx, "admin", "key", client)
	if err != nil || session.Principal.UserID() != "admin" || !session.Principal.FullAccess() {
		t.Fatalf("OpenWithPasskey() = %+v, %v", session, err)
	}
	if _, has := session.Principal.Token(); has {
		t.Error("a passkey session holds a token")
	}
	f.clock = now.Add(ReauthWindow)
	if f.sessions.Fresh(session) {
		t.Error("an old proof is fresh")
	}
	if err := f.sessions.Confirm(ctx, session, client); err != nil {
		t.Fatal(err)
	}
	if session, err = f.sessions.Resume(ctx, cookie, client); err != nil || !f.sessions.Fresh(session) {
		t.Fatalf("after Confirm() = %v", err)
	}
	var limited RateLimitError
	for range signInAttempts {
		if err := f.sessions.Attempt(ctx, client); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.sessions.Attempt(ctx, client); !errors.As(err, &limited) {
		t.Fatalf("Attempt() = %v", err)
	}
	f.sessions.Succeeded(ctx, client)
	if err := f.sessions.Attempt(ctx, client); err != nil {
		t.Errorf("after Succeeded() = %v", err)
	}
	if c := Cookie("v", 1); c.Name != CookieName || !c.Secure || !c.HttpOnly {
		t.Errorf("cookie = %v", c)
	}
	f.rows.fail = "create"
	if _, _, err := f.sessions.OpenWithPasskey(ctx, "admin", "key", client); !errors.Is(err, errStore) {
		t.Errorf("failing store = %v", err)
	}
}

// ADR 0083: instances that share a store share the sign-in limit: failures counted by one are counted by
// the other.
func TestSignInAttemptsAreCountedInASharedStore(t *testing.T) {
	f := newSessionFixture(t)
	store := ratelimit.NewMemory(func() time.Time { return f.clock })
	other := NewSessions(f.svc, f.rows)
	f.sessions.ShareLimits(store)
	other.ShareLimits(store)
	for range signInAttempts {
		if _, _, err := f.sessions.SignIn(t.Context(), "guess", client); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("SignIn() = %v", err)
		}
	}
	var limited RateLimitError
	if _, _, err := other.SignIn(t.Context(), "guess", client); !errors.As(err, &limited) {
		t.Fatalf("the other instance = %v, want the rate limit the first one used up", err)
	}
}
