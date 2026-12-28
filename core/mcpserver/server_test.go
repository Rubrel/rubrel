package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/entrycapability"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// Spec: F-IA-02, F-IA-03, F-IA-06, ADR-0013, ADR-0020, ADR-0045.

// recorder keeps the audit events in memory, and can be told to fail.
type recorder struct {
	mu     sync.Mutex
	events []audit.Event
	fail   func(audit.Event) bool
}

func (r *recorder) Record(_ context.Context, e audit.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail != nil && r.fail(e) {
		return errors.New("log down")
	}
	r.events = append(r.events, e)
	return nil
}

func (r *recorder) take() []audit.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.events
	r.events = nil
	return out
}

type site struct {
	t       *testing.T
	store   *authpg.Store
	perms   *permission.Service
	tokens  *auth.Service
	content *content.Service
	audit   *recorder
	cfg     Config
	url     string
}

func newSite(t *testing.T, limits Limits) *site {
	t.Helper()
	ctx := t.Context()
	db := databasetest.Open(t)
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	registry, err := blocks.Core()
	if err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, store: authpg.NewStore(db), content: content.NewService(postgres.NewRepository(db)), audit: &recorder{}}
	s.perms = permission.NewService(s.store)
	s.tokens = auth.NewService(s.store, s.perms)
	if _, err := s.content.CreateCollection(ctx, content.Collection{Handle: "articles", Name: "Articles"},
		json.RawMessage(`{"type":"object","required":["title"],"properties":{"title":{"type":"string"},"body":{"type":"object"}}}`)); err != nil {
		t.Fatal(err)
	}
	s.cfg = Config{
		Tokens: s.tokens, Audit: s.audit, Limits: limits, Version: "test",
		Capabilities:   &entrycapability.Catalog{Content: s.content, Markdown: markdown.Writer{Blocks: registry}, Workflow: s.content},
		AllowedOrigins: []string{"https://app.example"},
	}
	server := httptest.NewServer(New(s.cfg))
	t.Cleanup(server.Close)
	s.url = server.URL
	return s
}

// user creates a user with a role and returns their ID; a zero role is the technical administrator.
func (s *site) user(email string, role permission.Role) string {
	s.t.Helper()
	ctx := s.t.Context()
	id, err := s.store.CreateUser(ctx, email, email)
	if err != nil {
		s.t.Fatal(err)
	}
	var stored permission.Role
	if role.Handle == "" {
		stored, err = s.store.RoleByHandle(ctx, "technical_admin")
	} else {
		stored, err = s.store.CreateRole(ctx, role, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: id}, Action: "roles.create"})
	}
	if err != nil {
		s.t.Fatal(err)
	}
	if err := s.store.SetUserRoles(ctx, id, []int64{stored.ID}, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: id}, Action: "users.roles"}); err != nil {
		s.t.Fatal(err)
	}
	return id
}

// token creates a token of the given kind for a user with this role.
func (s *site) token(email string, role permission.Role, kind auth.Kind) string {
	s.t.Helper()
	ctx := s.t.Context()
	id := s.user(email, role)
	set, err := s.perms.For(ctx, id)
	if err != nil {
		s.t.Fatal(err)
	}
	_, secret, err := s.tokens.CreateToken(ctx, auth.UserPrincipal(id, set),
		auth.NewToken{Kind: kind, Name: "test", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		s.t.Fatal(err)
	}
	return secret.Reveal()
}

func role(handle string, scope permission.Scope, actions ...capability.Action) permission.Role {
	r := permission.Role{Handle: handle, Name: handle}
	for _, a := range actions {
		r.Grants = append(r.Grants, permission.Grant{
			Permission: capability.Permission{Resource: "entries", Qualifier: "articles", Action: a}, Scope: scope,
		})
	}
	return r
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// connect is a real MCP client on the server.
func (s *site) connect(token string) *mcp.ClientSession {
	s.t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(s.t.Context(), &mcp.StreamableClientTransport{
		Endpoint: s.url, HTTPClient: &http.Client{Transport: bearer(token)}, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = session.Close() })
	return session
}

func tools(t *testing.T, session *mcp.ClientSession) string {
	t.Helper()
	list, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if list.CacheScope != "private" {
		t.Errorf("cacheScope = %q: the list depends on the token", list.CacheScope)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	return strings.Join(names, " ")
}

// call returns the text of a tool result and whether it is an error.
func call(t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (map[string]any, bool) {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &out); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return out, result.IsError
}

// The POC criterion: an entry is read through MCP and a draft can be created, by a real client.
func TestRoundTrip(t *testing.T) {
	s := newSite(t, Limits{})
	session := s.connect(s.token("admin@example.com", permission.Role{}, auth.Personal))
	if v := session.InitializeResult().ProtocolVersion; v != "2026-07-28" {
		t.Errorf("protocol version = %s, want 2026-07-28 (ADR 0020)", v)
	}
	want := "articles.compareRevisions articles.createDraft articles.get articles.list articles.listRevisions " +
		"articles.submit articles.updateDraft site.listCollections"
	if got := tools(t, session); got != want {
		t.Fatalf("tools = %q", got)
	}
	s.audit.take()

	created, failed := call(t, session, "articles.createDraft", map[string]any{"slug": "hello", "data": map[string]any{
		"title": "Hello",
		"body": map[string]any{"type": "doc", "content": []any{map[string]any{
			"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Written by a client"}}}}},
	}})
	if failed || created["status"] != "draft" {
		t.Fatalf("created = %v", created)
	}
	id := created["id"].(string)
	events := s.audit.take()
	if len(events) != 2 || events[0].Action != "articles.createDraft" || !strings.Contains(string(events[0].Detail), "requested") ||
		events[1].Target != id || !strings.Contains(string(events[1].Detail), `"fields":["body","title"]`) ||
		!strings.Contains(string(events[1].Detail), `"ai":true`) || events[1].Actor.Kind != audit.Token {
		t.Fatalf("audit = %+v", events)
	}

	read, failed := call(t, session, "articles.get", map[string]any{"id": id})
	if failed || read["markdown"] != "Written by a client" {
		t.Fatalf("read = %v", read)
	}
	if events := s.audit.take(); len(events) != 1 || events[0].Target != id {
		t.Fatalf("audit = %+v", events)
	}
	list, _ := call(t, session, "articles.list", nil)
	if entries, _ := list["entries"].([]any); len(entries) != 1 {
		t.Fatalf("list = %v", list)
	}

	refusedCalls(t, session)
	// A new collection is a new tool, with no restart.
	if _, err := s.content.CreateCollection(t.Context(), content.Collection{Handle: "pages", Name: "Pages"}, json.RawMessage(`{"type":"object"}`)); err != nil {
		t.Fatal(err)
	}
	if got := tools(t, session); !strings.Contains(got, "pages.createDraft") {
		t.Errorf("tools = %q", got)
	}
}

// F-IA-03, ADR 0074: the media library is offered to who may read it, and a read of a file is in the log.
func TestMediaTools(t *testing.T) {
	s := newSite(t, Limits{})
	repo := media.NewMemoryRepository()
	library, err := media.NewService(repo, nil, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	s.cfg.Capabilities.(*entrycapability.Catalog).Media = library
	file, err := repo.Create(t.Context(), media.Asset{Filename: "a.pdf", Library: media.DefaultLibrary, MIMEType: "application/pdf"}, audit.Event{})
	if err != nil {
		t.Fatal(err)
	}
	reader := s.connect(s.token("reader@example.com", role("reader", permission.All, capability.Read), auth.Personal))
	if got := tools(t, reader); strings.Contains(got, "Media") {
		t.Errorf("tools without assets.read = %q", got)
	}
	session := s.connect(s.token("admin@example.com", permission.Role{}, auth.Personal))
	s.audit.take()
	if got, failed := call(t, session, "site.getMedia", map[string]any{"id": file.ID}); failed || got["filename"] != "a.pdf" {
		t.Fatalf("file = %v", got)
	}
	if events := s.audit.take(); len(events) != 1 || events[0].Action != "site.getMedia" || events[0].Target != file.ID {
		t.Fatalf("audit = %+v", events)
	}
	if got, failed := call(t, session, "site.getMedia", map[string]any{"id": "nope"}); !failed || got["code"] != "not_found" {
		t.Errorf("no such file: %v", got)
	}
}

// refusedCalls checks that each mistake comes back as the problem the API would answer (ADR 0011).
func refusedCalls(t *testing.T, session *mcp.ClientSession) {
	t.Helper()
	for name, c := range map[string]struct {
		tool string
		args map[string]any
		code string
	}{
		"invalid data":   {"articles.createDraft", map[string]any{"slug": "x", "data": map[string]any{}}, "validation_failed"},
		"a status":       {"articles.createDraft", map[string]any{"slug": "x", "data": map[string]any{}, "status": "published"}, "validation_failed"},
		"a taken slug":   {"articles.createDraft", map[string]any{"slug": "hello", "data": map[string]any{"title": "T"}}, "conflict"},
		"no such entry":  {"articles.get", map[string]any{"id": "nope"}, "not_found"},
		"too long an ID": {"articles.get", map[string]any{"id": strings.Repeat("a", 65)}, "validation_failed"},
	} {
		if got, failed := call(t, session, c.tool, c.args); !failed || got["code"] != c.code {
			t.Errorf("%s: %v, want %s", name, got, c.code)
		}
	}
}

// ADR 0013: the tools are those the token permits; the others do not exist.
func TestToolsFollowThePermissions(t *testing.T) {
	s := newSite(t, Limits{})
	cases := map[string]struct {
		role permission.Role
		kind auth.Kind
		want string
	}{
		"reader": {role("reader", permission.All, capability.Read), auth.Personal,
			"articles.compareRevisions articles.get articles.list articles.listRevisions site.listCollections"},
		"own scope": {role("own", permission.Own, capability.Read, capability.Create), auth.Personal,
			"articles.compareRevisions articles.createDraft articles.get articles.list articles.listRevisions site.listCollections"},
		"nothing": {role("nothing", permission.All), auth.Personal, ""},
	}
	for name, c := range cases {
		session := s.connect(s.token(c.role.Handle+"@example.com", c.role, c.kind))
		if got := tools(t, session); got != c.want {
			t.Errorf("%s: tools = %q, want %q", name, got, c.want)
		}
	}
	reader := s.connect(s.token("reader2@example.com", role("reader2", permission.All, capability.Read), auth.Personal))
	s.audit.take()
	if _, err := reader.CallTool(t.Context(), &mcp.CallToolParams{Name: "articles.createDraft", Arguments: map[string]any{}}); err == nil {
		t.Fatal("a tool the token may not use was called")
	}
	if events := s.audit.take(); len(events) != 1 || events[0].Action != "mcp.unknownTool" {
		t.Fatalf("audit = %+v", events)
	}
	if _, err := reader.ListPrompts(t.Context(), nil); err == nil {
		t.Error("a method outside tools was answered")
	}
}

// ADR 0016, ADR 0044: a token whose owner may publish gets no tool that takes content online or offline,
// and naming one anyway changes nothing.
func TestPublishingIsNeverATool(t *testing.T) {
	s := newSite(t, Limits{})
	session := s.connect(s.token("admin@example.com", permission.Role{}, auth.Personal))
	created, failed := call(t, session, "articles.createDraft", map[string]any{"slug": "a", "data": map[string]any{"title": "A"}})
	if failed {
		t.Fatalf("created = %v", created)
	}
	id := created["id"].(string)
	listed := tools(t, session)
	for _, name := range []string{"publish", "schedule", "unpublish", "cancelSchedule", "archive", "restoreRevision", "autosave"} {
		if strings.Contains(listed, "articles."+name) {
			t.Errorf("%s is a tool", name)
		}
		if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name: "articles." + name, Arguments: map[string]any{"id": id, "revision": 1},
		}); err == nil {
			t.Errorf("%s was called", name)
		}
	}
	entry, err := s.content.Entry(t.Context(), "articles", id)
	if err != nil || entry.Live() || entry.Status != content.Draft {
		t.Fatalf("entry = %+v %v", entry, err)
	}
	// What a token may do in the workflow: hand the draft to someone who publishes.
	if got, failed := call(t, session, "articles.submit", map[string]any{"id": id}); failed || got["status"] != "in_review" {
		t.Fatalf("submit = %v", got)
	}
}

// Whatever its owner holds, a token never publishes, deletes or manages through MCP.
func TestToolAuthorizerRefusesWhatTokensNeverHold(t *testing.T) {
	a := toolAuthorizer{auth.UserPrincipal("u", permission.Compile(permission.Role{Unrestricted: true}))}
	for _, p := range []string{"entries:articles.publish", "entries:articles.delete", "styles.manage", "users.manage", "schema.read"} {
		parsed, err := capability.ParsePermission(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Authorize(t.Context(), parsed); !errors.Is(err, capability.ErrForbidden) {
			t.Errorf("%s: %v", p, err)
		}
	}
}

// Nothing is written without its line in the audit log, and nothing is read without one either.
func TestAuditFailsClosed(t *testing.T) {
	s := newSite(t, Limits{})
	session := s.connect(s.token("admin@example.com", permission.Role{}, auth.Personal))
	draft := map[string]any{"slug": "a", "data": map[string]any{"title": "A"}}
	s.audit.fail = func(audit.Event) bool { return true }
	if got, failed := call(t, session, "articles.createDraft", draft); !failed || got["code"] != "internal_error" {
		t.Fatalf("write without a log: %v", got)
	}
	if got, failed := call(t, session, "articles.list", nil); !failed || got["code"] != "internal_error" {
		t.Fatalf("read without a log: %v", got)
	}
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "nope"}); err == nil {
		t.Fatal("unknown tool")
	}
	page, err := s.content.Entries(t.Context(), "articles", content.QueryParams{})
	if err != nil || len(page.Entries) != 0 {
		t.Fatalf("an entry was written without a log: %v %v", page.Entries, err)
	}
	// Once written, the draft is reported even if the second line fails: it has its first one.
	s.audit.fail = func(e audit.Event) bool { return strings.Contains(string(e.Detail), `"outcome":"ok"`) }
	if got, failed := call(t, session, "articles.createDraft", draft); failed {
		t.Fatalf("created = %v", got)
	}
}

func (s *site) post(token string, headers map[string]string, body string) (*http.Response, string) {
	s.t.Helper()
	req, err := http.NewRequestWithContext(s.t.Context(), http.MethodPost, s.url, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	return res, string(raw)
}

const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"old","version":"1"}}}`

// An older client is served too, statelessly: no session ID.
func TestEarlierProtocolVersion(t *testing.T) {
	s := newSite(t, Limits{})
	token := s.token("admin@example.com", permission.Role{}, auth.Personal)
	res, body := s.post(token, nil, initialize)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `"protocolVersion":"2025-11-25"`) || res.Header.Get("Mcp-Session-Id") != "" {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	res, body = s.post(token, map[string]string{"Mcp-Protocol-Version": "2025-11-25"},
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"articles.list"}}`)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `"entries":[]`) {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
}

// Origin, token and size checks, before anything runs.
func TestRequestsRefused(t *testing.T) {
	s := newSite(t, Limits{})
	token := s.token("admin@example.com", permission.Role{}, auth.Personal)
	public := s.token("public@example.com", permission.Role{}, auth.PublicRead)
	cases := map[string]struct {
		token   string
		headers map[string]string
		body    string
		want    int
	}{
		"an allowed origin": {token, map[string]string{"Origin": "https://app.example"}, initialize, http.StatusOK},
		"another origin":    {token, map[string]string{"Origin": "https://evil.example"}, initialize, http.StatusForbidden},
		"the null origin":   {token, map[string]string{"Origin": "null"}, initialize, http.StatusForbidden},
		"no token":          {"", nil, initialize, http.StatusUnauthorized},
		"not bearer":        {"", map[string]string{"Authorization": "Basic eDp5"}, initialize, http.StatusUnauthorized},
		"an unknown token":  {"rbl_pat_" + strings.Repeat("a", 52), nil, initialize, http.StatusUnauthorized},
		"a public token":    {public, nil, initialize, http.StatusForbidden},
		"an oversized body": {token, nil, `{"x":"` + strings.Repeat("a", maxBodyBytes) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for name, c := range cases {
		res, body := s.post(c.token, c.headers, c.body)
		if res.StatusCode != c.want {
			t.Errorf("%s: %d %s, want %d", name, res.StatusCode, body, c.want)
		}
		if res.StatusCode == http.StatusUnauthorized && !strings.HasPrefix(res.Header.Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("%s: no challenge", name)
		}
	}
}

// DNS rebinding: a loopback server answers only to a loopback Host.
func TestRebindingIsRefused(t *testing.T) {
	s := newSite(t, Limits{})
	token := s.token("admin@example.com", permission.Role{}, auth.Personal)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url, strings.NewReader(initialize))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "evil.example"
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

type failingTokens struct{}

func (failingTokens) Authenticate(context.Context, string, netip.Addr) (*auth.Principal, error) {
	return nil, errors.New("store down")
}

type failingCapabilities struct{}

func (failingCapabilities) Registry(context.Context) (*capability.Registry, error) {
	return nil, errors.New("database down")
}

func TestFailuresAnswerWithoutDetail(t *testing.T) {
	s := newSite(t, Limits{})
	token := s.token("admin@example.com", permission.Role{}, auth.Personal)
	for name, breakIt := range map[string]func(*Config){
		"token store": func(c *Config) { c.Tokens = failingTokens{} },
		"content":     func(c *Config) { c.Capabilities = failingCapabilities{} },
	} {
		cfg := s.cfg
		breakIt(&cfg)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, Path, strings.NewReader(initialize))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		New(cfg).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "down") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

// ADR 0013: limits per address and per token.
func TestRateLimits(t *testing.T) {
	s := newSite(t, Limits{AddressBurst: 3, AddressPerMinute: 1})
	token := s.token("admin@example.com", permission.Role{}, auth.Personal)
	for range 3 {
		s.post(token, nil, initialize)
	}
	res, body := s.post(token, nil, initialize)
	if res.StatusCode != http.StatusTooManyRequests || res.Header.Get("Retry-After") == "" || !strings.Contains(body, "rate_limited") {
		t.Fatalf("%d %s", res.StatusCode, body)
	}

	calls := newSite(t, Limits{CallsBurst: 1, CallsPerMinute: 1})
	session := calls.connect(calls.token("admin@example.com", permission.Role{}, auth.Personal))
	if got, failed := call(t, session, "articles.list", nil); failed {
		t.Fatalf("first call: %v", got)
	}
	if got, failed := call(t, session, "articles.list", nil); !failed || got["code"] != "rate_limited" {
		t.Fatalf("second call: %v", got)
	}
}

// Refused tokens lock their address out, a good token included.
func TestLockout(t *testing.T) {
	s := newSite(t, Limits{Failures: 2})
	token := s.token("admin@example.com", permission.Role{}, auth.Personal)
	handler := New(s.cfg)
	send := func(from, bearer string) int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, Path, strings.NewReader(initialize))
		req.RemoteAddr = from
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	// A proxy on the same host is never locked out; any other address is.
	for from, want := range map[string]int{"127.0.0.1:1000": http.StatusOK, "192.0.2.7:1000": http.StatusTooManyRequests} {
		for range 2 {
			send(from, "wrong")
		}
		if got := send(from, token); got != want {
			t.Errorf("%s: %d, want %d", from, got, want)
		}
	}
}

type panicking struct{}

func (panicking) Registry(context.Context) (*capability.Registry, error) {
	registry := capability.NewRegistry()
	err := registry.Register(capability.New[struct{}, struct{}]("a.boom", "entries:articles.read").Title("t").Description("d").
		Input(`{"type":"object"}`).Output(`{"type":"object"}`).Expose(capability.MCP).
		Handle(func(context.Context, struct{}) (struct{}, error) { panic("boom") }))
	return registry, err
}

// A panic in a tool is an internal error, not the end of the server.
func TestPanicInATool(t *testing.T) {
	s := newSite(t, Limits{})
	token := s.token("admin@example.com", permission.Role{}, auth.Personal)
	cfg := s.cfg
	cfg.Capabilities = panicking{}
	server := httptest.NewServer(New(cfg))
	t.Cleanup(server.Close)
	s.url = server.URL
	got, failed := call(t, s.connect(token), "a.boom", nil)
	if !failed || got["code"] != "internal_error" || strings.Contains(fmt.Sprint(got), "boom") {
		t.Fatalf("got %v", got)
	}
}

// F-IA-03, ADR 0045: a token that may publish, and so may move entries through the workflow, still writes
// drafts only through MCP. An entry in review or archived is changed and moved by a person.
func TestOnlyDraftsAreWritable(t *testing.T) {
	s := newSite(t, Limits{})
	session := s.connect(s.token("admin@example.com", permission.Role{}, auth.Personal))
	admin := auth.WithPrincipal(t.Context(), auth.UserPrincipal("editor", permission.Compile(
		role("editor", permission.All, capability.Read, capability.Update, capability.Publish))))
	for slug, leave := range map[string]func(context.Context, string, string, content.Transition) (content.Entry, error){
		"in-review": s.content.Submit,
		"archived":  s.content.Archive,
	} {
		created, failed := call(t, session, "articles.createDraft", map[string]any{"slug": slug, "data": map[string]any{"title": "A"}})
		if failed {
			t.Fatalf("created = %v", created)
		}
		before, err := leave(admin, "articles", created["id"].(string), content.Transition{})
		if err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		refusedOutsideDraft(t, session, before)
		after, err := s.content.Entry(admin, "articles", before.ID)
		if err != nil || after.Status != before.Status || after.Revision != before.Revision || !after.UpdatedAt.Equal(before.UpdatedAt) {
			t.Errorf("%s: entry = %+v %v, want it unchanged", slug, after, err)
		}
	}
}

// refusedOutsideDraft tries every way MCP could change or move an entry that is not a draft.
func refusedOutsideDraft(t *testing.T, session *mcp.ClientSession, e content.Entry) {
	t.Helper()
	// The updatedAt is the current one: the status alone refuses the write.
	got, failed := call(t, session, "articles.updateDraft", map[string]any{
		"id": e.ID, "updatedAt": e.UpdatedAt.Format(time.RFC3339Nano), "data": map[string]any{"title": "B"},
	})
	if !failed || got["code"] != "conflict" {
		t.Errorf("%s: update = %v, want a conflict", e.Status, got)
	}
	if got, failed := call(t, session, "articles.submit", map[string]any{"id": e.ID}); !failed {
		t.Errorf("%s: submit = %v, want a refusal", e.Status, got)
	}
	for _, name := range []string{"articles.returnToDraft", "articles.unarchive"} {
		if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: map[string]any{"id": e.ID}}); err == nil {
			t.Errorf("%s: %s was called", e.Status, name)
		}
	}
}
