package api_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

// The palette runs capabilities (F-RECH-01, F-IA-06, ADR 0056), with real tokens (ADR 0013). A sensitive
// zone: the palette must never do what the caller could not do through the API.

const (
	listPalette = "/api/v1/palette/capabilities"
	runPalette  = "/api/v1/palette/run"
)

// auditCounter counts the audit lines of an action.
func auditCounter(t *testing.T, db *database.Pool) func(action string) int {
	return func(action string) (n int) {
		t.Helper()
		if err := db.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE action = $1`, action).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
}

// personMaker makes a user whose role holds the permissions (each "entries:news.read" with its scope, "all"
// or "own"), and returns the secret of a personal API token of theirs.
func personMaker(t *testing.T, db *database.Pool, store *authpg.Store, permissions *permission.Service, tokens *auth.Service) func(string, map[string]string) string {
	return func(handle string, grants map[string]string) string {
		t.Helper()
		ctx := t.Context()
		var role int64
		if err := db.QueryRow(ctx, `INSERT INTO roles (handle, name) VALUES ($1, $1) RETURNING id`, handle).Scan(&role); err != nil {
			t.Fatal(err)
		}
		for name, scope := range grants {
			if _, err := db.Exec(ctx, `INSERT INTO permissions (role_id, permission, scope) VALUES ($1, $2, $3)`, role, name, scope); err != nil {
				t.Fatal(err)
			}
		}
		id, err := store.CreateUser(ctx, handle+"@example.com", handle)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SetUserRoles(ctx, id, []int64{role}, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: id}, Action: "users.roles"}); err != nil {
			t.Fatal(err)
		}
		set, err := permissions.For(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		_, secret, err := tokens.CreateToken(ctx, auth.UserPrincipal(id, set), auth.NewToken{Kind: auth.Personal, Name: handle, ExpiresAt: time.Now().Add(time.Hour)})
		if err != nil {
			t.Fatalf("CreateToken(%s) = %v", handle, err)
		}
		return secret.Reveal()
	}
}

func (p *publisher) run(token, capability, input string, confirm bool) response {
	p.t.Helper()
	body := `{"capability": "` + capability + `", "input": ` + input
	if confirm {
		body += `, "confirm": true`
	}
	return p.send(token, http.MethodPost, runPalette, body+`}`)
}

func (p *publisher) offered(token, query string) []string {
	p.t.Helper()
	r := p.send(token, http.MethodGet, listPalette+query, "")
	if r.status != http.StatusOK {
		p.t.Fatalf("GET %s = %d %v", listPalette+query, r.status, r.body)
	}
	var ids []string
	for _, c := range r.body["capabilities"].([]any) {
		ids = append(ids, c.(map[string]any)["id"].(string))
	}
	return ids
}

func idOf(entry string) string { return entry[len(newsPath)+1:] }

func TestPaletteListsWhatTheCallerMayRun(t *testing.T) {
	p := newPublisher(t, nil)
	admin := p.offered(p.admin, "")
	for _, want := range []string{"news.publish", "news.trash", "news.duplicate", "news.submit", "news.listRevisions"} {
		if !slices.Contains(admin, want) {
			t.Errorf("the administrator is not offered %s: %v", want, admin)
		}
	}
	for _, never := range []string{"news.autosave", "news.reorder"} { // not exposed to the palette
		if slices.Contains(admin, never) {
			t.Errorf("the palette offers %s", never)
		}
	}
	for _, c := range p.send(p.admin, http.MethodGet, listPalette+"?collection=news", "").body["capabilities"].([]any) {
		c := c.(map[string]any)
		destructive := slices.Contains([]string{"news.unpublish", "news.archive", "news.trash", "news.restoreRevision"}, c["id"].(string))
		if c["destructive"] != destructive || c["collection"] != "news" || c["required"] == nil {
			t.Errorf("%v: destructive = %v, want %v", c["id"], c["destructive"], destructive)
		}
	}
	if got := p.offered(p.admin, "?collection=other"); len(got) != 0 {
		t.Errorf("a collection that does not exist offers %v", got)
	}
}

func TestPaletteListsLessForLessPrivilegedCallers(t *testing.T) {
	p := newPublisher(t, nil)
	editor := p.person("writer", map[string]string{"entries:news.read": "all", "entries:news.create": "all", "entries:news.update": "all"})
	got := p.offered(editor, "")
	for _, refused := range []string{"news.publish", "news.unpublish", "news.schedule", "news.trash", "news.cancelSchedule"} {
		if slices.Contains(got, refused) {
			t.Errorf("an editor without publish or delete is offered %s", refused)
		}
	}
	for _, allowed := range []string{"news.submit", "news.duplicate", "news.archive"} {
		if !slices.Contains(got, allowed) {
			t.Errorf("an editor is not offered %s: %v", allowed, got)
		}
	}
	reader := p.person("reader", map[string]string{"entries:news.read": "all"})
	if got := p.offered(reader, ""); !slices.Equal(got, []string{"news.compareRevisions", "news.listRevisions"}) {
		t.Errorf("a reader is offered %v, want the two reads", got)
	}
	nobody := p.person("nobody", map[string]string{"assets.read": "all"})
	if got := p.offered(nobody, ""); len(got) != 0 {
		t.Errorf("someone with no content permission is offered %v", got)
	}
	if got := p.offered(p.agent, ""); len(got) != 0 {
		t.Errorf("a site agent is offered %v", got)
	}
	p.expect("", http.MethodGet, listPalette, "", http.StatusUnauthorized)
}

func TestPaletteRunsTheWorkflowWithTheAuditLog(t *testing.T) {
	p := newPublisher(t, nil)
	entry := p.create("a", "One")
	id := `{"id": "` + idOf(entry) + `"`

	got := p.run(p.admin, "news.submit", id+`}`, false)
	if got.status != http.StatusOK || got.body["result"].(map[string]any)["status"] != "in_review" {
		t.Fatalf("submit = %d %v", got.status, got.body)
	}
	// What is online needs the approved revision, as in the API.
	if r := p.run(p.admin, "news.publish", id+`}`, false); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("publish without a revision = %d, want 422", r.status)
	}
	if r := p.run(p.admin, "news.publish", id+`, "revision": 99}`, false); r.status != http.StatusConflict {
		t.Fatalf("publish of a revision the person did not read = %d, want 409", r.status)
	}
	published := p.run(p.admin, "news.publish", id+`, "revision": 1}`, false)
	if published.status != http.StatusOK || published.body["result"].(map[string]any)["status"] != "published" {
		t.Fatalf("publish = %d %v", published.status, published.body)
	}
	if got := p.audited("entries.publish"); got != 1 {
		t.Errorf("entries.publish lines in the audit log = %d, want 1", got)
	}
	// The same entry as the API sees it.
	if r := p.expect(p.admin, http.MethodGet, entry, "", http.StatusOK); r["status"] != "published" {
		t.Errorf("the API reads status %v", r["status"])
	}
	if r := p.run(p.admin, "news.listRevisions", id+`}`, false); r.status != http.StatusOK || len(r.body["result"].(map[string]any)["revisions"].([]any)) == 0 {
		t.Errorf("listRevisions = %d %v", r.status, r.body)
	}
	if r := p.run(p.admin, "news.submit", `null`, false); r.status != http.StatusUnprocessableEntity {
		t.Errorf("a null input = %d, want 422 (the id is required)", r.status)
	}
}

func TestPaletteAsksToConfirmWhatIsDestructive(t *testing.T) {
	p := newPublisher(t, nil)
	entry := p.create("a", "One")
	id := `{"id": "` + idOf(entry) + `"`
	p.expect(p.admin, http.MethodPost, entry+"/publish", `{"revision": 1}`, http.StatusOK)

	for _, name := range []string{"news.unpublish", "news.archive", "news.trash"} {
		r := p.run(p.admin, name, id+`}`, false)
		expectProblem(t, r, http.StatusUnprocessableEntity, "validation_failed")
		if pointers(r.problem)["/confirm"] != "confirmation_required" {
			t.Errorf("%s asked no confirmation: %+v", name, r.problem)
		}
		if p.expect(p.admin, http.MethodGet, entry, "", http.StatusOK)["status"] != "published" {
			t.Fatalf("%s changed the entry without a confirmation", name)
		}
	}
	// Who may not do it is told so, before being asked to confirm.
	editor := p.person("writer", map[string]string{"entries:news.read": "all", "entries:news.update": "all"})
	expectProblem(t, p.run(editor, "news.trash", id+`}`, false), http.StatusForbidden, "forbidden")

	if r := p.run(p.admin, "news.unpublish", id+`}`, true); r.status != http.StatusOK || r.body["result"].(map[string]any)["status"] != "draft" {
		t.Fatalf("confirmed unpublish = %d %v", r.status, r.body)
	}
	if r := p.run(p.admin, "news.trash", id+`}`, true); r.status != http.StatusOK || r.body["result"].(map[string]any)["trashed"] != true {
		t.Fatalf("confirmed trash = %d %v", r.status, r.body)
	}
	p.expect(p.admin, http.MethodGet, entry, "", http.StatusNotFound)
	if got := p.audited("entries.delete"); got != 1 {
		t.Errorf("entries.delete lines in the audit log = %d, want 1", got)
	}
	expectProblem(t, p.run(p.admin, "news.trash", id+`}`, true), http.StatusNotFound, "not_found")
}

func TestPaletteRefusesWhatTheCallerMayNotDo(t *testing.T) {
	p := newPublisher(t, nil)
	entry := p.create("a", "One")
	id := `{"id": "` + idOf(entry) + `", "revision": 1}`
	editor := p.person("writer", map[string]string{"entries:news.read": "all", "entries:news.create": "all", "entries:news.update": "all"})
	reader := p.person("reader", map[string]string{"entries:news.read": "all"})
	elsewhere := p.person("elsewhere", map[string]string{"entries:other.read": "all", "entries:other.publish": "all", "entries:other.delete": "all"})
	refusals := p.refusals()

	for who, token := range map[string]string{"an editor": editor, "a reader": reader, "a publisher of another collection": elsewhere, "a site agent": p.agent, "a public token": p.public} {
		for _, name := range []string{"news.publish", "news.unpublish", "news.schedule", "news.trash"} {
			if r := p.run(token, name, id, true); r.status != http.StatusForbidden {
				t.Errorf("%s ran %s: %d %v", who, name, r.status, r.body)
			}
		}
	}
	for _, name := range []string{"news.submit", "news.duplicate", "news.archive", "news.restoreRevision"} {
		if r := p.run(reader, name, id, true); r.status != http.StatusForbidden {
			t.Errorf("a reader ran %s: %d", name, r.status)
		}
	}
	// A refused read answers as if the target did not exist (ADR 0011).
	if r := p.run(nobodyToken(p), "news.listRevisions", id, false); r.status != http.StatusNotFound {
		t.Errorf("a refused read = %d, want 404", r.status)
	}
	// The refused attempts to put content online are in the audit log, as they are through the API.
	if got := p.refusals() - refusals; got != 15 {
		t.Errorf("refusals recorded = %d, want 15 (publish, unpublish and schedule by five callers)", got)
	}
	if got := p.expect(p.admin, http.MethodGet, entry, "", http.StatusOK); got["status"] != "draft" || got["revision"] != 1.0 {
		t.Fatalf("refused calls changed the entry: %v", got)
	}
	if got := p.expect(p.admin, http.MethodGet, newsPath, "", http.StatusOK)["entries"].([]any); len(got) != 1 {
		t.Fatalf("a refused duplicate or trash changed the list: %d entries", len(got))
	}

	// Unknown, not exposed to the palette, or malformed.
	expectProblem(t, p.run(p.admin, "news.nope", id, false), http.StatusNotFound, "not_found")
	expectProblem(t, p.run(p.admin, "news.autosave", `{"id": "x", "data": {}}`, false), http.StatusNotFound, "not_found")
	p.expect(p.admin, http.MethodPost, runPalette, `{}`, http.StatusUnprocessableEntity)
	p.expect("", http.MethodPost, runPalette, `{"capability": "news.publish"}`, http.StatusUnauthorized)
}

func nobodyToken(p *publisher) string {
	return p.person("nobody", map[string]string{"assets.read": "all"})
}

// ADR 0013: an own scope reaches the caller's own entries, from the palette as from the API.
func TestPaletteHonoursTheOwnScope(t *testing.T) {
	p := newPublisher(t, nil)
	theirs := p.create("theirs", "Not mine")
	own := map[string]string{"entries:news.read": "own", "entries:news.create": "own", "entries:news.update": "own", "entries:news.delete": "own", "entries:news.publish": "own"}
	author := p.person("author", own)
	other := p.person("other", own)
	mine := newsPath + "/" + p.expect(author, http.MethodPost, newsPath, `{"slug": "mine", "data": {"title": "Mine"}}`, http.StatusCreated)["id"].(string)

	for _, name := range []string{"news.submit", "news.duplicate", "news.archive", "news.trash", "news.publish", "news.listRevisions"} {
		for _, entry := range []string{theirs, mine} { // the administrator's and the author's, for someone else
			r := p.run(other, name, `{"id": "`+idOf(entry)+`", "revision": 1}`, true)
			if r.status < 400 {
				t.Errorf("an own scope ran %s on %s: %d %v", name, entry, r.status, r.body)
			}
		}
		if r := p.run(author, name, `{"id": "`+idOf(theirs)+`", "revision": 1}`, true); r.status < 400 {
			t.Errorf("the author ran %s on an entry that is not theirs: %d %v", name, r.status, r.body)
		}
	}
	for _, entry := range []string{theirs, mine} {
		if got := p.expect(p.admin, http.MethodGet, entry, "", http.StatusOK); got["status"] != "draft" || got["revision"] != 1.0 {
			t.Fatalf("a refused call changed %s: %v", entry, got)
		}
	}
	if got := p.expect(p.admin, http.MethodGet, newsPath, "", http.StatusOK)["entries"].([]any); len(got) != 2 {
		t.Fatalf("a refused duplicate changed the list: %d entries", len(got))
	}
	p.mayDoTheirOwn(author, mine)
}

func (p *publisher) mayDoTheirOwn(author, mine string) {
	p.t.Helper()
	t := p.t
	// Their own entry, they may.
	if r := p.run(author, "news.duplicate", `{"id": "`+idOf(mine)+`"}`, false); r.status != http.StatusOK {
		t.Fatalf("the author duplicates their entry: %d %v", r.status, r.body)
	}
	if r := p.run(author, "news.publish", `{"id": "`+idOf(mine)+`", "revision": 1}`, false); r.status != http.StatusOK {
		t.Fatalf("the author publishes their entry: %d %v", r.status, r.body)
	}
	if r := p.run(author, "news.trash", `{"id": "`+idOf(mine)+`"}`, true); r.status != http.StatusOK {
		t.Fatalf("the author trashes their entry: %d %v", r.status, r.body)
	}
}

// The palette's own routes answer 404 on a server that serves no capabilities.
func TestPaletteIsAbsentWithoutCapabilities(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: api.AllowAll{}})
	expectProblem(t, call(t, h, http.MethodGet, listPalette, ""), http.StatusNotFound, "not_found")
	expectProblem(t, call(t, h, http.MethodPost, runPalette, `{"capability": "news.publish"}`), http.StatusNotFound, "not_found")
}

type fakeCapabilities struct {
	registry *capability.Registry
	err      error
}

func (f fakeCapabilities) Registry(context.Context) (*capability.Registry, error) {
	return f.registry, f.err
}

// A request nobody authenticated is 401 whatever the registry holds, and a registry that cannot be built
// is an internal error that tells nothing.
func TestPaletteWithoutAnActorOrARegistry(t *testing.T) {
	registry := capability.NewRegistry()
	err := registry.Register(capability.New[struct{}, struct{}]("news.touch", "entries:news.update").
		Title("Touch").Description("Touch an entry.").Input(`{"type": "object"}`).Output(`{"type": "object"}`).
		Expose(capability.Palette).Handle(func(context.Context, struct{}) (struct{}, error) { return struct{}{}, nil }))
	if err != nil {
		t.Fatal(err)
	}
	denied := newServer(t, server.Config{Capabilities: fakeCapabilities{registry: registry}}) // no Authorizer: deny all
	expectProblem(t, call(t, denied, http.MethodGet, listPalette, ""), http.StatusUnauthorized, "unauthenticated")
	expectProblem(t, call(t, denied, http.MethodPost, runPalette, `{"capability": "news.touch"}`), http.StatusUnauthorized, "unauthenticated")

	broken := newServer(t, server.Config{Authorizer: api.AllowAll{}, Capabilities: fakeCapabilities{err: errors.New("no database")}})
	expectProblem(t, call(t, broken, http.MethodGet, listPalette, ""), http.StatusInternalServerError, "internal_error")
	expectProblem(t, call(t, broken, http.MethodPost, runPalette, `{"capability": "news.touch"}`), http.StatusInternalServerError, "internal_error")

	open := newServer(t, server.Config{Authorizer: api.AllowAll{}, Capabilities: fakeCapabilities{registry: registry}})
	if r := call(t, open, http.MethodPost, runPalette, `{"capability": "news.touch"}`); r.status != http.StatusOK {
		t.Fatalf("an open server runs the capability: %d %v", r.status, r.body)
	}
}
