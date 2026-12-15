package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

// F-EDIT-05, F-EDIT-02, ADR 0080: through the real server, two people share an entry and a template.
func TestPeopleEditTogetherAndStartFromTemplates(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	cfg, closeSite, err := assemble(t.Context(), env(nil), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	person := func(email string) *person {
		var printed bytes.Buffer
		if err := createAdmin(t.Context(), []string{email}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
			t.Fatal(err)
		}
		p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
		p.signInWithoutTheme()
		return p
	}
	ana, ben := person("ana@example.com"), person("ben@example.com")

	ana.admin(http.MethodPost, "/collections", `{"handle": "articles", "name": "Articles", "schema": {"type": "object", "required": ["title"],
		"properties": {"title": {"type": "string"}, "body": {"type": "object"}}}}`, http.StatusCreated)
	const band = `{"type": "section", "attrs": {"id": "band", "locked": true}, "content": []}`
	entries := "/collections/articles/entries"
	made := ana.admin(http.MethodPost, entries, `{"slug": "hello", "data": {"title": "Hello", "body": {"type": "doc", "content": [`+band+`]}}}`, http.StatusCreated)
	entry := entries + "/" + made["id"].(string)

	// The first window holds the lock; the second person is told who, and takes it over. Saving never asks.
	lock := "/admin" + entry + "/lock"
	if got := ana.admin(http.MethodPost, lock, `{"tab": "ana-window-1"}`, http.StatusOK); got["held"] != true || got["holder"] != nil {
		t.Fatalf("Ana's claim = %v", got)
	}
	got := ben.admin(http.MethodPost, lock, `{"tab": "ben-window-1"}`, http.StatusOK)
	if holder, _ := got["holder"].(map[string]any); got["held"] != false || holder["name"] != "ana@example.com" || holder["you"] != false {
		t.Fatalf("Ben's claim = %v", got)
	}
	ben.admin(http.MethodPut, entry, `{"revision": 1, "data": {"title": "Edited by Ben", "body": {"type": "doc", "content": []}}}`, http.StatusOK)
	if got := ben.admin(http.MethodPost, lock+"/take", `{"tab": "ben-window-1"}`, http.StatusOK); got["held"] != true {
		t.Fatalf("take = %v", got)
	}
	if got := ana.admin(http.MethodPost, lock, `{"tab": "ana-window-1"}`, http.StatusOK); got["held"] != false {
		t.Fatalf("Ana after the take-over = %v", got)
	}
	ben.admin(http.MethodDelete, lock, `{"tab": "ben-window-1"}`, http.StatusNoContent)
	ana.admin(http.MethodPost, lock, `{"tab": "bad tab"}`, http.StatusUnprocessableEntity)
	ana.admin(http.MethodPost, "/admin/collections/articles/entries/00000000-0000-0000-0000-000000000000/lock", `{"tab": "ana-window-1"}`, http.StatusNotFound)

	// An entry is saved as a template, and listed with the ones that ship.
	ana.admin(http.MethodPost, "/admin/collections/articles/templates", `{"entry": "`+made["id"].(string)+`", "name": "Weekly", "description": "Every week"}`, http.StatusOK)
	ana.admin(http.MethodPost, "/admin/collections/articles/templates", `{"entry": "`+made["id"].(string)+`", "name": "weekly"}`, http.StatusConflict)
	listed := ben.admin(http.MethodGet, "/admin/collections/articles/templates", "", http.StatusOK)
	all := listed["templates"].([]any)
	if len(all) != 4 || listed["can_manage"] != true || all[3].(map[string]any)["name"] != "Weekly" {
		t.Fatalf("templates = %v", listed)
	}
	ben.admin(http.MethodGet, "/admin/collections/missing/templates", "", http.StatusNotFound)
	ben.admin(http.MethodDelete, "/admin/templates/"+all[3].(map[string]any)["id"].(string), "", http.StatusNoContent)
	ben.admin(http.MethodDelete, "/admin/templates/nope", "", http.StatusNotFound)
}

// anEditor signs in a person with the editor role, who does not hold templates.manage.
func anEditor(t *testing.T, db *database.Pool, url string) *person {
	t.Helper()
	ctx := t.Context()
	store := authpg.NewStore(db)
	perms := permission.NewService(store)
	id, err := store.CreateUser(ctx, "eve@example.com", "Eve")
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.RoleByHandle(ctx, "editor")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetUserRoles(ctx, id, []int64{role.ID}, audit.New(ctx, audit.Actor{Kind: audit.User, ID: id}, "users.roles", id)); err != nil {
		t.Fatal(err)
	}
	set, err := perms.For(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	_, secret, err := auth.NewService(store, perms).CreateToken(ctx, auth.UserPrincipal(id, set),
		auth.NewToken{Kind: auth.Personal, Name: "editor", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: url, token: secret.Reveal()}
	p.signInWithoutTheme()
	return p
}

// F-EDIT-02, ADR 0080: an editor works on a page that came from a template, the way the editor writes it,
// and meets the locks that bind a role without templates.manage.
func TestAnEditorMeetsTheLocksOfATemplate(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	cfg, closeSite, err := assemble(t.Context(), env(nil), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	if err := createAdmin(t.Context(), []string{"root@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	admin := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	admin.signInWithoutTheme()
	eve := anEditor(t, db, site.URL)

	admin.admin(http.MethodPost, "/collections", `{"handle": "pages", "name": "Pages", "schema": {"type": "object", "required": ["title"],
		"properties": {"title": {"type": "string"}, "body": {"type": "object"}}}}`, http.StatusCreated)
	const section = `{"type": "section", "attrs": {"id": "band", "locked": true}, "content": [{"type": "paragraph", "attrs": {"id": "p1"}, "content": [{"type": "text", "text": "%s"}]}]}`
	page := func(intro, band string) string {
		return `{"title": "T", "body": {"type": "doc", "content": [{"type": "paragraph", "attrs": {"id": "i"}, "content": [{"type": "text", "text": "` + intro + `"}]}, ` +
			strings.Replace(section, "%s", band, 1) + `]}}`
	}
	made := eve.admin(http.MethodPost, "/collections/pages/entries", `{"slug": "landing", "data": `+page("Intro", "Fixed")+`}`, http.StatusCreated)
	entry := "/collections/pages/entries/" + made["id"].(string)

	// What the editor writes of the same page: every attribute of every node, an id on the blocks that had none.
	written := `{"title": "T", "body": {"type": "doc", "content": [
		{"type": "paragraph", "attrs": {"id": "i", "style": null, "align": null, "textAlign": null, "locked": false}, "content": [{"type": "text", "text": "Edited intro"}]},
		{"type": "section", "attrs": {"id": "band", "locked": true, "style": null, "align": null, "anchor": null, "className": null}, "content": [
			{"type": "paragraph", "attrs": {"id": "made-by-the-editor", "style": null, "align": null, "textAlign": null, "locked": false}, "content": [{"type": "text", "text": "Fixed"}]}]}]}}`
	eve.admin(http.MethodPut, entry, `{"revision": 1, "data": `+written+`}`, http.StatusOK)
	eve.admin(http.MethodPut, entry, `{"revision": 2, "data": `+page("Intro", "Changed")+`}`, http.StatusForbidden)
	eve.admin(http.MethodPut, entry, `{"revision": 2, "data": `+strings.Replace(page("Intro", "Fixed"), `"locked": true`, `"locked": false`, 1)+`}`, http.StatusForbidden)
	// The administrator, who holds templates.manage, may change the band.
	admin.admin(http.MethodPut, entry, `{"revision": 2, "data": `+page("Intro", "Changed")+`}`, http.StatusOK)

	eve.admin(http.MethodPost, "/admin/collections/pages/templates", `{"entry": "`+made["id"].(string)+`", "name": "Mine"}`, http.StatusForbidden)
	listed := eve.admin(http.MethodGet, "/admin/collections/pages/templates", "", http.StatusOK)
	if listed["can_manage"] != false || len(listed["templates"].([]any)) != 3 {
		t.Errorf("an editor's list = %v", listed)
	}
	eve.admin(http.MethodPost, "/admin"+entry+"/lock", `{"tab": "eve-window-1"}`, http.StatusOK)

	// ADR 0080: Eve is limited to her own entries. The administrator's entry is not there for her, whatever she does
	// with its lock, and it says no more than an id that does not exist.
	others := admin.admin(http.MethodPost, "/collections/pages/entries", `{"slug": "admins", "data": `+page("Intro", "Fixed")+`}`, http.StatusCreated)
	theirs := "/admin/collections/pages/entries/" + others["id"].(string) + "/lock"
	admin.admin(http.MethodPost, theirs, `{"tab": "root-window-1"}`, http.StatusOK)
	for _, call := range []struct{ method, path string }{{http.MethodPost, theirs}, {http.MethodPost, theirs + "/take"}, {http.MethodDelete, theirs}} {
		eve.admin(call.method, call.path, `{"tab": "eve-window-1"}`, http.StatusNotFound)
	}
	eve.admin(http.MethodPost, "/admin/collections/pages/entries/00000000-0000-0000-0000-000000000000/lock", `{"tab": "eve-window-1"}`, http.StatusNotFound)
	// Root still has it, and learns of no one else.
	if got := admin.admin(http.MethodPost, theirs, `{"tab": "root-window-1"}`, http.StatusOK); got["held"] != true {
		t.Errorf("the administrator's lock after Eve's calls = %v", got)
	}
}
