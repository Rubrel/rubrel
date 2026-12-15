package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/entrycapability"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/styles"
)

// The publication workflow over HTTP (F-EDIT-03, F-EDIT-04, ADR 0044), with real tokens (ADR 0013).

const newsPath = "/api/v1/collections/news/entries"

// publisher is a server with a person's token, an agent's and a public read one.
type publisher struct {
	t                    *testing.T
	handler              http.Handler
	service              *content.Service
	admin, agent, public string
	// exec arranges what no route does.
	exec func(statement string)
	// refusals counts the refused attempts in the audit log.
	refusals func() int
	// audited counts the audit lines of an action.
	audited func(action string) int
	// person makes a user whose role holds the permissions (each "entries:news.read" with its scope,
	// "all" or "own") and returns the token of a personal API token.
	person func(handle string, grants map[string]string) string
}

func newPublisher(t *testing.T, config *styles.Config) *publisher {
	t.Helper()
	db := testDB(t)
	ctx := t.Context()
	store := authpg.NewStore(db)
	permissions := permission.NewService(store)
	tokens := auth.NewService(store, permissions)

	// user creates a user with a role, and returns the principal of their session.
	user := func(email, role string) *auth.Principal {
		id, err := store.CreateUser(ctx, email, email)
		if err != nil {
			t.Fatal(err)
		}
		r, err := store.RoleByHandle(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SetUserRoles(ctx, id, []int64{r.ID}, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: id}, Action: "users.roles"}); err != nil {
			t.Fatal(err)
		}
		set, err := permissions.For(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return auth.UserPrincipal(id, set)
	}
	// The agent's role is granted everything on news, publish and delete included: the token and the
	// service must still refuse them (ADR 0016).
	if _, err := db.Exec(ctx, `INSERT INTO permissions (role_id, permission, scope)
		SELECT r.id, 'entries:news.' || a, 'all' FROM roles r, unnest(ARRAY['read', 'create', 'update', 'publish', 'delete']) a
		WHERE r.handle = 'ai_agent'`); err != nil {
		t.Fatal(err)
	}
	admin := user("admin@example.com", "technical_admin")
	bot := user("bot@example.com", "ai_agent")
	token := func(req auth.NewToken) string {
		req.Name, req.ExpiresAt = string(req.Kind), time.Now().Add(time.Hour)
		_, secret, err := tokens.CreateToken(ctx, admin, req)
		if err != nil {
			t.Fatalf("CreateToken(%s) = %v", req.Kind, err)
		}
		return secret.Reveal()
	}
	service := content.NewService(postgres.NewRepository(db), content.WithRefusalLog(store))
	p := &publisher{t: t, refusals: func() (n int) {
		if err := db.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE detail->>'outcome' = 'refused'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}, audited: auditCounter(t, db), exec: func(statement string) {
		if _, err := db.Exec(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}, service: service, handler: server.Handler(server.Config{
		Content:      service,
		Authenticate: server.Authentication(tokens), Authorizer: server.Authorizer(), Styles: config,
		Capabilities: &entrycapability.Catalog{Content: service, Workflow: service, Styles: config},
	})}
	p.person = personMaker(t, db, store, permissions, tokens)
	p.admin = token(auth.NewToken{Kind: auth.Personal})
	p.agent = token(auth.NewToken{Kind: auth.Agent, OwnerID: bot.UserID()})
	p.public = token(auth.NewToken{Kind: auth.PublicRead})
	const news = `{"handle": "news", "name": "News", "schema": {"type": "object", "properties": {"title": {"type": "string"}, "body": {"type": "object"}}}}`
	p.expect(p.admin, http.MethodPost, "/api/v1/collections", news, http.StatusCreated)
	return p
}

func (p *publisher) send(token, method, target, body string) response {
	p.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return serve(p.t, p.handler, req)
}

func (p *publisher) expect(token, method, target, body string, status int) map[string]any {
	p.t.Helper()
	r := p.send(token, method, target, body)
	if r.status != status {
		p.t.Fatalf("%s %s %s = %d %v, want %d", method, target, body, r.status, r.body, status)
	}
	return r.body
}

// create makes a draft and returns its path.
func (p *publisher) create(slug, title string) string {
	p.t.Helper()
	body := p.expect(p.admin, http.MethodPost, newsPath, `{"slug": "`+slug+`", "data": {"title": "`+title+`"}}`, http.StatusCreated)
	return newsPath + "/" + body["id"].(string)
}

func titleOf(body map[string]any) any { return body["data"].(map[string]any)["title"] }

func TestAgentsAndPublicTokensCannotPublishOrSeeDrafts(t *testing.T) {
	p := newPublisher(t, nil)
	entry := p.create("a", "Human")
	p.expect(p.admin, http.MethodPost, entry+"/publish", `{"revision": 1}`, http.StatusOK)
	p.expect(p.agent, http.MethodPut, entry, `{"data": {"title": "Agent"}}`, http.StatusOK)
	p.expect(p.agent, http.MethodPost, entry+"/submit", `{"revision": 2}`, http.StatusOK)
	later := time.Now().Add(time.Hour).Format(time.RFC3339)
	for _, attempt := range [][3]string{
		{http.MethodPost, "/publish", `{"revision": 2}`},
		{http.MethodPost, "/schedule", `{"revision": 2, "publish_at": "` + later + `"}`},
		{http.MethodPost, "/unpublish", ""},
		{http.MethodDelete, "/schedule", ""},
		{http.MethodPost, "/archive", ""},
		{http.MethodDelete, "", ""},
	} {
		p.expect(p.agent, attempt[0], entry+attempt[1], attempt[2], http.StatusForbidden)
	}
	// ADR 0013: the attempts to publish are in the audit log. Publish, schedule, unpublish and cancel are
	// refused at the door, archiving an online entry by the service.
	if got := p.refusals(); got != 5 {
		t.Errorf("refusals in the audit log = %d, want 5", got)
	}
	p.expect("", http.MethodPost, entry+"/publish", `{"revision": 2}`, http.StatusUnauthorized)
	if got := p.refusals(); got != 5 {
		t.Errorf("an anonymous attempt is in the audit log: %d refusals, want 5", got)
	}
	// The person approves what they read, revision 1: the agent's edit does not ride along.
	p.expect(p.admin, http.MethodPost, entry+"/publish", `{"revision": 1}`, http.StatusConflict)
	p.expect(p.admin, http.MethodPost, entry+"/publish", "", http.StatusBadRequest)

	// The public token reads the published copy, and nothing of the working one.
	p.create("b", "Secret draft")
	list := p.expect(p.public, http.MethodGet, newsPath, "", http.StatusOK)["entries"].([]any)
	if len(list) != 1 || titleOf(list[0].(map[string]any)) != "Human" {
		t.Fatalf("public list = %v", list)
	}
	p.expect(p.admin, http.MethodPost, entry+"/unpublish", `{"unpublish_at": "`+later+`"}`, http.StatusOK)
	if got := p.expect(p.public, http.MethodGet, entry, "", http.StatusOK); titleOf(got) != "Human" || got["status"] != "published" || got["unpublish_at"] != nil {
		t.Fatalf("public read = %v", got)
	}
	for _, path := range []string{"/revisions", "/revisions/1", "/revisions/1/diff"} {
		p.expect(p.public, http.MethodGet, entry+path, "", http.StatusNotFound)
	}
	p.expect(p.public, http.MethodPost, entry+"/preview", "", http.StatusNotFound)
	p.expect(p.public, http.MethodPost, entry+"/publish", `{"revision": 1}`, http.StatusForbidden)
}

func TestWorkflowRoutes(t *testing.T) {
	p := newPublisher(t, nil)
	entry := p.create("a", "One")
	later := func(hours int) string { return time.Now().Add(time.Duration(hours) * time.Hour).Format(time.RFC3339) }
	step := func(method, path, body, status string) map[string]any {
		t.Helper()
		got := p.expect(p.admin, method, entry+path, body, http.StatusOK)
		if got["status"] != status {
			t.Fatalf("%s %s = %v, want status %s", method, path, got, status)
		}
		return got
	}
	step(http.MethodPost, "/submit", "", "in_review")
	step(http.MethodPost, "/return", "", "draft")
	got := step(http.MethodPost, "/publish", `{"revision": 1, "unpublish_at": "`+later(5)+`"}`, "published")
	if got["published_revision"] != 1.0 || got["unpublish_at"] == nil || got["published_at"] == nil {
		t.Fatalf("published = %v", got)
	}
	got = step(http.MethodDelete, "/schedule", "", "published")
	if got["unpublish_at"] != nil {
		t.Fatalf("cancelled = %v", got)
	}
	got = step(http.MethodPost, "/unpublish", `{"unpublish_at": "`+later(2)+`"}`, "published")
	if got["unpublish_at"] == nil {
		t.Fatalf("planned end = %v", got)
	}
	step(http.MethodPost, "/unpublish", "", "draft")
	got = step(http.MethodPost, "/schedule", `{"revision": 1, "publish_at": "`+later(1)+`", "unpublish_at": "`+later(2)+`"}`, "scheduled")
	if got["publish_at"] == nil || got["published_revision"] != nil {
		t.Fatalf("scheduled = %v", got)
	}
	step(http.MethodPost, "/archive", "", "archived")
	step(http.MethodPost, "/unarchive", `{"revision": 1}`, "draft")

	p.expect(p.admin, http.MethodPost, entry+"/publish", `{"revision": 9}`, http.StatusConflict)
	p.expect(p.admin, http.MethodPost, entry+"/schedule", `{"revision": 1, "publish_at": "2001-01-01T00:00:00Z"}`, http.StatusUnprocessableEntity)
	p.expect(p.admin, http.MethodPost, entry+"/schedule", `{}`, http.StatusUnprocessableEntity)
	p.expect(p.admin, http.MethodPost, newsPath+"/unknown/publish", `{"revision": 1}`, http.StatusNotFound)
}

func TestRevisionRoutes(t *testing.T) {
	p := newPublisher(t, nil)
	entry := p.create("a", "One")
	p.expect(p.admin, http.MethodPost, entry+"/publish", `{"revision": 1}`, http.StatusOK)
	got := p.expect(p.admin, http.MethodPut, entry, `{"data": {"title": "Two"}}`, http.StatusOK)
	if got["revision"] != 2.0 || got["has_unpublished_changes"] != true {
		t.Fatalf("edited = %v", got)
	}
	auto := p.expect(p.admin, http.MethodPut, entry+"/autosave", `{"data": {"title": "Typing"}, "revision": 2}`, http.StatusOK)
	if auto["number"] != 3.0 || auto["reason"] != "autosave" || auto["based_on"] != 2.0 {
		t.Fatalf("autosave = %v", auto)
	}
	list := p.expect(p.admin, http.MethodGet, entry+"/revisions?page[size]=2", "", http.StatusOK)
	first := list["revisions"].([]any)[0].(map[string]any)
	next := list["page"].(map[string]any)["next"]
	if first["number"] != 3.0 || first["data"] != nil || first["author_kind"] != "token" || next != "2" {
		t.Fatalf("revisions = %v", list)
	}
	rest := p.expect(p.admin, http.MethodGet, entry+"/revisions?page[after]="+next.(string), "", http.StatusOK)
	if older := rest["revisions"].([]any); len(older) != 1 {
		t.Fatalf("older revisions = %v", rest)
	}
	if got := p.expect(p.admin, http.MethodGet, entry+"/revisions/1", "", http.StatusOK); titleOf(got) != "One" {
		t.Fatalf("revision 1 = %v", got)
	}
	diff := p.expect(p.admin, http.MethodGet, entry+"/revisions/1/diff?against=current", "", http.StatusOK)
	change := diff["changes"].([]any)[0].(map[string]any)
	if change["pointer"] != "/data/title" || change["from"] != "One" || change["to"] != "Two" {
		t.Fatalf("diff = %v", diff)
	}
	restored := p.expect(p.admin, http.MethodPost, entry+"/revisions/1/restore", "", http.StatusOK)
	if titleOf(restored) != "One" || restored["revision"] != 4.0 {
		t.Fatalf("restored = %v", restored)
	}
	for _, path := range []string{"/revisions/9", "/revisions/9/diff"} {
		p.expect(p.admin, http.MethodGet, entry+path, "", http.StatusNotFound)
	}
	p.expect(p.admin, http.MethodPost, entry+"/revisions/9/restore", "", http.StatusNotFound)
	p.expect(p.admin, http.MethodGet, entry+"/revisions?page[size]="+strconv.Itoa(1000), "", http.StatusBadRequest)
	p.expect(p.admin, http.MethodGet, newsPath+"/unknown/revisions", "", http.StatusNotFound)
	p.expect(p.admin, http.MethodGet, entry+"/revisions?page[after]=nonsense", "", http.StatusBadRequest)
	p.expect(p.admin, http.MethodPut, newsPath+"/unknown/autosave", `{"data": {}}`, http.StatusNotFound)
	p.expect(p.admin, http.MethodPut, entry+"/autosave", `{"data": [1]}`, http.StatusUnprocessableEntity)
	for _, path := range []string{"/revisions", "/revisions/1", "/revisions/1/diff"} {
		p.expect("", http.MethodGet, entry+path, "", http.StatusUnauthorized)
	}
	p.expect("", http.MethodPut, entry+"/autosave", `{"data": {}}`, http.StatusUnauthorized)
	p.expect("", http.MethodPost, entry+"/revisions/1/restore", "", http.StatusUnauthorized)
}

// ADR 0042: neither an autosave nor a restore brings in values the caller may not write.
func TestRestoreAndAutosaveKeepTheStyleGuard(t *testing.T) {
	p := newPublisher(t, theme(t))
	const custom = `{"body": {"type": "doc", "content": [{"type": "group", "attrs": {"id": "a", "style": {"spacing": {"padding": {"top": "2rem"}}}}}]}}`
	entry := p.create("a", "Plain")
	id := strings.TrimPrefix(entry, newsPath+"/")
	// Someone holding styles.manage wrote a custom value, then removed it.
	for _, data := range []string{custom, `{"title": "Plain"}`} {
		if _, err := p.service.UpdateEntry(t.Context(), content.Entry{Collection: "news", ID: id, Data: json.RawMessage(data)}); err != nil {
			t.Fatal(err)
		}
	}
	// An agent never holds styles.manage.
	p.expect(p.agent, http.MethodPost, entry+"/revisions/2/restore", "", http.StatusForbidden)
	p.expect(p.agent, http.MethodPut, entry+"/autosave", `{"data": `+custom+`}`, http.StatusForbidden)
}

// ADR 0013, F-USR-01: a hidden field does not exist for the caller, in the schema either; whoever
// manages the schema gets all of it.
func TestFieldRulesOnTheAPI(t *testing.T) {
	p := newPublisher(t, nil)
	entry := p.create("a", "Human")
	const collection = "/api/v1/collections/news"
	if all := p.expect(p.admin, http.MethodGet, collection, "", http.StatusOK); !strings.Contains(fmt.Sprint(all["schema"]), "body") {
		t.Errorf("schema of a schema manager = %v", all)
	}
	// The person now holds a role that restricts two fields; roles are read on every request.
	for _, statement := range []string{
		`INSERT INTO roles (handle, name) VALUES ('limited', 'Limited')`,
		`INSERT INTO permissions (role_id, permission, scope) SELECT r.id, g.p, 'all' FROM roles r,
			unnest(ARRAY['schema.read', 'entries:news.read', 'entries:news.update']) g(p) WHERE r.handle = 'limited'`,
		`INSERT INTO field_rules (role_id, collection, field, access) SELECT r.id, 'news', f.field, f.access FROM roles r,
			(VALUES ('body', 'hidden'), ('title', 'read_only')) f(field, access) WHERE r.handle = 'limited'`,
		`UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE handle = 'limited')
			WHERE role_id = (SELECT id FROM roles WHERE handle = 'technical_admin')`,
	} {
		p.exec(statement)
	}
	seen := p.expect(p.admin, http.MethodGet, collection, "", http.StatusOK)
	if strings.Contains(fmt.Sprint(seen), "body") || fmt.Sprint(seen["read_only_fields"]) != "[title]" {
		t.Errorf("collection of a restricted caller = %v", seen)
	}
	p.expect(p.admin, http.MethodPut, entry, `{"data": {"title": "Other"}}`, http.StatusForbidden)
}

// F-EDIT-04, ADR-0044: a save that names the revision it was edited from is not last-write-wins, and
// the admin learns what it may offer: the state of a listed entry and whether it may publish.
func TestASaveNamesTheRevisionItWasEditedFrom(t *testing.T) {
	p := newPublisher(t, nil)
	entry := p.create("a", "One")
	p.expect(p.admin, http.MethodPut, entry, `{"revision": 1, "data": {"title": "Two"}}`, http.StatusOK)
	p.expect(p.admin, http.MethodPut, entry, `{"revision": 1, "data": {"title": "Late"}}`, http.StatusConflict)
	p.expect(p.admin, http.MethodPost, entry+"/publish", `{"revision": 2}`, http.StatusOK)
	p.expect(p.admin, http.MethodPut, entry, `{"revision": 2, "data": {"title": "Three"}}`, http.StatusOK)

	list := p.expect(p.admin, http.MethodGet, newsPath+"?fields=slug,status,title", "", http.StatusOK)["entries"].([]any)
	listed := list[0].(map[string]any)
	if listed["status"] != "published" || listed["has_unpublished_changes"] != true || titleOf(listed) != "Three" {
		t.Errorf("listed = %v", listed)
	}
	collection := func(token string) map[string]any {
		return p.expect(token, http.MethodGet, "/api/v1/collections/news", "", http.StatusOK)
	}
	if got := collection(p.admin); got["can_publish"] != true {
		t.Errorf("collection of an administrator = %v", got)
	}
}
