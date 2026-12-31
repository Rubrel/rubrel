package accountshttp_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

type app struct {
	t     *testing.T
	url   string
	db    *database.Pool
	token string
}

type browser struct {
	app          *app
	cookie, csrf string
}

func newApp(t *testing.T) *app {
	t.Helper()
	db := databasetest.Open(t)
	ctx := t.Context()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(database.Migrate(ctx, db))
	store := authpg.NewStore(db)
	roles := permission.NewService(store)
	tokens := auth.NewService(store, roles)
	sessions := auth.NewSessions(tokens, store)
	service := accounts.NewService(accounts.Config{
		Store: store, Roles: store, Permissions: roles, Tokens: tokens, Issued: store, Sessions: sessions,
	})
	id, err := store.CreateUser(ctx, "owner@example.test", "Olive")
	ok(err)
	admin, err := store.RoleByHandle(ctx, "technical_admin")
	ok(err)
	ok(store.SetUserRoles(ctx, id, []int64{admin.ID}, audit.New(ctx, audit.Actor{Kind: audit.User, ID: id}, "roles.assign", id)))
	set, err := roles.For(ctx, id)
	ok(err)
	_, secret, err := tokens.CreateToken(ctx, auth.UserPrincipal(id, set), auth.NewToken{Kind: auth.Personal, Name: "first",
		ExpiresAt: time.Now().Add(30 * 24 * time.Hour)})
	ok(err)
	srv := httptest.NewServer(server.Handler(server.Config{
		Authenticate: server.Authentication(tokens), Authorizer: server.Authorizer(), Sessions: sessions,
		Accounts: accountshttp.New(service, sessions),
	}))
	t.Cleanup(srv.Close)
	return &app{t: t, url: srv.URL, db: db, token: secret.Reveal()}
}

type answer struct {
	status int
	header http.Header
	body   map[string]any
}

func (a *app) send(method, path, body string, headers map[string]string) (answer, []*http.Cookie) {
	a.t.Helper()
	req, err := http.NewRequestWithContext(a.t.Context(), method, a.url+"/api/v1"+path, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	out := answer{status: res.StatusCode, header: res.Header}
	_ = json.Unmarshal(raw, &out.body) // 204 has no body
	return out, res.Cookies()
}

func (a *app) signIn(token string) *browser {
	a.t.Helper()
	res, cookies := a.send("POST", "/session", `{"token":"`+token+`"}`, nil)
	if res.status != http.StatusOK || len(cookies) != 1 {
		a.t.Fatalf("sign in = %+v", res)
	}
	return &browser{app: a, cookie: cookies[0].Name + "=" + cookies[0].Value, csrf: res.body["csrf_token"].(string)}
}

func (b *browser) do(method, path, body string, want int) map[string]any {
	b.app.t.Helper()
	res, _ := b.app.send(method, path, body, map[string]string{"Cookie": b.cookie, "X-CSRF-Token": b.csrf,
		"User-Agent": "test browser"})
	if res.status != want {
		b.app.t.Fatalf("%s %s = %d %v, want %d", method, path, res.status, res.body, want)
	}
	return res.body
}

// The whole of account administration over HTTP, as the admin calls it (F-USR-01, F-USR-03, ADR 0052).
func TestAdministrationOverHTTP(t *testing.T) {
	a := newApp(t)
	owner := a.signIn(a.token)
	me := owner.do("GET", "/admin/me", "", 200)
	if me["full_access"] != true {
		t.Fatalf("me = %v", me)
	}
	ownID := me["account"].(map[string]any)["id"].(string)
	if _, err := a.db.Exec(t.Context(), `INSERT INTO passkeys (user_id, credential_id, name, credential)
		VALUES ($1, 'k', 'Key', '{}')`, ownID); err != nil {
		t.Fatal(err)
	}
	keys := owner.do("GET", "/admin/users/me/passkeys", "", 200)["passkeys"].([]any)
	owner.do("DELETE", "/admin/users/me/passkeys/"+keys[0].(map[string]any)["id"].(string), "", 204)

	added := owner.do("POST", "/admin/users", `{"email":"ed@example.test","name":"Ed","roles":["editor"]}`, 200)
	id := added["id"].(string)
	added = owner.do("POST", "/admin/users/"+id+"/code", "", 200)
	redeemed, _ := a.send("POST", "/auth/invitation", `{"code":"`+added["code"].(string)+`"}`, nil)
	if redeemed.status != 200 {
		t.Fatalf("redeem = %+v", redeemed)
	}
	editor := a.signIn(redeemed.body["token"].(string))
	editor.do("GET", "/admin/users", "", 403)
	editor.do("PATCH", "/admin/users/me", `{"name":"Edith"}`, 204)
	if got := editor.do("GET", "/admin/users/me", "", 200); got["name"] != "Edith" {
		t.Fatalf("name = %v", got)
	}
	if n := len(owner.do("GET", "/admin/users", "", 200)["users"].([]any)); n != 2 {
		t.Fatalf("%d users", n)
	}
	owner.do("GET", "/admin/users/"+id, "", 200)
	owner.do("PATCH", "/admin/users/"+id, `{"name":"Ed"}`, 204)
	owner.do("PUT", "/admin/users/"+id+"/roles", `{"roles":["managing_editor"]}`, 204)

	created := owner.do("POST", "/admin/tokens", `{"kind":"pat","name":"CI","expires_at":"`+
		time.Now().Add(time.Hour).Format(time.RFC3339)+`","collections":["articles"],"actions":["read"],"networks":["192.0.2.0/24"]}`, 200)
	tokenID := created["token"].(map[string]any)["id"].(string)
	if !strings.HasPrefix(created["secret"].(string), "rbl_pat_") {
		t.Fatalf("secret = %v", created["secret"])
	}
	listed := owner.do("GET", "/admin/users/me/tokens", "", 200)
	if n := len(listed["tokens"].([]any)); n != 2 {
		t.Fatalf("%d tokens", n)
	}
	owner.do("DELETE", "/admin/tokens/"+tokenID, "", 204)

	sessions := owner.do("GET", "/admin/users/"+id+"/sessions", "", 200)["sessions"].([]any)
	session := sessions[0].(map[string]any)
	if session["method"] != "token" || session["current"] != false || session["address"] != "127.0.0.1" {
		t.Fatalf("session = %v", session)
	}
	owner.do("DELETE", "/admin/users/"+id+"/sessions/"+session["id"].(string), "", 204)
	editor.do("GET", "/admin/me", "", 401)
	owner.do("DELETE", "/admin/users/"+id+"/sessions", "", 204)
	owner.do("POST", "/admin/users/"+id+"/disable", "", 204)
	owner.do("POST", "/admin/users/"+id+"/enable", "", 204)

	roles := owner.do("GET", "/admin/roles", "", 200)["roles"].([]any)
	if first := roles[0].(map[string]any); first["handle"] != "technical_admin" || first["unrestricted"] != true || first["default"] != true {
		t.Fatalf("role = %v", first)
	}
	role := `{"handle":"reviewer","name":"Reviewer","grants":[{"permission":"entries:articles.read","scope":"all"}],
		"field_rules":[{"collection":"articles","field":"notes","access":"hidden"}]}`
	made := owner.do("POST", "/admin/roles", role, 200)
	if made["version"] != 1.0 {
		t.Fatalf("role = %v", made)
	}
	owner.do("PUT", "/admin/roles/reviewer", `{"handle":"x","name":"Proof","version":1,"grants":[],"field_rules":[]}`, 200)
	owner.do("PUT", "/admin/roles/reviewer", `{"name":"Stale","version":1}`, 409)
	owner.do("POST", "/admin/roles", `{"handle":"bad","name":"Bad","grants":[{"permission":"nope","scope":"all"}]}`, 422)
	owner.do("PUT", "/admin/roles/reviewer", `{"grants":[{"permission":"nope"}]}`, 422)
	owner.do("POST", "/admin/roles", `{"surprise":1}`, 400)
	owner.do("DELETE", "/admin/roles/reviewer", "", 204)
	owner.do("DELETE", "/admin/roles/reviewer", "", 404)

	log := owner.do("GET", "/admin/audit?category=accounts&actor=olive&since=2020-01-01T00:00:00Z&until=2100-01-01T00:00:00Z&before=999999", "", 200)
	if len(log["lines"].([]any)) < 5 || log["next"] != 0.0 {
		t.Fatalf("log = %v", log["next"])
	}
	for _, query := range []string{"since=x", "until=x", "before=x", "before=-1"} {
		owner.do("GET", "/admin/audit?"+query, "", 400)
	}
	owner.do("POST", "/admin/users/"+ownID+"/disable", "", 403)
	owner.do("GET", "/admin/users/nope", "", 404)
	owner.do("GET", "/admin/nothing", "", 404)
}

// Spec: ADR 0101: a person's data is exported, and erased once the account is disabled and its address repeated.
func TestExportAndErasureOverHTTP(t *testing.T) {
	a := newApp(t)
	owner := a.signIn(a.token)
	id := owner.do("POST", "/admin/users", `{"email":"ed@example.test","name":"Ed","roles":["editor"]}`, 200)["id"].(string)
	export := owner.do("POST", "/admin/users/"+id+"/export", "", 200)
	if account := export["account"].([]any)[0].(map[string]any); account["email"] != "ed@example.test" {
		t.Fatalf("export = %v", export)
	}
	owner.do("POST", "/admin/users/me/export", "", 200)
	preview := owner.do("POST", "/admin/users/"+id+"/erasure/preview", "", 200)
	if preview["pseudonym"] != nil || preview["changed"].(map[string]any)["account"] != 1.0 {
		t.Fatalf("preview = %v", preview)
	}
	erasure := "/admin/users/" + id + "/erasure"
	owner.do("POST", erasure, "nope", 400)
	refused := owner.do("POST", erasure, `{"confirm":"ed@example.test"}`, 409)
	if refused["detail"] != "this account cannot be erased: disable it first" {
		t.Fatalf("refusal = %v", refused)
	}
	owner.do("POST", "/admin/users/"+id+"/disable", "", 204)
	if done := owner.do("POST", erasure, `{"confirm":"ed@example.test"}`, 200); !strings.HasPrefix(done["pseudonym"].(string), "erased-") {
		t.Fatalf("erasure = %v", done)
	}
	owner.do("GET", "/admin/users/"+id, "", 404)
}

// ADR 0052: the routes answer a signed-in person only, with the session's CSRF value, and a change asks
// for a fresh proof of identity.
func TestWhoIsAnswered(t *testing.T) {
	a := newApp(t)
	res, _ := a.send("GET", "/admin/users", "", nil)
	if res.status != 401 {
		t.Fatalf("anonymous = %d", res.status)
	}
	res, _ = a.send("GET", "/admin/users", "", map[string]string{"Authorization": "Bearer " + a.token})
	if res.status != 403 {
		t.Fatalf("bearer token = %d %v", res.status, res.body)
	}
	owner := a.signIn(a.token)
	res, _ = a.send("POST", "/admin/users", `{}`, map[string]string{"Cookie": owner.cookie})
	if res.status != 403 {
		t.Fatalf("without CSRF = %d", res.status)
	}
	if _, err := a.db.Exec(t.Context(), `UPDATE sessions SET reauthenticated_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	res, _ = a.send("POST", "/admin/users", `{"email":"x@example.test","name":"x"}`,
		map[string]string{"Cookie": owner.cookie, "X-CSRF-Token": owner.csrf})
	if res.status != 403 || res.header.Get(accountshttp.ReauthHeader) != "required" {
		t.Fatalf("stale proof = %d %v", res.status, res.header)
	}
	owner.do("POST", "/admin/reauth", `{"token":"rbl_pat_wrong"}`, 403)
	owner.do("POST", "/admin/reauth", `nope`, 400)
	owner.do("POST", "/admin/reauth", `{"token":"`+a.token+`"}`, 204)
	owner.do("POST", "/admin/users", `{"email":"x@example.test","name":"x"}`, 200)
	for _, body := range []string{"nope"} {
		for _, path := range []string{"/admin/users", "/admin/tokens", "/admin/roles"} {
			owner.do("POST", path, body, 400)
		}
		owner.do("PATCH", "/admin/users/me", body, 400)
		owner.do("PUT", "/admin/users/me/roles", body, 400)
	}
}

// ADR 0052: redeeming a code is like signing in: same origin, JSON, refused and limited.
func TestRedeemOverHTTP(t *testing.T) {
	a := newApp(t)
	send := func(body string, headers map[string]string) answer {
		res, _ := a.send("POST", "/auth/invitation", body, headers)
		return res
	}
	if got := send(`{"code":"x"}`, map[string]string{"Sec-Fetch-Site": "cross-site"}); got.status != 403 {
		t.Fatalf("cross site = %d", got.status)
	}
	if got := send(`{"code":"x"}`, map[string]string{"Content-Type": "text/plain"}); got.status != 403 {
		t.Fatalf("form = %d", got.status)
	}
	if got := send(`{"code":"rbi_nope"}`, nil); got.status != 401 {
		t.Fatalf("unknown code = %d", got.status)
	}
	var last answer
	for range 12 {
		last = send(`{"code":"rbi_nope"}`, nil)
	}
	if last.status != 429 || last.header.Get("Retry-After") == "" {
		t.Fatalf("past the limit = %d", last.status)
	}
	a.db.Close()
	if got := send(`{"code":"rbi_nope"}`, nil); got.status != 429 {
		t.Fatalf("limited client = %d", got.status)
	}
}

// A failure of the store is a 500 that says nothing.
func TestFailuresAreHidden(t *testing.T) {
	a := newApp(t)
	a.db.Close()
	res, _ := a.send("POST", "/auth/invitation", `{"code":"rbi_nope"}`, nil)
	if res.status != 500 || res.body["detail"] != nil {
		t.Fatalf("closed store = %d %v", res.status, res.body)
	}
}

// Every route reports a failing store instead of answering with nothing.
func TestEveryRouteReportsAStoreFailure(t *testing.T) {
	a := newApp(t)
	db := a.db
	store := authpg.NewStore(db)
	roles := permission.NewService(store)
	tokens := auth.NewService(store, roles)
	sessions := auth.NewSessions(tokens, store)
	handler := accountshttp.New(accounts.NewService(accounts.Config{
		Store: store, Roles: store, Permissions: roles, Tokens: tokens, Issued: store, Sessions: sessions,
	}), sessions)
	_, session, err := sessions.SignIn(t.Context(), a.token, netip.MustParseAddr("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	for _, call := range []string{
		"GET me", "GET users", `POST users {"email":"a@b.test","name":"a","roles":["editor"]}`, "GET users/x",
		"POST users/x/code", `PATCH users/x {"name":"a"}`, "POST users/x/disable", "POST users/x/enable",
		"GET users/x/tokens", "GET users/x/sessions", "DELETE users/x/sessions/y", "DELETE users/x/sessions",
		"GET users/x/passkeys", "DELETE users/x/passkeys/y",
		"POST users/x/export", "POST users/x/erasure/preview", `POST users/x/erasure {"confirm":"a@b.test"}`,
		"DELETE tokens/x", "GET roles", `POST roles {"handle":"a","name":"a"}`, `PUT roles/a {"name":"a"}`,
		"DELETE roles/a", "GET audit",
	} {
		method, rest, _ := strings.Cut(call, " ")
		path, body, _ := strings.Cut(rest, " ")
		req := httptest.NewRequestWithContext(auth.WithSession(t.Context(), session), method,
			accountshttp.AdminPrefix+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s = %d %s", call, rec.Code, rec.Body)
		}
	}
}

// ADR 0096: the second factor of an account is described without its secret, and removed; the requirement
// of a role is shown and changed.
func TestSecondFactorOverHTTP(t *testing.T) {
	a := newApp(t)
	owner := a.signIn(a.token)
	const mine = "/admin/users/me/second-factor"
	if state := owner.do("GET", mine, "", 200); state["since"] != nil || state["recovery_codes"] != 0.0 || state["required"] != false {
		t.Fatalf("state = %v", state)
	}
	owner.do("DELETE", mine, "", 404)
	owner.do("GET", "/admin/users/00000000-0000-0000-0000-000000000000/second-factor", "", 404)
	if _, err := a.db.Exec(t.Context(), `INSERT INTO totp_factors (user_id, secret, confirmed_at)
		SELECT id, 'sealed-value', now() FROM users`); err != nil {
		t.Fatal(err)
	}
	// This session gave no code, and is closed; only a challenge comes from the token now.
	owner.do("GET", mine, "", 401)
	res, cookies := a.send("POST", "/session", `{"token":"`+a.token+`"}`, nil)
	if res.status != 200 || res.body["challenge"] == nil || len(res.body) != 1 || len(cookies) != 0 {
		t.Fatalf("sign in = %+v, %v", res, cookies)
	}
	if _, err := a.db.Exec(t.Context(), `UPDATE sessions SET second_factor_at = now()`); err != nil {
		t.Fatal(err)
	}
	if state := owner.do("GET", mine, "", 200); state["since"] == nil || len(state) != 3 {
		t.Fatalf("state = %v", state)
	}
	owner.do("DELETE", mine, "", 204)

	const editor = "/admin/roles/editor/second-factor"
	owner.do("PUT", editor, `{"required": "maybe"}`, 400)
	owner.do("PUT", editor, `{"required": true}`, 204)
	for _, r := range owner.do("GET", "/admin/roles", "", 200)["roles"].([]any) {
		role := r.(map[string]any)
		if role["handle"] == "editor" && (role["second_factor"] != true || role["needs_second_factor"] != true) {
			t.Fatalf("role = %v", role)
		}
	}
}

// ADR 0097: the password of an account is described by its date alone, and removed; the site turns them on.
func TestPasswordsOverHTTP(t *testing.T) {
	a := newApp(t)
	owner := a.signIn(a.token)
	const mine = "/admin/users/me/password"
	if state := owner.do("GET", mine, "", 200); state["since"] != nil || len(state) != 1 {
		t.Fatalf("state = %v", state)
	}
	owner.do("GET", "/admin/users/not-an-id/password", "", 404)
	owner.do("DELETE", mine, "", 404)
	if all := owner.do("GET", "/admin/users/me/identities", "", 200)["identities"].([]any); len(all) != 0 {
		t.Fatalf("identities = %v", all)
	}
	owner.do("GET", "/admin/users/not-an-id/identities", "", 404)
	owner.do("DELETE", "/admin/users/me/identities/not-an-id", "", 404)
	owner.do("PUT", "/admin/sign-in", `{"passwords": 1}`, 400)
	owner.do("PUT", "/admin/sign-in", `{}`, 422)
	owner.do("PUT", "/admin/sign-in", `{"passwords": true}`, 204)
}

// The sign-in screen asks which ways in there are; a way that cannot tell is a failure, not an absence.
func TestMethods(t *testing.T) {
	var fails error
	h := accountshttp.New(nil, nil, accountshttp.Extension{Methods: map[string]func(context.Context) (any, error){
		"passwords": func(context.Context) (any, error) { return true, fails },
	}})
	ask := func() *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "/api/v1/auth/methods", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := ask(); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"passwords":true}` {
		t.Fatalf("methods = %d %s", w.Code, w.Body)
	}
	fails = errors.New("no database")
	if w := ask(); w.Code != 500 || strings.Contains(w.Body.String(), "no database") {
		t.Fatalf("methods = %d %s", w.Code, w.Body)
	}
}

// ADR 0096: a sign-in answers with a cookie, or with a challenge and no cookie.
func TestOpening(t *testing.T) {
	call := func(secret string, err error) (any, []*http.Cookie, error) {
		w := httptest.NewRecorder()
		body, err := accountshttp.Opening(func(*http.Request) (string, auth.Session, error) {
			return secret, auth.Session{ExpiresAt: time.Now().Add(time.Hour)}, err
		})(w, httptest.NewRequestWithContext(t.Context(), "POST", "/", nil))
		return body, w.Result().Cookies(), err
	}
	if body, cookies, err := call("a-secret", nil); body != nil || err != nil || len(cookies) != 1 || cookies[0].Name != auth.CookieName || cookies[0].MaxAge < 3500 {
		t.Errorf("opened = %v, %v, %v", body, cookies, err)
	}
	body, cookies, err := call("", auth.ChallengeError{Challenge: "c"})
	if asked, is := body.(map[string]string); !is || asked["challenge"] != "c" || err != nil || len(cookies) != 0 {
		t.Errorf("challenged = %v, %v, %v", body, cookies, err)
	}
	if _, cookies, err := call("", auth.ErrInvalidToken); !errors.Is(err, auth.ErrInvalidToken) || len(cookies) != 0 {
		t.Errorf("refused = %v, %v", cookies, err)
	}
}
