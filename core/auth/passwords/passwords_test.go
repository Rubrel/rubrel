package passwords_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/auth/passwords"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/auth/totp"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

const (
	first  = "a fake password for tests"
	second = "another fake password for tests"
	owner  = "owner@example.test"
	editor = "ed@example.test"
)

func TestMain(m *testing.M) {
	restore := passwords.Cost(64, 1)
	code := m.Run()
	restore()
	os.Exit(code)
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type app struct {
	t        *testing.T
	url      string
	db       *database.Pool
	store    *authpg.Store
	service  *passwords.Service
	sessions *auth.Sessions
	ids      map[string]string
	tokens   map[string]string
}

type browser struct{ cookie, csrf string }

func newApp(t *testing.T) *app {
	t.Helper()
	db := databasetest.Open(t)
	ctx := t.Context()
	ok(t, database.Migrate(ctx, db))
	store := authpg.NewStore(db)
	roles := permission.NewService(store)
	tokens := auth.NewService(store, roles)
	sessions := auth.NewSessions(tokens, store)
	sessions.OfferSecondFactor()
	service := passwords.New(store, sessions)
	accountService := accounts.NewService(accounts.Config{
		Store: store, Roles: store, Permissions: roles, Tokens: tokens, Issued: store, Sessions: sessions,
	})
	srv := httptest.NewServer(server.Handler(server.Config{
		Authenticate: server.Authentication(tokens), Authorizer: server.Authorizer(), Sessions: sessions,
		Accounts: accountshttp.New(accountService, sessions, passwords.Routes(service), totp.Routes(totp.New(store, sessions, nil, "x"))),
	}))
	t.Cleanup(srv.Close)
	a := &app{t: t, url: srv.URL, db: db, store: store, service: service, sessions: sessions, ids: map[string]string{}, tokens: map[string]string{}}
	for email, role := range map[string]string{owner: "technical_admin", editor: "editor"} {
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
	// The tests of the second factor put it back.
	a.exec(`UPDATE roles SET second_factor = false`)
	return a
}

func (a *app) exec(query string, args ...any) {
	a.t.Helper()
	_, err := a.db.Exec(context.Background(), query, args...)
	ok(a.t, err)
}

type answer struct {
	status int
	body   map[string]any
	cookie string
}

func (a *app) send(b browser, method, path string, body any) answer {
	a.t.Helper()
	raw, err := json.Marshal(body)
	ok(a.t, err)
	req, err := http.NewRequestWithContext(a.t.Context(), method, a.url+"/api/v1"+path, bytes.NewReader(raw))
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
	return out
}

func (a *app) do(b browser, method, path string, body any, want int) answer {
	a.t.Helper()
	got := a.send(b, method, path, body)
	if got.status != want {
		a.t.Fatalf("%s %s = %d %v, want %d", method, path, got.status, got.body, want)
	}
	return got
}

// opened is the browser of an answer that opened a session.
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

func password(email, value string) map[string]string {
	return map[string]string{"email": email, "password": value}
}

func (a *app) signIn(email, value string, want int) answer {
	a.t.Helper()
	return a.do(browser{}, "POST", "/auth/password", password(email, value), want)
}

func (a *app) turn(on bool) {
	a.t.Helper()
	a.do(a.withToken(owner), "PUT", "/admin/sign-in", map[string]bool{"passwords": on}, 204)
}

func (a *app) set(email, value string) {
	a.t.Helper()
	a.do(a.withToken(email), "PUT", "/admin/password", map[string]string{"password": value}, 204)
}

func (a *app) lines(action string) (n int) {
	a.t.Helper()
	ok(a.t, a.db.QueryRow(a.t.Context(), `SELECT count(*) FROM audit_log WHERE action = $1`, action).Scan(&n))
	return n
}

// F-USR-02, ADR 0097: nothing works until someone who manages the settings turns passwords on.
func TestPasswordsAreOffUntilTurnedOn(t *testing.T) {
	a := newApp(t)
	if a.do(browser{}, "POST", "/auth/methods", struct{}{}, 200).body["passwords"] != false {
		t.Fatal("passwords are on")
	}
	ed := a.withToken(editor)
	a.signIn(editor, first, 403)
	a.do(ed, "PUT", "/admin/password", map[string]string{"password": first}, 403)
	a.do(ed, "POST", "/admin/reauth/password", map[string]string{"password": first}, 403)
	a.do(browser{}, "POST", "/auth/password/reset", map[string]string{"code": "rbi_x", "password": first}, 403)
	a.do(ed, "PUT", "/admin/sign-in", map[string]bool{"passwords": true}, 403)
	a.do(a.withToken(owner), "PUT", "/admin/sign-in", struct{}{}, 422)
	a.turn(true)
	if a.do(browser{}, "POST", "/auth/methods", struct{}{}, 200).body["passwords"] != true {
		t.Fatal("passwords are off")
	}
}

// ADR 0097: a password is chosen with a fresh proof of identity, signs in, and ends what was open; so does its
// removal.
func TestAPasswordIsSetChangedAndRemoved(t *testing.T) {
	a := newApp(t)
	a.turn(true)
	ed, other := a.withToken(editor), a.withToken(editor)
	set := func(b browser, value string, want int) {
		t.Helper()
		a.do(b, "PUT", "/admin/password", map[string]string{"password": value}, want)
	}
	set(ed, "too short", 422)
	set(ed, "qwertyqwerty", 422)
	a.do(ed, "PUT", "/admin/password", "text", 400)
	set(ed, first, 204)
	a.do(other, "GET", "/admin/me", nil, 401)
	if since := a.do(ed, "GET", "/admin/users/me/password", nil, 200).body["since"]; since == nil {
		t.Fatal("no password")
	}

	in := a.opened(a.signIn(" ED@example.test ", first, 204))
	if s := a.do(in, "GET", "/admin/users/me/sessions", nil, 200).body["sessions"].([]any); s[0].(map[string]any)["method"] != "password" {
		t.Fatalf("sessions = %v", s)
	}
	a.exec(`UPDATE sessions SET reauthenticated_at = now() - interval '11 minutes'`)
	set(in, second, 403)
	a.do(in, "POST", "/admin/reauth/password", map[string]string{"password": second}, 403)
	a.do(in, "POST", "/admin/reauth/password", map[string]string{"password": first}, 204)
	set(in, second, 204) // the session that changes it stays
	a.do(in, "GET", "/admin/me", nil, 200)
	a.signIn(editor, first, 403)
	a.opened(a.signIn(editor, second, 204))

	const mine = "/admin/users/me/password"
	a.do(in, "DELETE", mine, nil, 204)
	a.do(in, "GET", "/admin/me", nil, 401)
	a.do(a.withToken(editor), "DELETE", mine, nil, 404)
	a.signIn(editor, second, 403)
	for _, action := range []string{"accounts.passwordSet", "accounts.passwordRemove", "session.passwordRefused", "accounts.passwordsOn", "session.reauthRefused"} {
		if a.lines(action) == 0 {
			t.Errorf("no %s line", action)
		}
	}
}

// ADR 0097: the answer to a refused sign-in does not say whether the account exists, has a password, or may
// sign in.
func TestRefusalsReadTheSame(t *testing.T) {
	a := newApp(t)
	a.turn(true)
	a.set(editor, first)
	a.set(owner, first)
	a.exec(`UPDATE users SET disabled_at = now() WHERE email = $1`, editor)
	a.exec(`INSERT INTO users (email, name) VALUES ('none@example.test', 'None')`)
	a.exec(`UPDATE passwords SET hash = '$argon2id$damaged' WHERE user_id = $1`, a.ids[editor])
	var said []string
	for _, email := range []string{owner, editor, "none@example.test", "nobody@example.test", ""} {
		got := a.signIn(email, second, 403)
		said = append(said, got.body["detail"].(string)+got.body["title"].(string))
	}
	if slices.Sort(said); said[0] != said[len(said)-1] {
		t.Fatalf("refusals = %q", said)
	}
	a.exec(`UPDATE users SET disabled_at = NULL`)
	a.signIn(editor, first, 403) // a damaged hash accepts nothing
}

// ADR 0097: an email with no password takes as long to refuse as one with a password. Without the decoy, the
// first would answer in a few milliseconds.
func TestRefusalsTakeTheSameTime(t *testing.T) {
	a := newApp(t)
	defer passwords.CostOfAServer()()
	a.turn(true)
	a.set(owner, first)
	service := passwords.New(a.store, a.sessions)
	median := func(email string) time.Duration {
		var took []time.Duration
		for i := range 5 {
			start := time.Now()
			_, _, err := service.SignIn(t.Context(), email, second, netip.AddrFrom4([4]byte{198, 51, 100, byte(i)})) //nolint:gosec // below 5
			if !errors.Is(err, passwords.ErrRefused) {
				t.Fatal(err)
			}
			took = append(took, time.Since(start))
		}
		slices.Sort(took)
		return took[2]
	}
	known, unknown := median(owner), median("nobody@example.test")
	if known > 2*unknown || unknown > 2*known {
		t.Fatalf("a known account takes %v, an unknown one %v", known, unknown)
	}
}

// ADR 0097: wrong passwords are limited per email from any address, for an account and for none alike, and a
// right one uses nothing up.
func TestWrongPasswordsAreLimited(t *testing.T) {
	a := newApp(t)
	a.turn(true)
	a.set(editor, first)
	from := netip.MustParseAddr("198.51.100.0")
	try := func(email, value string) error {
		from = from.Next()
		_, _, err := a.service.SignIn(t.Context(), email, value, from)
		return err
	}
	for range 12 {
		ok(t, try(editor, first))
	}
	for _, email := range []string{editor, "nobody@example.test"} {
		for range 10 {
			if err := try(strings.ToUpper(email), second); !errors.Is(err, passwords.ErrRefused) {
				t.Fatalf("%s: %v", email, err)
			}
		}
		var limited auth.RateLimitError
		if err := try(email, first); !errors.As(err, &limited) {
			t.Fatalf("%s after 10 wrong ones: %v", email, err)
		}
	}
}

// addApp gives an account an authenticator app and one recovery code.
func (a *app) addApp(email string) string {
	a.t.Helper()
	code, hash := auth.NewInviteCode()
	a.exec(`INSERT INTO totp_factors (user_id, secret, confirmed_at) VALUES ($1, 'sealed', now())`, a.ids[email])
	a.exec(`INSERT INTO recovery_codes (user_id, hash) VALUES ($1, $2)`, a.ids[email], hash)
	return code.Reveal()
}

// ADR 0096, ADR 0097: a password is one factor. An account with an app gives a code too; one that needs a
// factor and has none does not enter with a password alone.
func TestAPasswordIsOneFactor(t *testing.T) {
	a := newApp(t)
	a.turn(true)
	a.set(editor, first)
	a.set(owner, first)
	code := a.addApp(editor)
	asked := a.signIn(editor, first, 200)
	if asked.body["challenge"] == nil || asked.cookie != "" || len(asked.body) != 1 {
		t.Fatalf("sign in = %+v", asked)
	}
	answer := map[string]any{"challenge": asked.body["challenge"], "code": code}
	in := a.opened(a.do(browser{}, "POST", "/auth/second-factor", answer, 204))
	a.do(in, "POST", "/admin/reauth/password", map[string]string{"password": first}, 403) // a code does
	var detail string
	ok(t, a.db.QueryRow(t.Context(), `SELECT detail::text FROM audit_log WHERE action = 'session.signIn' ORDER BY id DESC LIMIT 1`).Scan(&detail))
	if detail != `{"method": "password", "second_factor": "recovery_code"}` {
		t.Errorf("detail = %s", detail)
	}

	// A password changed meanwhile closes the challenge.
	asked = a.signIn(editor, first, 200)
	a.do(in, "PUT", "/admin/password", map[string]string{"password": second}, 204)
	a.exec(`INSERT INTO recovery_codes (user_id, hash) SELECT $1, sha256(convert_to($2, 'UTF8'))`, a.ids[editor], code)
	a.do(browser{}, "POST", "/auth/second-factor", map[string]any{"challenge": asked.body["challenge"], "code": code}, 403)

	a.exec(`UPDATE roles SET second_factor = NULL`)
	before := a.lines("session.passwordRefused")
	if said := a.signIn(owner, first, 403).body["detail"].(string); !strings.Contains(said, "second factor") {
		t.Errorf("detail = %q", said)
	}
	if a.lines("session.passwordRefused") != before+1 {
		t.Error("the refusal is not in the log")
	}
	// The code of an administrator comes with it: the session adds a factor, and does nothing else.
	in = a.opened(a.reset(owner, second, 204))
	if a.do(in, "GET", "/session", nil, 200).body["second_factor_due"] != true {
		t.Error("the session is not limited to adding a factor")
	}
	a.do(in, "PUT", "/admin/password", map[string]string{"password": first}, 403)
}

// invite gives an account a sign-in code.
func (a *app) invite(email string) string {
	a.t.Helper()
	code, hash := auth.NewInviteCode()
	ok(a.t, a.store.Invite(a.t.Context(), a.ids[email], accounts.Invitation{Hash: hash, ExpiresAt: time.Now().Add(time.Hour)},
		audit.New(a.t.Context(), audit.Actor{Kind: audit.User, ID: a.ids[owner]}, "accounts.invite", a.ids[email])))
	return code.Reveal()
}

func (a *app) reset(email, value string, want int) answer {
	a.t.Helper()
	return a.do(browser{}, "POST", "/auth/password/reset", map[string]string{"code": a.invite(email), "password": value}, want)
}

// ADR 0097: a sign-in code chooses a password once, ends what was open, and is not used up by a password that
// is refused.
func TestAPasswordIsResetWithACode(t *testing.T) {
	a := newApp(t)
	a.turn(true)
	open, code := a.withToken(editor), a.invite(editor)
	send := func(code, value string, want int) answer {
		t.Helper()
		return a.do(browser{}, "POST", "/auth/password/reset", map[string]string{"code": code, "password": value}, want)
	}
	send(code, "short", 422)
	send("rbi_unknown", first, 403)
	send("nothing like a code", first, 403)
	a.opened(send(code, first, 204))
	send(code, second, 403)
	a.do(open, "GET", "/admin/me", nil, 401)
	a.opened(a.signIn(editor, first, 204))
	a.exec(`UPDATE users SET disabled_at = now() WHERE id = $1`, a.ids[editor])
	a.reset(editor, second, 403)
	if a.lines("accounts.passwordReset") != 1 || a.lines("session.redeemRefused") != 4 {
		t.Errorf("%d resets, %d refusals", a.lines("accounts.passwordReset"), a.lines("session.redeemRefused"))
	}
}

// ADR 0097: turned off, passwords open nothing and what they opened ends; it is refused when the last
// administrator has nothing else.
func TestTurningPasswordsOff(t *testing.T) {
	a := newApp(t)
	a.turn(true)
	a.set(owner, first)
	in := a.opened(a.signIn(owner, first, 204))
	a.exec(`UPDATE api_tokens SET revoked_at = now()`)
	off := map[string]bool{"passwords": false}
	a.do(in, "PUT", "/admin/sign-in", off, 409)
	a.do(in, "DELETE", "/admin/users/me/password", nil, 409)
	a.exec(`UPDATE api_tokens SET revoked_at = NULL`)
	a.do(in, "PUT", "/admin/sign-in", off, 204)
	a.do(in, "GET", "/admin/me", nil, 401)
	a.signIn(owner, first, 403)
	// Even a session opened at the same moment.
	a.turn(true)
	in = a.opened(a.signIn(owner, first, 204))
	a.exec(`UPDATE site_settings SET value = '{"passwords": false}' WHERE key = 'sign_in'`)
	a.do(in, "GET", "/admin/me", nil, 401)
}

// ADR 0097: a hash made with another cost is made again by the next sign-in, which ends nothing.
func TestAnOldHashIsMadeAgain(t *testing.T) {
	a := newApp(t)
	a.turn(true)
	a.set(editor, first)
	in := a.opened(a.signIn(editor, first, 204))
	restore := passwords.Cost(128, 1)
	defer restore()
	a.signIn(editor, first, 204)
	p, err := a.store.PasswordOfUser(t.Context(), a.ids[editor])
	if err != nil || !strings.Contains(p.Hash, "m=128,") {
		t.Fatalf("password = %+v, %v", p, err)
	}
	a.do(in, "GET", "/admin/me", nil, 200)
}

// failing is a store that stops answering at one call.
type failing struct {
	*authpg.Store
	at string
}

var errStore = errors.New("the store does not answer")

func (f *failing) fail(call string) error {
	if f.at == call {
		return errStore
	}
	return nil
}

func (f *failing) PasswordsOn(context.Context) (bool, error) { return true, f.fail("on") }

func (f *failing) PasswordOf(ctx context.Context, email string) (passwords.Password, error) {
	p, err := f.Store.PasswordOf(ctx, email)
	return p, cmp.Or(f.fail("of"), err)
}

func (f *failing) PasswordOfUser(ctx context.Context, id string) (passwords.Password, error) {
	p, err := f.Store.PasswordOfUser(ctx, id)
	return p, cmp.Or(f.fail("user"), err)
}

func (f *failing) Rehash(context.Context, string, string) error { return f.fail("rehash") }

func (f *failing) ResetPassword(context.Context, []byte, time.Time, string, audit.Event) (passwords.Password, error) {
	return passwords.Password{}, errStore
}

func TestFailures(t *testing.T) {
	a := newApp(t)
	a.turn(true)
	a.set(editor, first)
	store := &failing{Store: a.store}
	service := passwords.New(store, a.sessions)
	ctx, from := t.Context(), netip.MustParseAddr("203.0.113.9")
	_, session, err := service.SignIn(ctx, editor, first, from)
	ok(t, err)
	calls := map[string]func(context.Context) error{
		"signIn": func(ctx context.Context) error { _, _, err := service.SignIn(ctx, editor, first, from); return err },
		"set":    func(ctx context.Context) error { return service.Set(ctx, session, second) },
		"reset": func(ctx context.Context) error {
			_, _, err := service.Reset(ctx, "rbi_x", second, from)
			return err
		},
		"reauth": func(ctx context.Context) error { return service.Reauthenticate(ctx, session, first, from) },
	}
	for at, broken := range map[string][]string{"on": {"signIn", "set", "reset", "reauth"}, "of": {"signIn"}, "user": {"reauth"}, "": {"reset"}} {
		store.at = at
		for _, name := range broken {
			if err := calls[name](ctx); !errors.Is(err, errStore) {
				t.Errorf("%s when %q fails = %v", name, at, err)
			}
		}
	}
	// A hash that cannot be renewed does not stop a sign-in.
	store.at = "rehash"
	defer passwords.Cost(128, 1)()
	if err := calls["signIn"](ctx); err != nil {
		t.Errorf("sign in = %v", err)
	}
	store.at = ""
	// Whoever leaves while waiting for their turn is not kept waiting.
	release := service.Busy()
	defer release()
	for name, call := range calls {
		gone, leave := context.WithTimeout(ctx, 200*time.Millisecond)
		if err := call(gone); err == nil {
			t.Errorf("%s when busy succeeded", name)
		}
		leave()
	}
	for range 10 {
		_ = a.sessions.Attempt(ctx, from)
	}
	var limited auth.RateLimitError
	for _, name := range []string{"signIn", "reset"} {
		if err := calls[name](ctx); !errors.As(err, &limited) {
			t.Errorf("%s from a client with no attempt left = %v", name, err)
		}
	}
	a.signIn(editor, first, 204)
}
