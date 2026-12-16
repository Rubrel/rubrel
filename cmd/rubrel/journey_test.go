package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/mcpserver"
	"github.com/rubrel/rubrel/core/server"
)

// The product from one end to the other, on the server as `rubrel serve` assembles it, with a real
// database and the demo theme: sign in to the admin, create a collection, write an article with a hero,
// publish it, then read it on the public site, through the REST API and through MCP, and create a draft
// through MCP that the admin sees. Spec: F-CONT-01, F-EDIT-03, F-IA-03, F-USR-01, ADR-0044, ADR-0047.

// person is someone at the server: in the admin (a session) or with their token.
type person struct {
	t       *testing.T
	url     string
	token   string
	cookie  *http.Cookie
	csrf    string
	lastRaw string
}

// send answers the status and the JSON body; the text of the body stays in lastRaw.
func (p *person) send(method, path, body string, headers map[string]string) (int, map[string]any, []*http.Cookie) {
	p.t.Helper()
	req, err := http.NewRequestWithContext(p.t.Context(), method, p.url+path, strings.NewReader(body))
	if err != nil {
		p.t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		p.t.Fatal(err)
	}
	p.lastRaw = string(raw)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded) // a page is not JSON
	return res.StatusCode, decoded, res.Cookies()
}

// admin makes a call of the admin app: the session cookie, and its CSRF value on a write.
func (p *person) admin(method, path, body string, want int) map[string]any {
	p.t.Helper()
	status, out, _ := p.send(method, "/api/v1"+path, body, map[string]string{
		"Cookie": p.cookie.Name + "=" + p.cookie.Value, "X-CSRF-Token": p.csrf,
	})
	if status != want {
		p.t.Fatalf("%s %s = %d %s, want %d", method, path, status, p.lastRaw, want)
	}
	return out
}

func (p *person) signIn() {
	p.t.Helper()
	body, err := json.Marshal(map[string]string{"token": p.token})
	if err != nil {
		p.t.Fatal(err)
	}
	status, view, cookies := p.send(http.MethodPost, "/api/v1/session", string(body), nil)
	if status != http.StatusOK || len(cookies) != 1 || view["theme"] != "demo" {
		p.t.Fatalf("sign in = %d %v", status, view["theme"])
	}
	p.cookie, p.csrf = cookies[0], view["csrf_token"].(string)
}

func (p *person) page(path string, want int) string {
	p.t.Helper()
	status, _, _ := p.send(http.MethodGet, path, "", nil)
	if status != want {
		p.t.Fatalf("GET %s = %d, want %d: %.300s", path, status, want, p.lastRaw)
	}
	return p.lastRaw
}

type withToken string

func (w withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(w))
	return http.DefaultTransport.RoundTrip(r)
}

func (p *person) mcp(tool string, args map[string]any) map[string]any {
	p.t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "journey", Version: "1"}, nil)
	session, err := client.Connect(p.t.Context(), &mcp.StreamableClientTransport{
		Endpoint: p.url + mcpserver.Path, HTTPClient: &http.Client{Transport: withToken(p.token)}, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		p.t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	result, err := session.CallTool(p.t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil || result.IsError {
		p.t.Fatalf("%s: %v %+v", tool, err, result)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &out); err != nil {
		p.t.Fatal(err)
	}
	return out
}

func TestFromTheAdminToThePublicSiteAndMCP(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{mcpEnv: "on", themeDirEnv: "../../themes/demo", nodeEnv: usableNode(t)}
	cfg, closeSite, err := assemble(t.Context(), env(vars), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)

	// `rubrel admin` prints the token on the same database.
	var printed bytes.Buffer
	if err := createAdmin(t.Context(), []string{"ada@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signIn()

	// A collection made while the server runs.
	p.admin(http.MethodPost, "/collections", `{"handle": "articles", "name": "Articles", "url_pattern": "/articles/{slug}",
		"schema": {"type": "object", "required": ["title"], "properties": {"title": {"type": "string"},
		"body": {"type": "object", "properties": {"type": {"const": "doc"}}}}}}`, http.StatusCreated)
	const entries = "/collections/articles/entries"
	created := p.admin(http.MethodPost, entries, `{"slug": "hello", "data": {"title": "Hello", "body": {"type": "doc", "content": [
		{"type": "hero", "attrs": {"headline": "A front page for everyone"}},
		{"type": "paragraph", "content": [{"type": "text", "text": "The first paragraph."}]}]}}}`, http.StatusCreated)
	entry := entries + "/" + created["id"].(string)
	p.page("/articles/hello", http.StatusNotFound) // a draft is not public

	p.admin(http.MethodPost, entry+"/publish", `{"revision": 1}`, http.StatusOK)
	public := p.page("/articles/hello", http.StatusOK)
	for _, want := range []string{"A front page for everyone", "The first paragraph.", "/_rubrel/theme/assets."} {
		if !strings.Contains(public, want) {
			t.Errorf("the public page lacks %q", want)
		}
	}
	if read := p.admin(http.MethodGet, entry, "", http.StatusOK); read["status"] != "published" || read["published_revision"] != 1.0 {
		t.Errorf("REST = %v", read)
	}
	if read := p.mcp("articles.get", map[string]any{"id": created["id"]}); !strings.Contains(read["markdown"].(string), "The first paragraph.") {
		t.Errorf("MCP = %v", read)
	}

	// What AI writes is a draft, seen in the admin and not on the site.
	draft := p.mcp("articles.createDraft", map[string]any{"slug": "from-mcp", "data": map[string]any{"title": "Written through MCP"}})
	p.admin(http.MethodGet, entries, "", http.StatusOK)
	if !strings.Contains(p.lastRaw, "Written through MCP") || draft["status"] != "draft" {
		t.Errorf("the admin lists %s", p.lastRaw)
	}
	p.page("/articles/from-mcp", http.StatusNotFound)
}
