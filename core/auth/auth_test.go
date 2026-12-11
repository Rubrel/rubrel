package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// memoryTokens is an in-memory TokenStore keyed by hash, as the database is.
type memoryTokens struct {
	byHash   map[string]Credential
	events   []audit.Event
	seen     map[netip.Addr]bool
	disabled map[string]bool
	// tamper replaces the hash of every credential returned, to simulate a store matching loosely.
	tamper bool
	fail   error
}

func newMemoryTokens() *memoryTokens {
	return &memoryTokens{byHash: map[string]Credential{}, seen: map[netip.Addr]bool{}, disabled: map[string]bool{}}
}

func (m *memoryTokens) CreateToken(_ context.Context, t Token, h []byte, e audit.Event) (Token, error) {
	if m.fail != nil {
		return Token{}, m.fail
	}
	t.ID = fmt.Sprintf("t%d", len(m.byHash)+1)
	m.byHash[string(h)] = Credential{Token: t, Hash: h}
	e.Target = t.ID
	m.events = append(m.events, e)
	return t, nil
}

func (m *memoryTokens) CredentialByHash(_ context.Context, h []byte) (Credential, error) {
	if m.fail != nil {
		return Credential{}, m.fail
	}
	c, ok := m.byHash[string(h)]
	if !ok {
		return Credential{}, ErrNotFound
	}
	if m.tamper {
		c.Hash = bytes.Repeat([]byte{1}, len(c.Hash))
	}
	c.OwnerDisabled = m.disabled[c.OwnerID]
	return c, nil
}

func (m *memoryTokens) find(id string) (string, Credential, bool) {
	for h, c := range m.byHash {
		if c.ID == id {
			return h, c, true
		}
	}
	return "", Credential{}, false
}

func (m *memoryTokens) Token(_ context.Context, id string) (Token, error) {
	_, c, ok := m.find(id)
	if !ok {
		return Token{}, ErrNotFound
	}
	return c.Token, nil
}

func (m *memoryTokens) Tokens(_ context.Context, owner string) ([]Token, error) {
	var out []Token
	for _, c := range m.byHash {
		if c.OwnerID == owner {
			out = append(out, c.Token)
		}
	}
	return out, nil
}

func (m *memoryTokens) RevokeToken(_ context.Context, id string, at time.Time, e audit.Event) error {
	h, c, _ := m.find(id)
	c.RevokedAt = at
	m.byHash[h] = c
	m.events = append(m.events, e)
	return nil
}

func (m *memoryTokens) UseToken(_ context.Context, _ string, _ time.Time, from netip.Addr, e audit.Event) error {
	if !m.seen[from] {
		m.seen[from] = true
		m.events = append(m.events, e)
	}
	return nil
}

// staticPermissions gives each user fixed roles.
type staticPermissions map[string][]permission.Role

func (s staticPermissions) For(ctx context.Context, userID string) (*permission.Set, error) {
	roles, err := s.RolesOf(ctx, userID)
	return permission.Compile(roles...), err
}

func (s staticPermissions) RolesOf(_ context.Context, userID string) ([]permission.Role, error) {
	if roles, ok := s[userID]; ok {
		return roles, nil
	}
	return nil, errUnknownUser
}

var errUnknownUser = errors.New("unknown user")

func perm(t *testing.T, s string) capability.Permission {
	t.Helper()
	p, err := capability.ParsePermission(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func role(t *testing.T, spec ...string) permission.Role {
	t.Helper()
	r := permission.Role{Handle: "r", Name: "R"}
	for _, s := range spec {
		r.Grants = append(r.Grants, permission.Grant{Permission: perm(t, s), Scope: permission.All})
	}
	return r
}

var now = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

type fixture struct {
	store *memoryTokens
	perms staticPermissions
	svc   *Service
	admin *Principal
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	admin := role(t, "entries:articles.read", "entries:articles.update", "entries:articles.publish",
		"entries:pages.read", "assets.read", "users.manage", "settings.manage", "agents.manage")
	// The agent role holds publish and users.manage, which validation forbids, to show that agent
	// tokens drop them anyway.
	agent := role(t, "entries:articles.read", "entries:articles.update", "entries:articles.publish", "users.manage")
	agent.ForAgents = true
	f := fixture{store: newMemoryTokens(), perms: staticPermissions{
		"admin": {admin},
		"agent": {agent},
		"bob":   {role(t, "entries:articles.read", "agents.manage")},
		"empty": nil,
	}}
	f.svc = NewService(f.store, f.perms)
	f.svc.now = func() time.Time { return now }
	f.admin = f.principal("admin")
	return f
}

func (f fixture) principal(userID string) *Principal {
	set, _ := f.perms.For(context.Background(), userID)
	return UserPrincipal(userID, set)
}

func (f fixture) create(t *testing.T, req NewToken) (Token, Secret) {
	t.Helper()
	if req.Name == "" {
		req.Name = "test"
	}
	if req.ExpiresAt.IsZero() && req.Kind != PublicRead {
		req.ExpiresAt = now.Add(24 * time.Hour)
	}
	tok, secret, err := f.svc.CreateToken(t.Context(), f.admin, req)
	if err != nil {
		t.Fatalf("CreateToken(%+v) = %v", req, err)
	}
	return tok, secret
}

var office = netip.MustParseAddr("192.0.2.10")

// ADR 0013: rbl_<kind>_<random>, 32 random bytes in base32, shown once, stored as a SHA-256 hash with a
// short display prefix.
func TestTokenFormatAndStorage(t *testing.T) {
	f := newFixture(t)
	tok, secret := f.create(t, NewToken{Kind: Personal})
	raw := secret.Reveal()
	if !strings.HasPrefix(raw, "rbl_pat_") || len(raw) != len("rbl_pat_")+52 {
		t.Fatalf("token %d characters, want rbl_pat_ and 52 base32 characters", len(raw))
	}
	if kind, ok := parseSecret(raw); !ok || kind != Personal {
		t.Fatalf("parseSecret() = %q, %v", kind, ok)
	}
	if tok.DisplayPrefix != raw[:12] || tok.OwnerID != "admin" {
		t.Fatalf("token = %+v", tok)
	}
	want := sha256.Sum256([]byte(raw))
	for h := range f.store.byHash {
		if h != string(want[:]) || strings.Contains(h, raw) {
			t.Fatal("the store holds something other than the SHA-256 of the token")
		}
	}
	if _, other := f.create(t, NewToken{Kind: Personal}); other.Reveal() == raw {
		t.Fatal("two tokens are equal")
	}
	if e := f.store.events[0]; e.Action != "tokens.create" || e.Target != tok.ID || e.Actor.ID != "admin" {
		t.Fatalf("audit event = %+v", e)
	}
}

func TestParseSecretRefusesMalformedTokens(t *testing.T) {
	raw := newSecret(Personal).Reveal()
	for _, bad := range []string{"", raw[:len(raw)-1], raw + "a", strings.Replace(raw, "pat", "xyz", 1),
		strings.Replace(raw, "rbl_", "rbx_", 1), "rbl_pat", raw[:len(raw)-1] + "1", strings.ToUpper(raw)} {
		if _, ok := parseSecret(bad); ok {
			t.Errorf("parseSecret(%q) accepted a malformed token", bad)
		}
	}
}

// A token never leaks through fmt, slog or JSON.
func TestSecretIsRedacted(t *testing.T) {
	s := newSecret(Personal)
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("created", "token", s)
	encoded, _ := json.Marshal(map[string]any{"token": s})
	outputs := []string{fmt.Sprint(s), fmt.Sprintf("%v %+v %#v %s %q %x %d", s, s, s, s, s, s, s), logs.String(), string(encoded)}
	for _, out := range outputs {
		if strings.Contains(out, s.Reveal()) || !strings.Contains(out, redacted) {
			t.Errorf("secret printed as %q", out)
		}
	}
}

// Revoked, expired, unknown, malformed, wrong-network and disabled-owner tokens are all refused with the
// same error; so is a stored hash that does not match in constant-time comparison.
func TestAuthenticateRefusals(t *testing.T) {
	f := newFixture(t)
	_, valid := f.create(t, NewToken{Kind: Personal})
	_, short := f.create(t, NewToken{Kind: Personal, ExpiresAt: now.Add(time.Hour)})
	_, fenced := f.create(t, NewToken{Kind: Personal, Restrictions: Restrictions{Networks: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}})
	revoked, revokedSecret := f.create(t, NewToken{Kind: Personal})
	if err := f.svc.RevokeToken(t.Context(), f.admin, revoked.ID); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := f.svc.Authenticate(ctx, valid.Reveal(), office); err != nil {
		t.Fatalf("valid token: %v", err)
	}
	if _, err := f.svc.Authenticate(ctx, fenced.Reveal(), office); err != nil {
		t.Fatalf("token from its network: %v", err)
	}

	cases := map[string]func() (string, netip.Addr){
		"malformed":        func() (string, netip.Addr) { return "not-a-token", office },
		"unknown":          func() (string, netip.Addr) { return newSecret(Personal).Reveal(), office },
		"revoked":          func() (string, netip.Addr) { return revokedSecret.Reveal(), office },
		"outside networks": func() (string, netip.Addr) { return fenced.Reveal(), netip.MustParseAddr("198.51.100.1") },
		"no address":       func() (string, netip.Addr) { return fenced.Reveal(), netip.Addr{} },
		"expired": func() (string, netip.Addr) {
			f.svc.now = func() time.Time { return now.Add(time.Hour) }
			return short.Reveal(), office
		},
		"disabled owner": func() (string, netip.Addr) { f.store.disabled["admin"] = true; return valid.Reveal(), office },
		"hash mismatch":  func() (string, netip.Addr) { f.store.tamper = true; return valid.Reveal(), office },
	}
	for name, setup := range cases {
		f.svc.now, f.store.tamper, f.store.disabled = func() time.Time { return now }, false, map[string]bool{}
		raw, from := setup()
		if p, err := f.svc.Authenticate(ctx, raw, from); !errors.Is(err, ErrInvalidToken) || p != nil {
			t.Errorf("%s: Authenticate() = %v, %v; want ErrInvalidToken", name, p, err)
		}
	}
}

// ADR 0013: the first use of a token from an address is audited, later uses are not.
func TestAuthenticateAuditsNewAddresses(t *testing.T) {
	f := newFixture(t)
	_, s := f.create(t, NewToken{Kind: Personal})
	ctx := audit.WithRequestID(t.Context(), "req-1")
	for range 2 {
		if _, err := f.svc.Authenticate(ctx, s.Reveal(), office); err != nil {
			t.Fatal(err)
		}
	}
	var seen []audit.Event
	for _, e := range f.store.events {
		if e.Action == "tokens.newAddress" {
			seen = append(seen, e)
		}
	}
	if len(seen) != 1 || seen[0].Address != office || seen[0].RequestID != "req-1" || seen[0].Actor.Kind != audit.Token {
		t.Fatalf("new address events = %+v, want one", seen)
	}
}

func TestAuthenticateReportsStoreFailures(t *testing.T) {
	f := newFixture(t)
	_, s := f.create(t, NewToken{Kind: Personal})
	delete(f.perms, "admin")
	if _, err := f.svc.Authenticate(t.Context(), s.Reveal(), office); err == nil || errors.Is(err, ErrInvalidToken) {
		t.Fatalf("Authenticate() with failing permissions = %v, want a store error", err)
	}
	f.store.fail = errors.New("down")
	if _, err := f.svc.Authenticate(t.Context(), s.Reveal(), office); err == nil || errors.Is(err, ErrInvalidToken) {
		t.Fatalf("Authenticate() with a failing store = %v, want a store error", err)
	}
}

// ADR 0013: a token's scope is its owner's permissions, narrowed by its restrictions and its kind,
// computed on every request.
func TestTokenScope(t *testing.T) {
	f := newFixture(t)
	cases := []struct {
		name  string
		req   NewToken
		perm  string
		allow bool
	}{
		{"owner permission", NewToken{Kind: Personal}, "entries:articles.publish", true},
		{"owner lacks it", NewToken{Kind: Personal}, "entries:articles.delete", false},
		{"collection restriction", NewToken{Kind: Personal, Restrictions: Restrictions{Collections: []string{"pages"}}}, "entries:articles.read", false},
		{"collection allowed", NewToken{Kind: Personal, Restrictions: Restrictions{Collections: []string{"pages"}}}, "entries:pages.read", true},
		{"collections do not restrict assets", NewToken{Kind: Personal, Restrictions: Restrictions{Collections: []string{"pages"}}}, "assets.read", true},
		{"action restriction", NewToken{Kind: Personal, Restrictions: Restrictions{Actions: []capability.Action{capability.Read}}}, "entries:articles.update", false},
		{"agent never publishes", NewToken{Kind: Agent, OwnerID: "agent"}, "entries:articles.publish", false},
		{"agent never manages users", NewToken{Kind: Agent, OwnerID: "agent"}, "users.manage", false},
		{"agent updates", NewToken{Kind: Agent, OwnerID: "agent"}, "entries:articles.update", true},
		{"public reads content", NewToken{Kind: PublicRead}, "entries:articles.read", true},
		{"public never writes", NewToken{Kind: PublicRead}, "entries:articles.update", false},
		{"public never reads settings", NewToken{Kind: PublicRead}, "settings.manage", false},
	}
	for _, c := range cases {
		_, s := f.create(t, c.req)
		p, err := f.svc.Authenticate(t.Context(), s.Reveal(), office)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		err = Authorizer().Authorize(WithPrincipal(t.Context(), p), perm(t, c.perm))
		if (err == nil) != c.allow || (err != nil && !errors.Is(err, ErrForbidden)) {
			t.Errorf("%s: Authorize(%s) = %v, want allowed=%v", c.name, c.perm, err, c.allow)
		}
		if p.Unrestricted() {
			t.Errorf("%s: a token is never unrestricted", c.name)
		}
	}

	// Removing a permission from the owner removes it from the token on the next request.
	_, s := f.create(t, NewToken{Kind: Personal})
	f.perms["admin"] = nil
	p, _ := f.svc.Authenticate(t.Context(), s.Reveal(), office)
	if p.Allows(perm(t, "entries:articles.read")) {
		t.Fatal("token kept a permission its owner lost")
	}
}

func TestPrincipal(t *testing.T) {
	f := newFixture(t)
	if err := Authorizer().Authorize(t.Context(), perm(t, "assets.read")); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("anonymous Authorize() = %v, want ErrUnauthenticated", err)
	}
	if _, ok := PrincipalFrom(WithPrincipal(t.Context(), nil)); ok {
		t.Fatal("a nil principal counts as authenticated")
	}
	user := UserPrincipal("admin", permission.Compile(permission.Role{Unrestricted: true}))
	if !user.Unrestricted() || user.UserID() != "admin" || user.PublishedOnly() || user.AuditActor() != (audit.Actor{Kind: audit.User, ID: "admin"}) {
		t.Fatalf("user principal = %+v", user)
	}
	if _, ok := user.Token(); ok {
		t.Fatal("a user principal has no token")
	}
	if user.FieldAccess("articles", "x") != permission.ReadWrite || len(user.RestrictedFields("articles")) != 0 {
		t.Fatal("field access of an unrestricted user")
	}
	_, s := f.create(t, NewToken{Kind: PublicRead})
	p, _ := f.svc.Authenticate(t.Context(), s.Reveal(), office)
	if tok, ok := p.Token(); !ok || tok.Kind != PublicRead || !p.PublishedOnly() {
		t.Fatalf("public token principal = %+v", p)
	}
	_, s = f.create(t, NewToken{Kind: Agent, OwnerID: "agent"})
	p, _ = f.svc.Authenticate(t.Context(), s.Reveal(), office)
	if p.AuditActor() != (audit.Actor{Kind: audit.Agent, ID: "agent"}) {
		t.Fatalf("agent token actor = %+v", p.AuditActor())
	}
}

// Who may create tokens, and which requests are valid (ADR 0013).
func TestCreateTokenRules(t *testing.T) {
	f := newFixture(t)
	bob := f.principal("bob")
	_, s := f.create(t, NewToken{Kind: Personal})
	viaToken, _ := f.svc.Authenticate(t.Context(), s.Reveal(), office)
	day := now.Add(24 * time.Hour)
	cases := []struct {
		name string
		by   *Principal
		req  NewToken
		want error
	}{
		{"no principal", nil, NewToken{Kind: Personal, Name: "x", ExpiresAt: day}, ErrForbidden},
		{"token mints token", viaToken, NewToken{Kind: Personal, Name: "x", ExpiresAt: day}, ErrForbidden},
		{"agent needs agents.manage", f.principal("agent"), NewToken{Kind: Agent, Name: "x", OwnerID: "agent", ExpiresAt: day}, ErrForbidden},
		{"agent token cannot borrow a user's permissions", f.admin, NewToken{Kind: Agent, Name: "x", OwnerID: "admin", ExpiresAt: day}, ErrForbidden},
		{"agent role wider than the creator", bob, NewToken{Kind: Agent, Name: "x", OwnerID: "agent", ExpiresAt: day}, ErrForbidden},
		{"agent account without role", f.admin, NewToken{Kind: Agent, Name: "x", OwnerID: "empty", ExpiresAt: day}, ErrInvalid},
		{"unknown agent account", f.admin, NewToken{Kind: Agent, Name: "x", OwnerID: "ghost", ExpiresAt: day}, errUnknownUser},
		{"public needs settings.manage", bob, NewToken{Kind: PublicRead, Name: "x"}, ErrForbidden},
		{"agent names its account", f.admin, NewToken{Kind: Agent, Name: "x", ExpiresAt: day}, ErrInvalid},
		{"unknown kind", f.admin, NewToken{Kind: "xyz", Name: "x", ExpiresAt: day}, ErrInvalid},
		{"no name", f.admin, NewToken{Kind: Personal, ExpiresAt: day}, ErrInvalid},
		{"long name", f.admin, NewToken{Kind: Personal, Name: strings.Repeat("x", 101), ExpiresAt: day}, ErrInvalid},
		{"no expiry", f.admin, NewToken{Kind: Personal, Name: "x"}, ErrInvalid},
		{"expired", f.admin, NewToken{Kind: Personal, Name: "x", ExpiresAt: now}, ErrInvalid},
		{"over a year", f.admin, NewToken{Kind: Agent, Name: "x", OwnerID: "agent", ExpiresAt: now.Add(366 * 24 * time.Hour)}, ErrInvalid},
		{"bad collection", f.admin, NewToken{Kind: Personal, Name: "x", ExpiresAt: day, Restrictions: Restrictions{Collections: []string{"Bad"}}}, ErrInvalid},
		{"bad action", f.admin, NewToken{Kind: Personal, Name: "x", ExpiresAt: day, Restrictions: Restrictions{Actions: []capability.Action{"write"}}}, ErrInvalid},
		{"agent may not delete", f.admin, NewToken{Kind: Agent, Name: "x", OwnerID: "agent", ExpiresAt: day, Restrictions: Restrictions{Actions: []capability.Action{capability.Delete}}}, ErrInvalid},
		{"public may not update", f.admin, NewToken{Kind: PublicRead, Name: "x", Restrictions: Restrictions{Actions: []capability.Action{capability.Update}}}, ErrInvalid},
		{"bad network", f.admin, NewToken{Kind: Personal, Name: "x", ExpiresAt: day, Restrictions: Restrictions{Networks: []netip.Prefix{{}}}}, ErrInvalid},
		{"personal by anyone", bob, NewToken{Kind: Personal, Name: "x", ExpiresAt: day, OwnerID: "admin"}, nil},
	}
	for _, c := range cases {
		tok, secret, err := f.svc.CreateToken(t.Context(), c.by, c.req)
		if (c.want == nil && err != nil) || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: CreateToken() = %v, want %v", c.name, err, c.want)
		}
		if c.want != nil && secret.Reveal() != "" {
			t.Errorf("%s: a refused request returned a secret", c.name)
		}
		if c.want == nil && tok.OwnerID != c.by.UserID() {
			t.Errorf("%s: personal token owned by %q, want its creator", c.name, tok.OwnerID)
		}
	}
	f.store.fail = errors.New("down")
	if _, _, err := f.svc.CreateToken(t.Context(), f.admin, NewToken{Kind: Personal, Name: "x", ExpiresAt: day}); err == nil {
		t.Fatal("CreateToken() with a failing store = nil")
	}
}

func TestRevokeAndListTokens(t *testing.T) {
	f := newFixture(t)
	tok, _ := f.create(t, NewToken{Kind: Personal})
	bob := f.principal("bob")
	if err := f.svc.RevokeToken(t.Context(), bob, tok.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("RevokeToken() by another user = %v, want ErrForbidden", err)
	}
	if err := f.svc.RevokeToken(t.Context(), nil, tok.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("anonymous RevokeToken() = %v, want ErrUnauthenticated", err)
	}
	if _, err := f.svc.Tokens(t.Context(), nil); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("anonymous Tokens() = %v, want ErrUnauthenticated", err)
	}
	if err := f.svc.RevokeToken(t.Context(), bob, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeToken() of a missing token = %v, want ErrNotFound", err)
	}
	if err := f.svc.RevokeToken(t.Context(), f.admin, tok.ID); err != nil {
		t.Fatal(err)
	}
	if e := f.store.events[len(f.store.events)-1]; e.Action != "tokens.revoke" || e.Target != tok.ID {
		t.Fatalf("audit event = %+v", e)
	}
	if all, err := f.svc.Tokens(t.Context(), f.admin); err != nil || len(all) != 1 || all[0].RevokedAt.IsZero() {
		t.Fatalf("Tokens() = %+v, %v", all, err)
	}
}
