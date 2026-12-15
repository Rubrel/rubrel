package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/botauth"
	botauthpg "github.com/rubrel/rubrel/core/botauth/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-SEO-03, ADR 0085: an agent that signs its requests is recognized through its key directory, the
// policy of the administrator applies to the public site and to it alone, and robots.txt says the same.

// inProcess answers a directory's address from a handler, with no network: a real directory is an https
// address, which a test cannot serve.
type inProcess struct{ directories map[string]http.Handler }

func (f inProcess) Do(_ context.Context, r outbound.Request) (outbound.Response, error) {
	for origin, h := range f.directories {
		if path, ok := strings.CutPrefix(r.URL, origin); ok {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(r.Method, path, nil))
			res := rec.Result()
			body, _ := io.ReadAll(res.Body)
			return outbound.Response{Status: res.StatusCode, Header: res.Header, Body: body}, nil
		}
	}
	return outbound.Response{}, outbound.ErrBlocked
}

type agentKey struct {
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

func (k agentKey) directory() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", botauth.DirectoryType)
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{
			{"kty": "OKP", "crv": "Ed25519", "x": base64.RawURLEncoding.EncodeToString(k.pub)}}})
	})
}

// sign adds the headers of a Web Bot Auth request for the site's address.
func (k agentKey) sign(r *http.Request, origin, nonce string) {
	now := time.Now()
	params := `("@authority" "signature-agent";key="sig1");created=` + strconv.FormatInt(now.Unix(), 10) + `;expires=` + strconv.FormatInt(now.Add(5*time.Minute).Unix(), 10) +
		`;keyid="` + botauth.Thumbprint(base64.RawURLEncoding.EncodeToString(k.pub)) + `";tag="web-bot-auth";nonce="` + nonce + `"`
	base := "\"@authority\": site.example\n\"signature-agent\";key=\"sig1\": \"" + origin + "\"\n\"@signature-params\": " + params
	r.Header.Set("Signature-Agent", `sig1="`+origin+`"`)
	r.Header.Set("Signature-Input", "sig1="+params)
	r.Header.Set("Signature", "sig1=:"+base64.StdEncoding.EncodeToString(ed25519.Sign(k.priv, []byte(base)))+":")
}

func TestAgentTrafficEndToEnd(t *testing.T) {
	ctx := t.Context()
	vars := map[string]string{databaseURLEnv: testDatabaseURL(t)}
	db, err := openDatabase(ctx, env(vars))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key := agentKey{pub, priv}
	const origin = "https://bot.example"
	directoryFetcher = func(outbound.Policy) botauth.Fetcher {
		return inProcess{map[string]http.Handler{origin: key.directory()}}
	}
	countsInterval = 20 * time.Millisecond
	t.Cleanup(func() {
		directoryFetcher = func(p outbound.Policy) botauth.Fetcher { return outbound.New(outbound.KeyDirectories(p)) }
		countsInterval = 10 * time.Second
	})
	theme, err := filepath.Abs("../../themes/demo")
	if err != nil {
		t.Fatal(err)
	}
	vars[themeDirEnv], vars[engineEnv], vars[siteURLEnv] = theme, "templ", "https://site.example"
	store := botauthpg.New(db)
	line := audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u1"}, Action: "botauth.agent.create"}
	if _, err := store.CreateAgent(ctx, botauth.Agent{Name: "Model", Token: "GPTBot", Policy: botauth.Block}, line); err != nil {
		t.Fatal(err)
	}

	cfg, closeSite, err := assemble(ctx, env(vars), db, "", true)
	if err != nil {
		t.Fatal(err)
	}
	h := server.Handler(cfg)
	checkTheFirstPolicies(t, h, key)
	closeSite()
	assertCounts(t, db, "https://bot.example", botauth.Verified, botauth.Served, 1)
	assertCounts(t, db, "GPTBot", botauth.Claimed, botauth.Blocked, 1)

	// An administrator blocks the agent by its directory: a fresh server blocks its verified requests.
	if _, err := store.CreateAgent(ctx, botauth.Agent{Name: "Bot", Origin: origin, Policy: botauth.Block}, line); err != nil {
		t.Fatal(err)
	}
	cfg, closeSite, err = assemble(ctx, env(vars), db, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSite()
	if w := request(server.Handler(cfg), "/llms.txt", "Mozilla/5.0", &key, "n2"); w.Code != http.StatusForbidden {
		t.Errorf("a blocked verified agent = %d", w.Code)
	}
}

func request(h http.Handler, path, userAgent string, signWith *agentKey, nonce string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "https://site.example"+path, nil)
	r.Header.Set("User-Agent", userAgent)
	if signWith != nil {
		signWith.sign(r, "https://bot.example", nonce)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// checkTheFirstPolicies: with a rule for a token only, what a verified agent, a replay and a claim get.
func checkTheFirstPolicies(t *testing.T, h http.Handler, key agentKey) {
	t.Helper()
	// A verified agent no rule names has the default (allow): it reads the public site as anyone does.
	if w := request(h, "/llms.txt", "Mozilla/5.0", &key, "n1"); w.Code != 200 {
		t.Errorf("a verified agent = %d", w.Code)
	}
	// The same signature again is a replay: anonymous, which is served too.
	if w := request(h, "/llms.txt", "Mozilla/5.0", &key, "n1"); w.Code != 200 {
		t.Errorf("a replay = %d", w.Code)
	}
	// A restriction by User-Agent applies to the public site, and robots.txt says so.
	if w := request(h, "/llms.txt", "GPTBot/1.1", nil, ""); w.Code != http.StatusForbidden {
		t.Errorf("GPTBot = %d", w.Code)
	}
	robots := request(h, "/robots.txt", "GPTBot/1.1", nil, "")
	if robots.Code != 200 || !strings.Contains(robots.Body.String(), "User-agent: GPTBot\nDisallow: /\n") {
		t.Errorf("robots.txt = %d %s", robots.Code, robots.Body)
	}
	// A verified agent that says the name is restricted by the name.
	if w := request(h, "/llms.txt", "GPTBot/1.1", &key, "n3"); w.Code != http.StatusForbidden {
		t.Errorf("a verified GPTBot = %d", w.Code)
	}
	// The API and the admin are not the public site's: the guard stands in front of the pages only.
	if w := request(h, "/api/v1/health", "GPTBot/1.1", nil, ""); w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), "Forbidden\n") {
		t.Errorf("the API was guarded: %d", w.Code)
	}
}

func assertCounts(t *testing.T, db *database.Pool, agent, class, decision string, want int) {
	t.Helper()
	var got int
	err := db.QueryRow(t.Context(), `SELECT COALESCE(sum(requests), 0)::int FROM agent_traffic WHERE agent = $1 AND class = $2 AND decision = $3`,
		agent, class, decision).Scan(&got)
	if err != nil || got < want {
		t.Errorf("%s %s %s: %d requests counted (%v), want at least %d", agent, class, decision, got, err, want)
	}
}

func TestWithoutAPublicAddressNothingIsVerified(t *testing.T) {
	db, err := openDatabase(t.Context(), env(map[string]string{databaseURLEnv: testDatabaseURL(t)}))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	parts, err := newBotAuth(db, env(nil), "", func() {})
	if err != nil || parts.guard.Verifier != nil || parts.service.Checking {
		t.Fatalf("newBotAuth without an address = %+v, %v", parts, err)
	}
	parts, err = newBotAuth(db, env(nil), "https://Site.Example", func() {})
	if err != nil || parts.guard.Verifier == nil || !parts.service.Checking || parts.guard.Authority != "site.example" || parts.guard.Scheme != "https" {
		t.Fatalf("newBotAuth with an address = %+v, %v", parts, err)
	}
	if _, err := newBotAuth(db, env(map[string]string{outbound.PortsEnv: "http"}), "", func() {}); err == nil {
		t.Error("a bad outgoing policy was accepted")
	}
}
