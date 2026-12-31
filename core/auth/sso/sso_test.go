package sso_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/auth/sso"
	"github.com/rubrel/rubrel/core/auth/totp"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/ratelimit"
	"github.com/rubrel/rubrel/core/server"
)

const (
	origin = "https://cms.example.test"
	owner  = "owner@example.test"
	ada    = "ada@example.test"
)

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type app struct {
	t        *testing.T
	acme     *acme
	url      string
	db       *database.Pool
	store    *authpg.Store
	service  *sso.Service
	sessions *auth.Sessions
	ids      map[string]string
	tokens   map[string]string
}

type browser struct{ cookie, csrf string }

func newApp(t *testing.T, env map[string]string) *app {
	t.Helper()
	db := databasetest.Open(t)
	ctx := t.Context()
	ok(t, database.Migrate(ctx, db))
	store := authpg.NewStore(db)
	roles := permission.NewService(store)
	tokens := auth.NewService(store, roles)
	sessions := auth.NewSessions(tokens, store)
	sessions.OfferSecondFactor()
	a := &app{t: t, acme: newAcme(t), db: db, store: store, sessions: sessions, ids: map[string]string{}, tokens: map[string]string{}}
	a.service = a.connect(env, a.acme.url)
	srv := httptest.NewServer(server.Handler(server.Config{
		Authenticate: server.Authentication(tokens), Authorizer: server.Authorizer(), Sessions: sessions,
		Accounts: accountshttp.New(accounts.NewService(accounts.Config{
			Store: store, Roles: store, Permissions: roles, Tokens: tokens, Issued: store, Sessions: sessions,
		}), sessions, sso.Routes(a.service), totp.Routes(totp.New(store, sessions, nil, "x"))),
	}))
	t.Cleanup(srv.Close)
	a.url = srv.URL
	for email, role := range map[string]string{owner: "technical_admin", ada: "editor"} {
		id, err := store.CreateUser(ctx, email, email)
		ok(t, err)
		r, err := store.RoleByHandle(ctx, role)
		ok(t, err)
		ok(t, store.SetUserRoles(ctx, id, []int64{r.ID}, audit.New(ctx, audit.Actor{Kind: audit.User, ID: id}, "roles.assign", id)))
		set, err := roles.For(ctx, id)
		ok(t, err)
		_, secret, err := tokens.CreateToken(ctx, auth.UserPrincipal(id, set), auth.NewToken{Kind: auth.Personal, Name: "first", ExpiresAt: time.Now().Add(time.Hour)})
		ok(t, err)
		a.ids[email], a.tokens[email] = id, secret.Reveal()
	}
	a.exec(`UPDATE roles SET second_factor = false`)
	return a
}

// connect makes a service that reaches a provider on this machine, as an operator would allow it.
func (a *app) connect(env map[string]string, issuer string) *sso.Service {
	a.t.Helper()
	set := map[string]string{sso.IssuerEnv: issuer, sso.ClientIDEnv: "rubrel", sso.ClientKeyEnv: "a-fake-secret", sso.NameEnv: "Acme"}
	maps.Copy(set, env)
	config, err := sso.FromEnv(func(name string) string { return set[name] }, origin)
	ok(a.t, err)
	u, err := url.Parse(issuer)
	ok(a.t, err)
	port, err := strconv.Atoi(u.Port())
	ok(a.t, err)
	policy := outbound.Policy{Ports: []int{port}, Networks: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}}
	return sso.New(config, outbound.New(outbound.SignIn(policy, true)), a.store, a.sessions)
}

func (a *app) exec(query string, args ...any) {
	a.t.Helper()
	_, err := a.db.Exec(context.Background(), query, args...)
	ok(a.t, err)
}

func (a *app) count(query string, args ...any) (n int) {
	a.t.Helper()
	ok(a.t, a.db.QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func (a *app) refused(reason string) int {
	a.t.Helper()
	return a.count(`SELECT count(*) FROM audit_log WHERE action = 'session.ssoRefused' AND detail->>'reason' = $1`, reason)
}

func (a *app) roles(id string) (handles string) {
	a.t.Helper()
	ok(a.t, a.db.QueryRow(context.Background(), `SELECT coalesce(string_agg(r.handle, ',' ORDER BY r.handle), '')
		FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = $1`, id).Scan(&handles))
	return handles
}

type answer struct {
	status int
	body   map[string]any
	cookie string
}

func (a *app) do(b browser, method, path string, body any, want int) answer {
	a.t.Helper()
	raw, err := json.Marshal(body)
	ok(a.t, err)
	req, err := http.NewRequestWithContext(context.Background(), method, a.url+"/api/v1"+path, bytes.NewReader(raw))
	ok(a.t, err)
	req.Header.Set("Content-Type", "application/json")
	if b.cookie != "" {
		req.Header.Set("Cookie", b.cookie)
		req.Header.Set("X-CSRF-Token", b.csrf)
	}
	res, err := http.DefaultClient.Do(req)
	ok(a.t, err)
	defer func() { _ = res.Body.Close() }()
	content, err := io.ReadAll(res.Body)
	ok(a.t, err)
	out := answer{status: res.StatusCode}
	_ = json.Unmarshal(content, &out.body)
	for _, c := range res.Cookies() {
		if c.MaxAge > 0 {
			out.cookie = c.Name + "=" + c.Value
		}
	}
	if out.status != want {
		a.t.Fatalf("%s %s = %d %v, want %d", method, path, out.status, out.body, want)
	}
	return out
}

func (a *app) opened(from answer) browser {
	a.t.Helper()
	if from.cookie == "" {
		a.t.Fatalf("no session: %+v", from)
	}
	b := browser{cookie: from.cookie}
	b.csrf = a.do(b, "GET", "/session", nil, 200).body["csrf_token"].(string)
	return b
}

func (a *app) withToken(email string) browser {
	return a.opened(a.do(browser{}, "POST", "/session", map[string]string{"token": a.tokens[email]}, 200))
}

// visit goes to the provider and comes back with an answer.
func (a *app) visit(b browser, prefix string) map[string]string {
	a.t.Helper()
	left := a.do(b, "POST", prefix+"/sso/start", struct{}{}, 200).body
	return map[string]string{"state": a.acme.visit(left["url"].(string)), "handle": left["handle"].(string), "code": code}
}

func (a *app) signIn(want int) answer {
	a.t.Helper()
	return a.do(browser{}, "POST", "/auth/sso", a.visit(browser{}, "/auth"), want)
}

func (a *app) link(email string) {
	a.t.Helper()
	b := a.withToken(email)
	a.do(b, "POST", "/admin/sso", a.visit(b, "/admin"), 204)
}

// F-USR-02, ADR 0097: a person links their account once, then signs in at the provider; the session is one
// factor and says how it was opened, and ends with the link.
func TestLinkThenSignIn(t *testing.T) {
	a := newApp(t, nil)
	if a.do(browser{}, "POST", "/auth/methods", struct{}{}, 200).body["sso"] != "Acme" {
		t.Fatal("the provider is not offered")
	}
	a.link(ada)
	a.acme.set(func() { a.acme.claims["email"] = "changed@acme.test" })
	in := a.opened(a.signIn(204))
	if me := a.do(in, "GET", "/session", nil, 200).body["user"].(map[string]any); me["id"] != a.ids[ada] || me["email"] != ada {
		t.Fatalf("user = %v", me)
	}
	if s := a.do(in, "GET", "/admin/users/me/sessions", nil, 200).body["sessions"].([]any); s[0].(map[string]any)["method"] != "sso" {
		t.Fatalf("sessions = %v", s)
	}
	links := a.do(in, "GET", "/admin/users/me/identities", nil, 200).body["identities"].([]any)
	link := links[0].(map[string]any)
	if len(links) != 1 || link["email"] != "changed@acme.test" || link["issuer"] != a.acme.url || link["last_used_at"] == nil {
		t.Fatalf("identities = %v", links)
	}
	path := "/admin/users/me/identities/"
	a.do(in, "DELETE", path+a.ids[ada], nil, 404)
	a.do(in, "DELETE", path+link["id"].(string), nil, 204)
	a.do(in, "GET", "/admin/me", nil, 401)
	a.signIn(403)
	// Once it is gone, the log still says which account of the provider it was.
	if a.count(`SELECT count(*) FROM audit_log l JOIN audit_log u ON u.action = 'accounts.ssoUnlink' AND u.detail->>'identity' = l.detail->>'identity'
		WHERE l.action = 'accounts.ssoLink' AND l.detail->>'issuer' = $1 AND l.detail->>'subject' = $2 AND l.detail->>'identity' = $3`, a.acme.url, "ada-at-acme", link["id"]) != 1 {
		t.Error("the log does not name the link")
	}
	for _, action := range []string{"accounts.ssoLink", "accounts.ssoUnlink", "session.ssoRefused"} {
		if a.count(`SELECT count(*) FROM audit_log WHERE action = $1`, action) == 0 {
			t.Errorf("no %s line", action)
		}
	}
	if a.count(`SELECT count(*) FROM audit_log WHERE action = 'session.signIn' AND detail->>'method' = 'sso'`) != 1 {
		t.Error("the log does not say how the session was opened")
	}
}

// ADR 0097: whoever the provider vouches for enters only if linked by issuer and subject. An email says nothing.
func TestAnEmailLinksNothing(t *testing.T) {
	a := newApp(t, nil)
	a.acme.set(func() { a.acme.claims["email"] = ada })
	a.signIn(403)
	if a.refused("unknown") != 1 || a.count(`SELECT count(*) FROM identities`) != 0 {
		t.Fatal("an email was enough")
	}
	a.link(ada)
	b := a.withToken(owner)
	a.do(b, "POST", "/admin/sso", a.visit(b, "/admin"), 403) // Ada's account there
	a.acme.set(func() { a.acme.claims["sub"] = "someone-else" })
	a.signIn(403)
	b = a.withToken(ada)
	a.do(b, "POST", "/admin/sso", a.visit(b, "/admin"), 403) // she has one
	a.acme.set(func() { delete(a.acme.claims, "sub") })
	a.exec(`UPDATE users SET disabled_at = now() WHERE id = $1`, a.ids[ada])
	a.signIn(403)
	if a.refused("taken") != 2 || a.refused("disabled") != 1 {
		t.Errorf("%d taken, %d disabled", a.refused("taken"), a.refused("disabled"))
	}
}

// ADR 0097: a token that is not for this request, this client, this moment or from this provider is refused, and
// all refusals read the same.
func TestTokensThatAreRefused(t *testing.T) {
	a := newApp(t, nil)
	a.link(ada)
	now := time.Now().Unix()
	said := map[string]bool{}
	try := func(name string, change func()) {
		t.Helper()
		a.acme.set(change)
		a.sessions.ShareLimits(ratelimit.NewMemory(time.Now)) // each on its own
		got := a.signIn(403)
		if got.cookie != "" {
			t.Errorf("%s: a cookie", name)
		}
		said[got.body["detail"].(string)] = true
		a.acme.set(func() { a.acme.claims, a.acme.sign, a.acme.answer = map[string]any{}, nil, nil })
	}
	for name, claims := range map[string]map[string]any{
		"another issuer":            {"iss": "https://evil.example.test"},
		"another client":            {"aud": "other"},
		"several clients":           {"aud": []string{"rubrel", "other"}},
		"asked by another client":   {"azp": "other"},
		"expired":                   {"exp": now - 60},
		"not yet valid":             {"nbf": now + 3600},
		"another nonce":             {"nonce": "x"},
		"no nonce":                  {"nonce": nil},
		"nobody":                    {"sub": ""},
		"a subject without end":     {"sub": strings.Repeat("x", 300)},
		"a subject that is no text": {"sub": 7},
	} {
		try(name, func() { a.acme.claims = claims })
	}
	try("not signed", func() { a.acme.sign = unsigned })
	try("signed with the public key", func() { a.acme.sign = a.acme.withPublicKey })
	try("signed with another key", func() { a.acme.sign = a.acme.withAnotherKey })
	try("no identity token", func() {
		a.acme.answer = func(w http.ResponseWriter) bool {
			_, _ = io.WriteString(w, `{"access_token":"x","token_type":"Bearer"}`)
			return true
		}
	})
	if len(said) != 1 {
		t.Errorf("refusals = %v", said)
	}
	// The exceptions of the specification that are accepted.
	a.acme.set(func() { a.acme.claims = map[string]any{"aud": []string{"rubrel", "other"}, "azp": "rubrel"} })
	a.opened(a.signIn(204))
}

// ADR 0097: an answer serves once, for what was asked, in the browser that asked.
func TestAnAnswerServesItsRequestAlone(t *testing.T) {
	a := newApp(t, nil)
	a.link(ada)
	back := a.visit(browser{}, "/auth")
	other := a.visit(browser{}, "/auth")
	send := func(state, handle, code string, want int) {
		t.Helper()
		a.do(browser{}, "POST", "/auth/sso", map[string]string{"state": state, "handle": handle, "code": code}, want)
	}
	send(back["state"], other["handle"], code, 403) // someone made this browser open their answer
	send(back["state"], "", code, 403)
	send(other["state"], other["handle"], "a-stolen-code", 403)
	send(other["state"], other["handle"], code, 403) // used by the attempt before
	b := a.withToken(ada)
	a.do(b, "POST", "/admin/sso", a.visit(browser{}, "/auth"), 403) // a sign-in does not link
	linking := a.visit(b, "/admin")
	a.do(browser{}, "POST", "/auth/sso", linking, 403) // a link does not sign in
	a.do(a.withToken(owner), "POST", "/admin/sso", linking, 403)
	late := a.visit(browser{}, "/auth")
	a.exec(`UPDATE sso_requests SET expires_at = now() - interval '1 minute'`)
	send(late["state"], late["handle"], code, 403)
	a.visit(browser{}, "/auth")
	if a.count(`SELECT count(*) FROM sso_requests`) != 1 {
		t.Error("expired requests are kept")
	}
	a.exec(`UPDATE sessions SET reauthenticated_at = now() - interval '11 minutes'`)
	a.do(b, "POST", "/admin/sso/start", struct{}{}, 403)
}

// ADR 0096, ADR 0097: what the provider says is one factor.
func TestSingleSignOnIsOneFactor(t *testing.T) {
	a := newApp(t, nil)
	a.link(ada)
	plain := a.opened(a.signIn(204))
	recovery, hash := auth.NewInviteCode()
	a.exec(`INSERT INTO totp_factors (user_id, secret, confirmed_at) VALUES ($1, 'sealed', now())`, a.ids[ada])
	a.exec(`INSERT INTO recovery_codes (user_id, hash) VALUES ($1, $2)`, a.ids[ada], hash)
	a.do(plain, "GET", "/admin/me", nil, 401) // opened before the app was there
	asked := a.signIn(200)
	if asked.body["challenge"] == nil || asked.cookie != "" || len(asked.body) != 1 {
		t.Fatalf("sign in = %+v", asked)
	}
	in := a.opened(a.do(browser{}, "POST", "/auth/second-factor", map[string]any{"challenge": asked.body["challenge"], "code": recovery.Reveal()}, 204))
	// Not a session of a passkey, which would need no second factor.
	if s := a.do(in, "GET", "/admin/users/me/sessions", nil, 200).body["sessions"].([]any); s[0].(map[string]any)["method"] != "sso" {
		t.Fatalf("sessions = %v", s)
	}
	a.exec(`DELETE FROM totp_factors`)
	a.exec(`UPDATE roles SET second_factor = true`)
	in = a.opened(a.signIn(204))
	if a.do(in, "GET", "/session", nil, 200).body["second_factor_due"] != true {
		t.Error("the session is not limited to adding a factor")
	}
}

// ADR 0097: the provider says when the person proved who they are; a sensitive action counts from then.
func TestAnOldProofIsNotFresh(t *testing.T) {
	a := newApp(t, nil)
	a.link(ada)
	for at, want := range map[time.Duration]int{-time.Hour: 403, -time.Minute: 200, time.Hour: 200} {
		a.acme.set(func() { a.acme.claims["auth_time"] = time.Now().Add(at).Unix() })
		a.do(a.opened(a.signIn(204)), "POST", "/admin/sso/start", struct{}{}, want)
	}
}

var mapped = map[string]string{sso.RolesClaimEnv: "groups", sso.RolesEnv: "writers=editor; chiefs=technical_admin; robots=ai_agent; ghosts=no_such_role"}

// ADR 0097: the claim decides the roles it is mapped to at each sign-in, and no other.
func TestRolesFollowTheClaim(t *testing.T) {
	a := newApp(t, mapped)
	a.link(ada)
	a.exec(`INSERT INTO roles (handle, name) VALUES ('local', 'Local')`)
	a.exec(`INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE handle = 'local'`, a.ids[ada])
	for _, step := range []struct {
		groups any
		roles  string
		lines  int
	}{
		{[]string{"writers"}, "editor,local", 0},
		{[]string{"writers", "robots", "ghosts", "strangers"}, "editor,local", 0}, // people hold no role of agents
		{[]string{"chiefs"}, "local,technical_admin", 1},
		{nil, "local", 2},
		{"writers", "editor,local", 3},
	} {
		a.acme.set(func() { a.acme.claims["groups"] = step.groups })
		a.opened(a.signIn(204))
		if got := a.roles(a.ids[ada]); got != step.roles {
			t.Errorf("%v gives %s, want %s", step.groups, got, step.roles)
		}
		if n := a.count(`SELECT count(*) FROM audit_log WHERE action = 'roles.ssoAssign'`); n != step.lines {
			t.Errorf("%v: %d lines, want %d", step.groups, n, step.lines)
		}
	}
	// A role that asks for a second factor does so for the very sign-in that gives it.
	a.exec(`UPDATE roles SET second_factor = true WHERE handle = 'technical_admin'`)
	a.acme.set(func() { a.acme.claims["groups"] = "chiefs" })
	if a.do(a.opened(a.signIn(204)), "GET", "/session", nil, 200).body["second_factor_due"] != true {
		t.Error("the new role asks for nothing")
	}
}

// ADR 0097: a mistake at the provider does not leave the site without an administrator.
func TestTheLastAdministratorKeepsTheirRole(t *testing.T) {
	a := newApp(t, mapped)
	a.link(owner)
	a.opened(a.signIn(204))
	if got := a.roles(a.ids[owner]); got != "technical_admin" {
		t.Fatalf("roles = %s", got)
	}
}

// ADR 0097: accounts are made only where the operator says so, for a verified email no account has, with a role.
func TestAccountsAreCreated(t *testing.T) {
	a := newApp(t, map[string]string{sso.CreateEnv: "true", sso.RolesClaimEnv: "groups", sso.RolesEnv: "writers=editor; robots=ai_agent"})
	refuse := func(reason string, claims map[string]any) {
		t.Helper()
		a.acme.set(func() { a.acme.claims = claims })
		before := a.refused(reason)
		a.signIn(403)
		if a.refused(reason) != before+1 || a.count(`SELECT count(*) FROM users`) != 2 {
			t.Errorf("%v was not refused for its %s", claims, reason)
		}
	}
	refuse("role", nil)
	refuse("role", map[string]any{"groups": "robots"})
	refuse("email", map[string]any{"groups": "writers", "email_verified": false})
	refuse("email", map[string]any{"groups": "writers", "email_verified": nil})
	refuse("email", map[string]any{"groups": "writers", "email": "nobody"})
	refuse("email-taken", map[string]any{"groups": "writers", "email": "ADA@example.test"})
	if a.count(`SELECT count(*) FROM identities`) != 0 {
		t.Fatal("an account was linked by its email")
	}

	a.acme.set(func() {
		a.acme.claims = map[string]any{"groups": "writers", "name": strings.Repeat("n", 200), "email_verified": "true"}
	})
	in := a.opened(a.signIn(204))
	user := a.do(in, "GET", "/session", nil, 200).body["user"].(map[string]any)
	if user["email"] != "ada@acme.test" || user["name"] != "ada" || a.roles(user["id"].(string)) != "editor" {
		t.Fatalf("user = %v", user)
	}
	a.opened(a.signIn(204)) // the same account
	if a.count(`SELECT count(*) FROM users`) != 3 || a.count(`SELECT count(*) FROM audit_log WHERE action = 'accounts.ssoCreate' AND actor_id = $1 AND detail->'roles' = '["editor"]' AND detail ? 'subject'`, user["id"]) != 1 {
		t.Error("one account was not made once")
	}
}

// ADR 0097: a provider that is down closes its own way in, is not asked at each click, and comes back.
func TestAProviderThatIsDown(t *testing.T) {
	a := newApp(t, nil)
	clock := time.Now()
	a.service.SetClock(func() time.Time { return clock })
	a.acme.set(func() { a.acme.down = true })
	for range 3 {
		got := a.do(browser{}, "POST", "/auth/sso/start", struct{}{}, 500)
		if !strings.Contains(got.body["detail"].(string), "does not answer") {
			t.Fatalf("detail = %v", got.body)
		}
	}
	const about = "/.well-known/openid-configuration"
	if a.acme.hits[about] != 1 {
		t.Errorf("asked %d times", a.acme.hits[about])
	}
	a.withToken(ada)
	a.acme.set(func() { a.acme.down = false })
	clock = clock.Add(11 * time.Second)
	a.link(ada)
	// Down again a day later: what it said still serves, and the exchange says it does not answer.
	a.acme.set(func() { a.acme.down = true })
	clock = clock.Add(25 * time.Hour)
	back := a.visit(browser{}, "/auth")
	a.do(browser{}, "POST", "/auth/sso", back, 403)
	a.acme.set(func() {
		a.acme.down = false
		a.acme.answer = func(http.ResponseWriter) bool { panic(http.ErrAbortHandler) }
	})
	back = a.visit(browser{}, "/auth")
	a.do(browser{}, "POST", "/auth/sso", back, 500)
}

// ADR 0097: what the provider says of itself is checked before anyone is sent there.
func TestDescriptionsThatAreRefused(t *testing.T) {
	a := newApp(t, nil)
	for name, wrong := range map[string]map[string]any{
		"a script for address": {"authorization_endpoint": "javascript:alert(1)"},
		"an address in clear":  {"authorization_endpoint": "http://id.example.test/authorize"},
		"another issuer":       {"issuer": "https://evil.example.test"},
		"methods of no form":   {"token_endpoint_auth_methods_supported": 7},
	} {
		a.acme.set(func() { a.acme.description = wrong })
		if d, err := a.connect(nil, a.acme.url).Depart(t.Context()); err == nil {
			t.Errorf("%s = %+v", name, d)
		}
	}
	// A client that identifies itself in the body, where the provider takes nothing else.
	a.acme.set(func() {
		a.acme.description = map[string]any{"token_endpoint_auth_methods_supported": []string{"client_secret_post"}}
	})
	a.link(ada)
}

// ADR 0077: the provider is reached through the guard: an operator who has not allowed its address reaches
// nothing.
func TestTheGuardIsNotBypassed(t *testing.T) {
	a := newApp(t, nil)
	config, err := sso.FromEnv(func(name string) string {
		return map[string]string{sso.IssuerEnv: a.acme.url, sso.ClientIDEnv: "rubrel"}[name]
	}, origin)
	ok(t, err)
	strict := sso.New(config, outbound.New(outbound.SignIn(outbound.Policy{}, true)), a.store, a.sessions)
	if _, err := strict.Depart(t.Context()); !errors.Is(err, outbound.ErrPolicy) || len(a.acme.hits) != 0 {
		t.Fatalf("Depart() = %v, %v", err, a.acme.hits)
	}
}

func TestSignInsAreLimited(t *testing.T) {
	a := newApp(t, nil)
	from := netip.MustParseAddr("198.51.100.7")
	var limited auth.RateLimitError
	for range 10 {
		if _, _, err := a.service.SignIn(t.Context(), sso.Return{State: "in.x"}, from); !errors.Is(err, sso.ErrRefused) {
			t.Fatal(err)
		}
	}
	if _, _, err := a.service.SignIn(t.Context(), sso.Return{State: "in.x"}, from); !errors.As(err, &limited) {
		t.Fatalf("one too many = %v", err)
	}
}

func TestMalformedBodiesAndNoProvider(t *testing.T) {
	a := newApp(t, nil)
	a.do(browser{}, "POST", "/auth/sso", "text", 400)
	a.do(a.withToken(ada), "POST", "/admin/sso", "text", 400)
	none := sso.Routes(nil)
	if name, err := none.Methods["sso"](t.Context()); name != "" || err != nil || len(none.Public)+len(none.SignedIn) != 0 {
		t.Fatalf("without a provider = %+v", none)
	}
}

// A store that does not answer is a failure, never a refusal or a way in.
func TestStoreFailures(t *testing.T) {
	a := newApp(t, mapped)
	a.link(ada)
	d, err := a.service.Depart(t.Context())
	ok(t, err)
	back := sso.Return{State: a.acme.visit(d.URL), Handle: d.Handle, Code: code}
	from := netip.MustParseAddr("198.51.100.8")
	broken := func(name, breakIt, repair string) {
		t.Helper()
		a.exec(breakIt)
		d, err := a.service.Depart(t.Context())
		ok(t, err)
		_, _, err = a.service.SignIn(t.Context(), sso.Return{State: a.acme.visit(d.URL), Handle: d.Handle, Code: code}, from)
		if err == nil || errors.Is(err, sso.ErrRefused) || errors.Is(err, sso.ErrUnknown) {
			t.Errorf("%s = %v", name, err)
		}
		a.exec(repair)
	}
	broken("identities", `ALTER TABLE identities RENAME TO gone`, `ALTER TABLE gone RENAME TO identities`)
	broken("roles", `ALTER TABLE user_roles RENAME TO gone`, `ALTER TABLE gone RENAME TO user_roles`)
	a.db.Close()
	if _, err := a.service.Depart(t.Context()); err == nil {
		t.Error("Depart() on a closed pool")
	}
	if _, _, err := a.service.SignIn(t.Context(), back, from); err == nil {
		t.Error("SignIn() on a closed pool")
	}
}
