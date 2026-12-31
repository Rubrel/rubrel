package totp_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // G505: the authenticator app of the tests
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/auth/totp"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

const fakeKey = "a-fake-key-for-tests-0123456789abcdef"

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// phone is an authenticator app, written apart from the code under test.
type phone struct {
	secret []byte
	used   string // the code that proved the app
}

func (p *phone) at(step int64) string {
	mac := hmac.New(sha1.New, p.secret)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	at := sum[19] & 15
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32([]byte{sum[at] & 0x7f, sum[at+1], sum[at+2], sum[at+3]})%1_000_000)
}

func now() int64 { return time.Now().Unix() / 30 }

// wrong is a code none of the steps around now has.
func (p *phone) wrong() string {
	for n := 0; ; n++ {
		code := fmt.Sprintf("%06d", n)
		taken := false
		for step := now() - 3; step <= now()+3; step++ {
			taken = taken || p.at(step) == code
		}
		if !taken {
			return code
		}
	}
}

type app struct {
	t     *testing.T
	url   string
	db    *database.Pool
	store *authpg.Store
	roles *permission.Service
	token string
	owner string
}

type browser struct{ cookie, csrf string }

// newApp serves the admin with the second factor on. key is the operator's, "" for a server without one.
func newApp(t *testing.T, key string, offered bool) *app {
	t.Helper()
	db := databasetest.Open(t)
	ctx := t.Context()
	ok(t, database.Migrate(ctx, db))
	store := authpg.NewStore(db)
	a := &app{t: t, db: db, store: store, roles: permission.NewService(store)}
	a.owner, a.token = a.person("owner@example.test", "technical_admin")
	a.serve(key, offered)
	return a
}

// serve starts a server on the database, as after a restart with this key.
func (a *app) serve(key string, offered bool) {
	a.t.Helper()
	tokens := auth.NewService(a.store, a.roles)
	sessions := auth.NewSessions(tokens, a.store)
	if offered {
		sessions.OfferSecondFactor()
	}
	var sealer *totp.Sealer
	if key != "" {
		var err error
		sealer, err = totp.NewSealer(key)
		ok(a.t, err)
	}
	service := accounts.NewService(accounts.Config{
		Store: a.store, Roles: a.store, Permissions: a.roles, Tokens: tokens, Issued: a.store, Sessions: sessions,
	})
	srv := httptest.NewServer(server.Handler(server.Config{
		Content:      content.NewService(postgres.NewRepository(a.db)),
		Authenticate: server.Authentication(tokens), Authorizer: server.Authorizer(), Sessions: sessions,
		Accounts: accountshttp.New(service, sessions, totp.Routes(totp.New(a.store, sessions, sealer, "cms.example.test"))),
	}))
	a.t.Cleanup(srv.Close)
	a.url = srv.URL
}

// person adds an account with a role and a personal token.
func (a *app) person(email, role string) (id, token string) {
	a.t.Helper()
	ctx := context.Background()
	id, err := a.store.CreateUser(ctx, email, email)
	ok(a.t, err)
	r, err := a.store.RoleByHandle(ctx, role)
	ok(a.t, err)
	ok(a.t, a.store.SetUserRoles(ctx, id, []int64{r.ID}, audit.New(ctx, audit.Actor{Kind: audit.User, ID: id}, "roles.assign", id)))
	set, err := a.roles.For(ctx, id)
	ok(a.t, err)
	_, secret, err := auth.NewService(a.store, a.roles).CreateToken(ctx, auth.UserPrincipal(id, set),
		auth.NewToken{Kind: auth.Personal, Name: "first", ExpiresAt: time.Now().Add(24 * time.Hour)})
	ok(a.t, err)
	return id, secret.Reveal()
}

func (a *app) do(b *browser, method, path, body string, want int) (map[string]any, []*http.Cookie) {
	a.t.Helper()
	req, err := http.NewRequestWithContext(a.t.Context(), method, a.url+"/api/v1"+path, strings.NewReader(body))
	ok(a.t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if b != nil {
		req.Header.Set("Cookie", b.cookie)
		req.Header.Set("X-CSRF-Token", b.csrf)
	}
	res, err := http.DefaultClient.Do(req)
	ok(a.t, err)
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	ok(a.t, err)
	if res.StatusCode != want {
		a.t.Fatalf("%s %s = %d %s, want %d", method, path, res.StatusCode, raw, want)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out, res.Cookies()
}

func (a *app) browser(cookies []*http.Cookie) *browser {
	a.t.Helper()
	if len(cookies) != 1 {
		a.t.Fatalf("cookies = %v", cookies)
	}
	b := &browser{cookie: cookies[0].Name + "=" + cookies[0].Value}
	view, _ := a.do(b, "GET", "/session", "", 200)
	b.csrf = view["csrf_token"].(string)
	return b
}

func (a *app) signIn(token string) *browser {
	a.t.Helper()
	_, cookies := a.do(nil, "POST", "/session", `{"token":"`+token+`"}`, 200)
	return a.browser(cookies)
}

// challenge signs in with a token and expects to be asked for more.
func (a *app) challenge(token string) string {
	a.t.Helper()
	body, cookies := a.do(nil, "POST", "/session", `{"token":"`+token+`"}`, 200)
	challenge, _ := body["challenge"].(string)
	if challenge == "" || len(cookies) != 0 || len(body) != 1 {
		a.t.Fatalf("sign in = %v, %v; want only a challenge", body, cookies)
	}
	return challenge
}

func answer(challenge, code string) string {
	return `{"challenge":"` + challenge + `","code":"` + code + `"}`
}

func (a *app) signInWithCode(token, code string) *browser {
	a.t.Helper()
	_, cookies := a.do(nil, "POST", "/auth/second-factor", answer(a.challenge(token), code), 204)
	return a.browser(cookies)
}

func codes(body map[string]any) (all []string) {
	for _, code := range body["recovery_codes"].([]any) {
		all = append(all, code.(string))
	}
	return all
}

// begin starts adding an app; the phone reads the QR code's address.
func (a *app) begin(b *browser) *phone {
	a.t.Helper()
	made, _ := a.do(b, "POST", "/admin/second-factor", "{}", 200)
	uri, err := url.Parse(made["uri"].(string))
	ok(a.t, err)
	q := uri.Query()
	if uri.Scheme != "otpauth" || uri.Host != "totp" || !strings.HasPrefix(uri.Path, "/cms.example.test:") || q.Get("secret") != made["secret"] ||
		q.Get("issuer") != "cms.example.test" || q.Get("digits") != "6" || q.Get("period") != "30" || q.Get("algorithm") != "SHA1" {
		a.t.Fatalf("uri = %s", uri)
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(q.Get("secret"))
	ok(a.t, err)
	return &phone{secret: secret}
}

// code is a code not used yet. The counter in the database goes back, rather than the test waiting for the
// next one.
func (a *app) code(p *phone) string {
	a.t.Helper()
	_, err := a.db.Exec(a.t.Context(), `UPDATE totp_factors SET last_step = 0`)
	ok(a.t, err)
	return p.at(now())
}

func (a *app) enrol(b *browser) (*phone, []string) {
	a.t.Helper()
	p := a.begin(b)
	p.used = p.at(now())
	made, _ := a.do(b, "POST", "/admin/second-factor/confirm", `{"code":"`+p.used+`"}`, 200)
	return p, codes(made)
}

func (a *app) count(query string, args ...any) (n int) {
	a.t.Helper()
	ok(a.t, a.db.QueryRow(a.t.Context(), query, args...).Scan(&n))
	return n
}

func (a *app) lines(action string) int {
	a.t.Helper()
	return a.count(`SELECT count(*) FROM audit_log WHERE action = $1`, action)
}

// F-USR-02, ADR 0096: an administrator without a second factor signs in to add one and nothing else; from
// then on their token opens nothing without a code.
func TestAnAdministratorEnrolsBeforeAnythingElse(t *testing.T) {
	a := newApp(t, fakeKey, true)
	other := a.signIn(a.token)
	owner := a.signIn(a.token)
	view, _ := a.do(owner, "GET", "/session", "", 200)
	if view["second_factor_due"] != true {
		t.Fatalf("session = %v", view)
	}
	for _, refused := range []string{
		"GET /collections", "GET /admin/users", "GET /admin/audit", "GET /admin/users/me/tokens", "POST /admin/tokens", "POST /admin/users",
		"DELETE /admin/users/me/second-factor", "PUT /admin/roles/technical_admin/second-factor", "GET /anything",
	} {
		method, path, _ := strings.Cut(refused, " ")
		a.do(owner, method, path, "", 403)
	}
	a.do(owner, "GET", "/admin/me", "", 200)
	state, _ := a.do(owner, "GET", "/admin/users/me/second-factor", "", 200)
	if state["since"] != nil || state["required"] != true || state["recovery_codes"] != 0.0 {
		t.Fatalf("second factor = %v", state)
	}

	p, recovery := a.enrol(owner)
	if len(recovery) != 10 || a.lines("accounts.secondFactorAdd") != 1 {
		t.Fatalf("%d codes, %d lines", len(recovery), a.lines("accounts.secondFactorAdd"))
	}
	a.do(owner, "GET", "/admin/users", "", 200)
	a.do(owner, "GET", "/collections", "", 200)
	state, _ = a.do(owner, "GET", "/admin/users/me/second-factor", "", 200)
	if state["since"] == nil || state["recovery_codes"] != 10.0 {
		t.Fatalf("second factor = %v", state)
	}
	a.do(other, "GET", "/session", "", 401) // opened before, without the factor

	a.do(a.signInWithCode(a.token, a.code(p)), "GET", "/admin/users", "", 200)
	a.do(owner, "DELETE", "/admin/users/me/second-factor", "", 422) // the role needs one
	// The API itself does not change: a token is its credential.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, a.url+"/api/v1/collections", nil)
	ok(t, err)
	req.Header.Set("Authorization", "Bearer "+a.token)
	res, err := http.DefaultClient.Do(req)
	ok(t, err)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("the API with a token = %d", res.StatusCode)
	}
}

// ADR 0096: a code works once, also when it is presented many times at the same moment.
func TestACodeWorksOnce(t *testing.T) {
	a := newApp(t, fakeKey, true)
	p, _ := a.enrol(a.signIn(a.token))
	// The code that proved the app is used already.
	a.do(nil, "POST", "/auth/second-factor", answer(a.challenge(a.token), p.used), 403)

	code := a.code(p)
	const together = 4
	var challenges []string
	for range together {
		challenges = append(challenges, a.challenge(a.token))
	}
	opened := make(chan int, together)
	var all sync.WaitGroup
	for _, challenge := range challenges {
		all.Go(func() {
			req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, a.url+"/api/v1/auth/second-factor", strings.NewReader(answer(challenge, code)))
			req.Header.Set("Content-Type", "application/json")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			_ = res.Body.Close()
			opened <- res.StatusCode
		})
	}
	all.Wait()
	close(opened)
	accepted := 0
	for status := range opened {
		if status == http.StatusNoContent {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("the code opened %d sessions, want 1", accepted)
	}
}

// ADR 0096: what is wrong is refused with the same words, and leaves a line.
func TestWrongCodes(t *testing.T) {
	a := newApp(t, fakeKey, true)
	owner := a.signIn(a.token)
	pending := a.begin(owner)
	a.do(owner, "POST", "/admin/second-factor/confirm", `{"code":"`+pending.wrong()+`"}`, 403)
	if a.lines("accounts.secondFactorRefused") != 1 {
		t.Fatal("no line for a refused enrolment")
	}
	p, _ := a.enrol(owner)
	words := map[any]bool{}
	for _, body := range []string{answer(a.challenge(a.token), p.wrong()), answer("made up", p.wrong()), answer(a.challenge(a.token), "rbi_made-up"), answer(a.challenge(a.token), "")} {
		refusal, cookies := a.do(nil, "POST", "/auth/second-factor", body, 403)
		if words[refusal["detail"]] = true; len(cookies) != 0 {
			t.Fatal("a refusal set a cookie")
		}
	}
	if len(words) != 1 || a.lines("session.secondFactorRefused") != 4 {
		t.Fatalf("words = %v, %d lines", words, a.lines("session.secondFactorRefused"))
	}
	for _, path := range []string{"/auth/second-factor", "/admin/second-factor/confirm", "/admin/reauth/code"} {
		a.do(owner, "POST", path, "nope", 400)
	}
}

// ADR 0096: a recovery code stands in for the app once; it is not a first factor as well.
func TestRecoveryCodesStandInForTheApp(t *testing.T) {
	a := newApp(t, fakeKey, true)
	owner := a.signIn(a.token)
	_, recovery := a.enrol(owner)
	a.do(nil, "POST", "/auth/invitation", `{"code":"`+recovery[0]+`"}`, 401)
	session := a.signInWithCode(a.token, recovery[0])
	a.do(nil, "POST", "/auth/second-factor", answer(a.challenge(a.token), recovery[0]), 403)
	if n := a.count(`SELECT count(*) FROM audit_log WHERE action = 'session.signIn' AND detail @> '{"second_factor":"recovery_code"}'`); n != 1 {
		t.Fatalf("%d lines for the recovery code", n)
	}
	fresh, _ := a.do(session, "POST", "/admin/recovery-codes", "{}", 200)
	if len(codes(fresh)) != 10 {
		t.Fatalf("new codes = %v", fresh)
	}
	a.do(nil, "POST", "/auth/second-factor", answer(a.challenge(a.token), recovery[1]), 403) // replaced
	a.signInWithCode(a.token, codes(fresh)[0])

	// A new app replaces the old one, which works until then; the codes stay.
	next := a.begin(session)
	made, _ := a.do(session, "POST", "/admin/second-factor/confirm", `{"code":"`+next.at(now())+`"}`, 200)
	if len(codes(made)) != 0 {
		t.Fatal("a new app replaced the codes")
	}
	a.signInWithCode(a.token, a.code(next))
}

// ADR 0052, ADR 0096: a sensitive action asks again: for a code, no longer for the token.
func TestReauthenticationAsksForACode(t *testing.T) {
	a := newApp(t, fakeKey, true)
	owner := a.signIn(a.token)
	p, recovery := a.enrol(owner)
	_, err := a.db.Exec(t.Context(), `UPDATE sessions SET reauthenticated_at = now() - interval '1 hour'`)
	ok(t, err)
	for _, path := range []string{"/admin/second-factor", "/admin/recovery-codes", "/admin/second-factor/confirm"} {
		a.do(owner, "POST", path, "{}", 403)
	}
	a.do(owner, "DELETE", "/admin/users/me/second-factor", "", 403)
	a.do(owner, "POST", "/admin/reauth", `{"token":"`+a.token+`"}`, 403)
	a.do(owner, "POST", "/admin/reauth/code", `{"code":"`+p.wrong()+`"}`, 403)
	a.do(owner, "POST", "/admin/reauth/code", `{"code":"`+a.code(p)+`"}`, 204)
	a.do(owner, "POST", "/admin/reauth/code", `{"code":"`+recovery[0]+`"}`, 204)
	a.do(owner, "POST", "/admin/recovery-codes", "{}", 200)
}

// ADR 0096: someone who lost their app gets back in through whoever may manage their account, and nobody
// else removes it. An editor is not asked for a factor, and may give theirs up.
func TestRemovingTheApp(t *testing.T) {
	a := newApp(t, fakeKey, true)
	owner := a.signIn(a.token)
	a.enrol(owner)
	id, token := a.person("ed@example.test", "editor")
	editor := a.signIn(token)
	a.do(editor, "GET", "/admin/users/"+a.owner+"/second-factor", "", 403)
	a.do(editor, "DELETE", "/admin/users/"+a.owner+"/second-factor", "", 403)
	a.do(editor, "POST", "/admin/recovery-codes", "{}", 422) // nothing they would stand in for
	a.do(editor, "DELETE", "/admin/users/me/second-factor", "", 404)
	a.enrol(editor)
	a.do(editor, "DELETE", "/admin/users/me/second-factor", "", 204)
	if n := a.count(`SELECT count(*) FROM recovery_codes WHERE user_id = $1`, id); n != 0 {
		t.Fatalf("%d codes stand in for nothing", n)
	}
	editor = a.signIn(token)
	a.enrol(editor)
	a.challenge(token)
	a.do(owner, "DELETE", "/admin/users/"+id+"/second-factor", "", 204)
	a.do(editor, "GET", "/session", "", 401)
	a.signIn(token)
	if a.lines("accounts.secondFactorRemove") != 3 { // one refused
		t.Fatalf("%d lines", a.lines("accounts.secondFactorRemove"))
	}
}

// ADR 0096: which roles need a second factor is a setting. Nobody lowers it for a role above their own.
func TestRequiringASecondFactorByRole(t *testing.T) {
	a := newApp(t, fakeKey, true)
	owner := a.signIn(a.token)
	a.enrol(owner)
	_, siteToken := a.person("site@example.test", "site_admin")
	_, editorToken := a.person("ed@example.test", "editor")
	site := a.signIn(siteToken)
	a.enrol(site)
	needs := func() map[string]any {
		body, _ := a.do(owner, "GET", "/admin/roles", "", 200)
		out := map[string]any{}
		for _, r := range body["roles"].([]any) {
			r := r.(map[string]any)
			out[r["handle"].(string)] = r["needs_second_factor"]
		}
		return out
	}
	if got := needs(); got["technical_admin"] != true || got["site_admin"] != true || got["editor"] != false || got["managing_editor"] != false {
		t.Fatalf("by default = %v", got)
	}

	editor := a.signIn(editorToken)
	a.do(editor, "PUT", "/admin/roles/editor/second-factor", `{"required":false}`, 403)
	a.do(site, "PUT", "/admin/roles/technical_admin/second-factor", `{"required":false}`, 403)
	a.do(owner, "PUT", "/admin/roles/nobody/second-factor", `{"required":true}`, 404)
	a.do(owner, "PUT", "/admin/roles/ai_agent/second-factor", `{"required":true}`, 422)
	a.do(owner, "PUT", "/admin/roles/editor/second-factor", `nope`, 400)

	a.do(owner, "PUT", "/admin/roles/editor/second-factor", `{"required":true}`, 204)
	a.do(editor, "GET", "/collections", "", 403) // from the next request on
	if view, _ := a.do(editor, "GET", "/session", "", 200); view["second_factor_due"] != true {
		t.Fatalf("session = %v", view)
	}
	a.do(owner, "PUT", "/admin/roles/editor/second-factor", `{"required":null}`, 204)
	a.do(editor, "GET", "/collections", "", 200)
	a.do(owner, "PUT", "/admin/roles/site_admin/second-factor", `{"required":false}`, 204)
	if got := needs(); got["site_admin"] != false || got["editor"] != false {
		t.Fatalf("after the choices = %v", got)
	}
	if n := a.count(`SELECT count(*) FROM audit_log WHERE action = 'roles.secondFactor' AND detail ? 'required'`); n != 3 {
		t.Fatalf("%d lines", n)
	}
}

// ADR 0096: without its key a server adds no app, and still does not let a token through where an app was
// added: a recovery code does.
func TestAServerWithoutTheKey(t *testing.T) {
	a := newApp(t, fakeKey, true)
	p, recovery := a.enrol(a.signIn(a.token))
	for _, key := range []string{"", fakeKey + "-changed"} {
		a.serve(key, key != "")
		a.do(nil, "POST", "/auth/second-factor", answer(a.challenge(a.token), a.code(p)), 403)
		session := a.signInWithCode(a.token, recovery[len(key)%2])
		if key == "" {
			a.do(session, "POST", "/admin/second-factor", "{}", 422)
		}
	}
	b := newApp(t, "", false)
	b.do(b.signIn(b.token), "GET", "/admin/users", "", 200) // nobody could comply
}

// ADR 0096: the secret is shown when the app is added, and is nowhere in clear after.
func TestTheSecretIsSealed(t *testing.T) {
	a := newApp(t, fakeKey, true)
	owner := a.signIn(a.token)
	p, _ := a.enrol(owner)
	var stored []byte
	ok(t, a.db.QueryRow(t.Context(), `SELECT secret FROM totp_factors`).Scan(&stored))
	if strings.Contains(string(stored), string(p.secret)) {
		t.Fatal("the secret is stored in clear")
	}
	state, _ := a.do(owner, "GET", "/admin/users/me/second-factor", "", 200)
	if len(state) != 3 {
		t.Fatalf("the state of a factor says %v", state)
	}
	text := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(p.secret)
	if n := a.count(`SELECT count(*) FROM audit_log WHERE detail::text LIKE '%' || $1 || '%'`, text); n != 0 {
		t.Fatal("the secret is in the log")
	}
}

var errStore = errors.New("store down")

// failing is the store with one method that fails, or finds the pending app replaced.
type failing struct {
	totp.Store
	method string
}

func (f failing) err(method string) error {
	if f.method == method {
		return errStore
	}
	return nil
}

func (f failing) App(ctx context.Context, id string, at time.Time) (totp.App, error) {
	a, err := f.Store.App(ctx, id, at)
	return a, errors.Join(err, f.err("app"))
}

func (f failing) SavePending(ctx context.Context, id string, sealed []byte, until time.Time) error {
	return errors.Join(f.Store.SavePending(ctx, id, sealed, until), f.err("pending"))
}

func (f failing) Confirm(ctx context.Context, id, session string, sealed []byte, step int64, codes [][]byte, e audit.Event) (bool, error) {
	if f.method == "replaced" {
		sealed = []byte("another")
	}
	if err := f.err("confirm"); err != nil {
		return false, err
	}
	return f.Store.Confirm(ctx, id, session, sealed, step, codes, e)
}

func (f failing) UseStep(ctx context.Context, id string, step int64) (bool, error) {
	used, err := f.Store.UseStep(ctx, id, step)
	return used, errors.Join(err, f.err("step"))
}

func (f failing) UseRecoveryCode(ctx context.Context, id string, hash []byte) (bool, error) {
	used, err := f.Store.UseRecoveryCode(ctx, id, hash)
	return used, errors.Join(err, f.err("recovery"))
}

func (f failing) Factors(ctx context.Context, id string) (auth.Factors, error) {
	factors, err := f.Store.Factors(ctx, id)
	return factors, errors.Join(err, f.err("factors"))
}

// A failing store is reported, never taken for a refusal or a success.
func TestStoreFailures(t *testing.T) {
	a := newApp(t, fakeKey, true)
	ctx := t.Context()
	sealer, err := totp.NewSealer(fakeKey)
	ok(t, err)
	from := netip.MustParseAddr("192.0.2.1")
	by := auth.Session{Principal: auth.UserPrincipal(a.owner, &permission.Set{}), ReauthenticatedAt: time.Now()}
	service := func(method string) *totp.Service {
		// Sessions of its own for each call: the wrong codes of one do not count for the next.
		sessions := auth.NewSessions(auth.NewService(a.store, a.roles), a.store)
		return totp.New(failing{Store: a.store, method: method}, sessions, sealer, "test")
	}
	begin := func() *phone {
		made, err := service("").Begin(ctx, by)
		ok(t, err)
		secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(made.Secret)
		ok(t, err)
		return &phone{secret: secret}
	}
	for _, method := range []string{"app", "pending"} {
		if _, err := service(method).Begin(ctx, by); !errors.Is(err, errStore) {
			t.Errorf("Begin() with %s failing = %v", method, err)
		}
	}
	p := begin()
	for _, method := range []string{"app", "confirm"} {
		if made, err := service(method).Confirm(ctx, by, p.at(now()), from); !errors.Is(err, errStore) || made != nil {
			t.Errorf("Confirm() with %s failing = %v, %v", method, made, err)
		}
	}
	if _, err := service("replaced").Confirm(ctx, by, p.at(now()), from); !errors.Is(err, auth.ErrSecondFactor) {
		t.Errorf("Confirm() of another app = %v", err)
	}
	if _, err := service("").Confirm(ctx, by, p.at(now()), from); err != nil {
		t.Fatalf("Confirm() = %v", err)
	}
	if _, err := service("factors").NewRecoveryCodes(ctx, by); !errors.Is(err, errStore) {
		t.Errorf("NewRecoveryCodes() = %v", err)
	}
	for method, code := range map[string]string{"app": "123456", "step": a.code(p), "recovery": "rbi_none"} {
		if err := service(method).Reauthenticate(ctx, by, code, from); !errors.Is(err, errStore) {
			t.Errorf("Reauthenticate() with %s failing = %v", method, err)
		}
	}
}
