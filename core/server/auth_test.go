package server_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

// API tokens on the whole server (ADR 0013, F-USR-01): a valid token opens what its owner may do, a
// missing one is 401 where a permission is needed, an unknown one is 401, a store failure is 500.
func TestTokensOnTheServer(t *testing.T) {
	ctx := t.Context()
	db := databasetest.Open(t)
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := authpg.NewStore(db)
	perms := permission.NewService(store)
	tokens := auth.NewService(store, perms)
	admin := userToken(t, store, perms, tokens, "admin@example.com", "technical_admin")
	editor := userToken(t, store, perms, tokens, "editor@example.com", "editor")

	h := server.Handler(server.Config{
		Content:      content.NewService(postgres.NewRepository(db)),
		Authenticate: server.Authentication(tokens),
		Authorizer:   server.Authorizer(),
	})
	status := func(method, authorization, body string) int {
		req := httptest.NewRequestWithContext(ctx, method, "/api/v1/collections", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if authorization != "" {
			req.Header.Set("Authorization", "Bearer "+authorization)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	cases := []struct {
		name, method, token, body string
		want                      int
	}{
		{"admin reads", http.MethodGet, admin, "", http.StatusOK},
		{"anonymous", http.MethodGet, "", "", http.StatusUnauthorized},
		{"unknown token", http.MethodGet, "rbl_pat_" + strings.Repeat("a", 52), "", http.StatusUnauthorized},
		{"editor may not change the schema", http.MethodPost, editor, `{"handle":"articles","name":"Articles","schema":{"type":"object"}}`, http.StatusForbidden},
	}
	for _, c := range cases {
		if got := status(c.method, c.token, c.body); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	db.Close()
	if got := status(http.MethodGet, admin, ""); got != http.StatusInternalServerError {
		t.Errorf("token store down: %d, want 500", got)
	}
}

// Without a principal, the authorizer answers the API's "unauthenticated", which becomes a 401.
func TestAuthorizerWithoutAPrincipal(t *testing.T) {
	err := server.Authorizer().Authorize(t.Context(), capability.Permission{Resource: "schema", Action: capability.Read})
	if !errors.Is(err, api.ErrUnauthenticated) {
		t.Fatalf("Authorize() = %v, want api.ErrUnauthenticated", err)
	}
}

// userToken creates a user with one role and returns a personal token of theirs.
func userToken(t *testing.T, store *authpg.Store, perms *permission.Service, tokens *auth.Service, email, role string, kind ...auth.Kind) string {
	t.Helper()
	ctx := t.Context()
	id, err := store.CreateUser(ctx, email, email)
	if err != nil {
		t.Fatal(err)
	}
	r, err := store.RoleByHandle(ctx, role)
	if err != nil {
		t.Fatal(err)
	}
	event := audit.New(ctx, audit.Actor{Kind: audit.User, ID: id}, "users.roles", id)
	if err := store.SetUserRoles(ctx, id, []int64{r.ID}, event); err != nil {
		t.Fatal(err)
	}
	set, err := perms.For(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	_, secret, err := tokens.CreateToken(ctx, auth.UserPrincipal(id, set), auth.NewToken{
		Kind: append(kind, auth.Personal)[0], Name: "test", ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	return secret.Reveal()
}

// F-IA-03, ADR-0045: /mcp has its own handler, ahead of authentication and of the site.
func TestMCPRoute(t *testing.T) {
	teapot := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := server.Handler(server.Config{MCP: teapot, Site: http.NotFoundHandler(), Authenticate: server.Authentication(nil)})
	for path, want := range map[string]int{"/mcp": http.StatusTeapot, "/mcpx": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, nil))
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", path, rec.Code, want)
		}
	}
}
