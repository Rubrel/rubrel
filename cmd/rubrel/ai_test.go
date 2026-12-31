package main

import (
	"bytes"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/webhooks"
)

// Spec: F-IA-05, ADR 0098: on the real server, a model on the operator's network is reached once an
// administrator consented, and no longer once the consent is revoked.
func TestAIProviders(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	var asked []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		_, _ = w.Write([]byte(`{"data":[{"id":"local-model"}]}`))
	}))
	t.Cleanup(model.Close)
	u, _ := url.Parse(model.URL)

	vars := map[string]string{webhooks.KeyEnv: rand.Text() + rand.Text(), outbound.NetworksEnv: "127.0.0.1/32", outbound.PortsEnv: "443," + u.Port()}
	cfg, closeSite, err := assemble(t.Context(), env(vars), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	if err := createAdmin(t.Context(), []string{"ai@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	// With the key the server also asks administrators for a second factor (ADR 0096), tested on its own.
	if _, err := db.Exec(t.Context(), `UPDATE roles SET second_factor = false`); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()

	const providers = "/admin/ai/providers"
	if none := p.admin(http.MethodGet, providers, "", http.StatusOK); len(none["providers"].([]any)) != 0 || none["can_store_keys"] != true {
		t.Fatalf("a new site has %v", none)
	}
	p.admin(http.MethodPost, providers, `{"name":"Metadata","kind":"openai","base_url":"https://169.254.169.254","model":""}`, http.StatusUnprocessableEntity)
	base := model.URL + "/v1"
	one := providers + "/" + p.admin(http.MethodPost, providers, `{"name":"Local","kind":"openai","base_url":"`+base+`","model":"local-model"}`, http.StatusOK)["id"].(string)
	p.admin(http.MethodPut, one+"/key", `{"key":"not-a-real-key"}`, http.StatusUnprocessableEntity) // plain HTTP
	p.admin(http.MethodPost, one+"/test", "", http.StatusConflict)
	p.admin(http.MethodPut, one+"/consent", `{"base_url":"`+base+`","classes":["text"]}`, http.StatusNoContent)
	if got := p.admin(http.MethodPost, one+"/test", "", http.StatusOK)["models"].([]any); len(got) != 1 || got[0] != "local-model" {
		t.Errorf("models = %v", got)
	}
	p.admin(http.MethodDelete, one+"/consent", "", http.StatusNoContent)
	p.admin(http.MethodPost, one+"/test", "", http.StatusConflict)
	if strings.Join(asked, ", ") != "GET /v1/models" {
		t.Errorf("the model was asked %v", asked)
	}
	lines := p.admin(http.MethodGet, "/admin/audit?category=ai", "", http.StatusOK)["lines"].([]any)
	if len(lines) != 4 { // created, consented, tested, revoked
		t.Errorf("%d audit lines: %v", len(lines), lines)
	}
	// The key route is not for tokens.
	if status, _, _ := p.send(http.MethodGet, "/api/v1"+providers, "", map[string]string{"Authorization": "Bearer " + p.token}); status != http.StatusForbidden {
		t.Errorf("with a token = %d", status)
	}
}

func TestAIConfiguration(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"a short secret key": {webhooks.KeyEnv: "short"},
		"a network":          {outbound.NetworksEnv: "nowhere"},
		"an address":         {ai.OpenAIURLEnv: "http://llm.example"},
	} {
		if _, err := newAI(nil, env(vars)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := checkConfig(env(map[string]string{ai.OpenAIURLEnv: "nowhere"})); err == nil || !strings.Contains(err.Error(), ai.OpenAIURLEnv) {
		t.Errorf("checkConfig() = %v", err)
	}
}
