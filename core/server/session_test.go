package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

type adminSite struct {
	t             *testing.T
	db            *database.Pool
	handler       http.Handler
	admin, editor string // personal tokens
}

func newAdminSite(t *testing.T, options ...func(*server.Config)) *adminSite {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store := authpg.NewStore(db)
	perms := permission.NewService(store)
	tokens := auth.NewService(store, perms)
	cfg := server.Config{
		Content:      content.NewService(postgres.NewRepository(db)),
		Authenticate: server.Authentication(tokens),
		Authorizer:   server.Authorizer(),
		Sessions:     auth.NewSessions(tokens, store),
		Theme:        "demo",
	}
	for _, option := range options {
		option(&cfg)
	}
	return &adminSite{t: t, db: db,
		admin:   userToken(t, store, perms, tokens, "admin@example.com", "technical_admin"),
		editor:  userToken(t, store, perms, tokens, "editor@example.com", "editor"),
		handler: server.Handler(cfg)}
}

type call struct {
	method, path, body string
	cookie             *http.Cookie
	headers            map[string]string
}

func (s *adminSite) do(c call) *httptest.ResponseRecorder {
	s.t.Helper()
	req := httptest.NewRequestWithContext(s.t.Context(), c.method, "/api/v1"+c.path, strings.NewReader(c.body))
	req.Header.Set("Content-Type", "application/json")
	for name, value := range c.headers {
		req.Header.Set(name, value)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return rec
}

func (s *adminSite) signIn(token string) (*http.Cookie, server.SessionView) {
	s.t.Helper()
	rec := s.do(call{method: http.MethodPost, path: "/session", body: `{"token":"` + token + `"}`})
	var view server.SessionView
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &view) != nil {
		s.t.Fatalf("sign in = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), token) || strings.Contains(rec.Header().Get("Set-Cookie"), token) {
		s.t.Fatal("the answer repeats the token")
	}
	return rec.Result().Cookies()[0], view
}

// ADR 0077, ADR 0079: the screens of webhooks and of the help texts are offered to the administrator only.
func checkTheScreensOfThePeopleWhoManage(t *testing.T, admin, editor server.SessionView) {
	t.Helper()
	if !admin.Permissions.ManageWebhooks || editor.Permissions.ManageWebhooks {
		t.Fatalf("webhooks: admin %v, editor %v", admin.Permissions.ManageWebhooks, editor.Permissions.ManageWebhooks)
	}
	if !admin.Permissions.ManageExtensions || editor.Permissions.ManageExtensions {
		t.Fatalf("extensions: admin %v, editor %v", admin.Permissions.ManageExtensions, editor.Permissions.ManageExtensions)
	}
	if !admin.Permissions.ManageHelp || editor.Permissions.ManageHelp {
		t.Fatalf("help: admin %v, editor %v", admin.Permissions.ManageHelp, editor.Permissions.ManageHelp)
	}
	if !admin.Permissions.ManageTemplates || editor.Permissions.ManageTemplates {
		t.Fatalf("templates: admin %v, editor %v", admin.Permissions.ManageTemplates, editor.Permissions.ManageTemplates)
	}
}

const newCollection = `{"handle":"articles","name":"Articles","schema":{"type":"object"}}`

// F-CONT-01, F-USR-01, ADR 0046: the session cookie is HttpOnly, Secure and SameSite=Strict; a write
// needs the CSRF value and the same origin; only a technical administrator creates a collection.
func TestSessionsOnTheServer(t *testing.T) {
	s := newAdminSite(t)
	cookie, view := s.signIn(s.admin)
	if cookie.Name != "__Host-rubrel_session" || !cookie.HttpOnly || !cookie.Secure ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.MaxAge <= 0 || cookie.Domain != "" {
		t.Fatalf("cookie = %+v", cookie)
	}
	if view.User.Email != "admin@example.com" || !view.Permissions.ManageSchema || !view.Permissions.ManageStyles || !view.Permissions.ManageSettings || view.CSRF == "" || view.Theme != "demo" {
		t.Fatalf("view = %+v", view)
	}
	editorCookie, editorView := s.signIn(s.editor)
	checkTheScreensOfThePeopleWhoManage(t, view, editorView)
	if editorView.Permissions.ManageSchema {
		t.Fatal("an editor manages the schema")
	}
	csrf := func(value string) map[string]string { return map[string]string{"X-CSRF-Token": value} }
	create := func(c *http.Cookie, headers map[string]string) int {
		return s.do(call{method: http.MethodPost, path: "/collections", body: newCollection, cookie: c, headers: headers}).Code
	}
	for name, c := range map[string]struct {
		got, want int
	}{
		"session reads":        {s.do(call{method: http.MethodGet, path: "/collections", cookie: cookie}).Code, 200},
		"no CSRF value":        {create(cookie, nil), 403},
		"another's CSRF value": {create(cookie, csrf(editorView.CSRF)), 403},
		"another origin": {create(cookie, map[string]string{"X-CSRF-Token": view.CSRF,
			"Sec-Fetch-Site": "cross-site"}), 403},
		"editor creates": {create(editorCookie, csrf(editorView.CSRF)), 403},
		"admin creates":  {create(cookie, csrf(view.CSRF)), 201},
		"unknown cookie": {s.do(call{method: http.MethodGet, path: "/collections",
			headers: map[string]string{"Cookie": cookie.Name + "=stale"}}).Code, 401},
		"bearer wins over cookie": {s.do(call{method: http.MethodGet, path: "/collections", cookie: cookie,
			headers: map[string]string{"Authorization": "Bearer nope"}}).Code, 401},
		"nobody":           {s.do(call{method: http.MethodGet, path: "/collections"}).Code, 401},
		"no session":       {s.do(call{method: http.MethodGet, path: "/session"}).Code, 401},
		"other method":     {s.do(call{method: http.MethodPut, path: "/session"}).Code, 404},
		"sign out no CSRF": {s.do(call{method: http.MethodDelete, path: "/session", cookie: cookie}).Code, 403},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", name, c.got, c.want)
		}
	}
	read := s.do(call{method: http.MethodGet, path: "/session", cookie: cookie})
	var again server.SessionView
	if read.Code != 200 || json.Unmarshal(read.Body.Bytes(), &again) != nil || again.CSRF != view.CSRF {
		t.Fatalf("session = %d %s", read.Code, read.Body)
	}
	out := s.do(call{method: http.MethodDelete, path: "/session", cookie: cookie, headers: csrf(view.CSRF)})
	if out.Code != http.StatusNoContent || out.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatalf("sign out = %d %v", out.Code, out.Header())
	}
	if rec := s.do(call{method: http.MethodGet, path: "/session", cookie: cookie}); rec.Code != 401 {
		t.Fatalf("after sign-out = %d", rec.Code)
	}
	s.checkAudit("session.signIn", 2)
	s.checkAudit("session.signOut", 1)
}

func (s *adminSite) checkAudit(action string, want int) {
	s.t.Helper()
	var n int
	err := s.db.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action = $1`, action).Scan(&n)
	if err != nil || n != want {
		s.t.Fatalf("%d %s events (%v), want %d", n, action, err, want)
	}
}

func TestSignInRefusals(t *testing.T) {
	s := newAdminSite(t)
	post := func(body string, headers map[string]string) *httptest.ResponseRecorder {
		return s.do(call{method: http.MethodPost, path: "/session", body: body, headers: headers})
	}
	if rec := post(`{}`, map[string]string{"Content-Type": "text/plain"}); rec.Code != 403 {
		t.Fatalf("form post = %d", rec.Code)
	}
	if rec := post(`{}`, map[string]string{"Sec-Fetch-Site": "cross-site"}); rec.Code != 403 {
		t.Fatalf("cross-site = %d", rec.Code)
	}
	if rec := post(`{`, nil); rec.Code != 400 {
		t.Fatalf("malformed = %d", rec.Code)
	}
	for range 10 {
		if rec := post(`{"token":"guess"}`, nil); rec.Code != 401 || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("wrong token = %d %v", rec.Code, rec.Header())
		}
	}
	limited := post(`{"token":"`+s.admin+`"}`, nil)
	if limited.Code != 429 || limited.Header().Get("Retry-After") == "" {
		t.Fatalf("limited = %d %v", limited.Code, limited.Header())
	}
	s.checkAudit("session.signInRefused", 10)
}

// A failing store is a 500 with no detail, on every session route.
func TestSessionStoreFailuresOnTheServer(t *testing.T) {
	s := newAdminSite(t)
	cookie, view := s.signIn(s.admin)
	csrf := map[string]string{"X-CSRF-Token": view.CSRF}
	if _, err := s.db.Exec(t.Context(), `ALTER TABLE audit_log RENAME TO audit_gone`); err != nil {
		t.Fatal(err)
	}
	if rec := s.do(call{method: http.MethodDelete, path: "/session", cookie: cookie, headers: csrf}); rec.Code != 500 {
		t.Fatalf("sign out = %d %s", rec.Code, rec.Body)
	}
	if rec := s.do(call{method: http.MethodPost, path: "/session", body: `{"token":"` + s.editor + `"}`}); rec.Code != 500 {
		t.Fatalf("sign in = %d %s", rec.Code, rec.Body)
	}
	s.db.Close()
	if rec := s.do(call{method: http.MethodGet, path: "/session", cookie: cookie}); rec.Code != 500 {
		t.Fatalf("session = %d %s", rec.Code, rec.Body)
	}
}

// F-MED-01, F-USR-01: the session says what its holder may do with the media library, and only where
// there is one.
func TestTheSessionNamesMediaPermissionsWithALibrary(t *testing.T) {
	plain := newAdminSite(t)
	if _, view := plain.signIn(plain.admin); view.Permissions.ReadMedia || view.Permissions.DeleteMedia {
		t.Fatalf("without a library: %+v", view.Permissions)
	}
	library, err := media.NewService(media.NewMemoryRepository(), nil, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	s := newAdminSite(t, func(cfg *server.Config) {
		cfg.Media = &server.Library{Service: library, Delivery: media.NewDelivery("", nil),
			Uploads: http.NotFoundHandler(), Files: http.NotFoundHandler()}
	})
	if _, view := s.signIn(s.admin); !view.Permissions.ReadMedia || !view.Permissions.DeleteMedia {
		t.Fatalf("technical administrator: %+v", view.Permissions)
	}
	if _, view := s.signIn(s.editor); !view.Permissions.ReadMedia || view.Permissions.ReadUsers {
		t.Fatalf("editor: %+v", view.Permissions)
	}
}

// F-USR-01, ADR 0013: an editor has no schema.read, yet sees the collections they write in, with the
// fields they may see and what they may do, and nothing of the schema's source.
func TestAnEditorSeesTheCollectionsTheyWriteIn(t *testing.T) {
	s := newAdminSite(t)
	get := func(path, token string) (int, string) {
		rec := s.do(call{method: http.MethodGet, path: path, headers: map[string]string{"Authorization": "Bearer " + token}})
		return rec.Code, rec.Body.String()
	}
	if code, body := get("/collections", s.editor); code != http.StatusOK || !strings.Contains(body, `"collections":[]`) {
		t.Fatalf("with no collection to write in = %d %s", code, body)
	}
	cookie, view := s.signIn(s.admin)
	rec := s.do(call{method: http.MethodPost, path: "/collections", body: newCollection, cookie: cookie,
		headers: map[string]string{"X-CSRF-Token": view.CSRF}})
	if rec.Code >= 300 {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	if code, body := get("/collections", s.editor); code != http.StatusOK || !strings.Contains(body, `"handle":"articles"`) {
		t.Fatalf("list = %d %s", code, body)
	}
	code, body := get("/collections/articles", s.editor)
	if code != http.StatusOK || !strings.Contains(body, `"can_create":true`) || strings.Contains(body, `"can_publish":true`) ||
		strings.Contains(body, `"definition"`) {
		t.Fatalf("get = %d %s", code, body)
	}
	if code, body := get("/collections/elsewhere", s.editor); code != http.StatusNotFound {
		t.Fatalf("a collection they do not write in = %d %s", code, body)
	}
	// A public token reads published entries, and learns nothing of the collections.
	store := authpg.NewStore(s.db)
	perms := permission.NewService(store)
	public := userToken(t, store, perms, auth.NewService(store, perms), "front@example.com", "technical_admin", auth.PublicRead)
	for _, path := range []string{"/collections", "/collections/articles"} {
		if code, body := get(path, public); code != http.StatusNotFound {
			t.Fatalf("GET %s with a public token = %d %s", path, code, body)
		}
	}
}

// F-USR-02, ADR 0096: a session that must add a second factor describes itself and signs out; of the rest it
// reaches only what adds one, and a route nobody thought of is refused.
func TestASessionWithoutItsSecondFactor(t *testing.T) {
	s := newAdminSite(t, func(c *server.Config) { c.Sessions.OfferSecondFactor() })
	cookie, view := s.signIn(s.admin)
	if !view.SecondFactorDue {
		t.Fatalf("session = %+v", view)
	}
	csrf := map[string]string{"X-CSRF-Token": view.CSRF}
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/session", 200},
		{"GET", "/collections", 403},
		{"POST", "/collections", 403},
		{"GET", "/admin/users", 403},
		{"POST", "/admin/tokens", 403},
		{"GET", "/admin/second-factor", 403}, // the method counts
		{"POST", "/admin/second-factor/", 403},
		{"POST", "/admin/not-written-yet", 403},
		{"POST", "/admin/second-factor", 404}, // let through; this server has no accounts
		{"DELETE", "/session", 204},
	} {
		if rec := s.do(call{method: c.method, path: c.path, body: "{}", cookie: cookie, headers: csrf}); rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.want)
		}
	}
	if _, view := s.signIn(s.editor); view.SecondFactorDue {
		t.Error("an editor was asked for a second factor")
	}
}
