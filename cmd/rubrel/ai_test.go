package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/webhooks"
)

// siteWithModel is the server as `rubrel serve` assembles it, which may call the model at an address of this
// machine, and an administrator signed in to it.
func siteWithModel(t *testing.T, model string) (server.Config, *person) {
	t.Helper()
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(model)
	cfg, closeSite, err := assemble(t.Context(), env(map[string]string{
		webhooks.KeyEnv: rand.Text() + rand.Text(), outbound.NetworksEnv: "127.0.0.1/32", outbound.PortsEnv: "443," + u.Port(), mediaDirEnv: t.TempDir(),
	}), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	if err := createAdmin(t.Context(), []string{"ai-" + strings.ToLower(rand.Text()) + "@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	// With the key the server also asks administrators for a second factor (ADR 0096), tested on its own.
	if _, err := db.Exec(t.Context(), `UPDATE roles SET second_factor = false`); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()
	return cfg, p
}

// Spec: F-IA-05, ADR 0098: on the real server, a model on the operator's network is reached once an
// administrator consented, and no longer once the consent is revoked.
func TestAIProviders(t *testing.T) {
	var asked []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		_, _ = w.Write([]byte(`{"data":[{"id":"local-model"}]}`))
	}))
	t.Cleanup(model.Close)
	_, p := siteWithModel(t, model.URL)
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

func ingestSquare(t *testing.T, library *media.Service) media.Asset {
	t.Helper()
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	asset, err := library.Ingest(t.Context(), media.Upload{Filename: "square.png", Size: int64(picture.Len()), Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(picture.Bytes())), nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return asset
}

// suggestionFromAI asks for a task, lets the server do it, and returns the address that approves the result.
func (p *person) suggestionFromAI(cfg server.Config, target, task string) string {
	p.t.Helper()
	const root = "/admin/ai/"
	p.admin(http.MethodPost, root+"assist", `{"target":"`+target+`","task":"`+task+`"}`, http.StatusNoContent)
	i := slices.IndexFunc(cfg.Ticks, func(tick foundation.Tick) bool { return tick.Name == "ai-jobs" })
	var made []any
	// The clock of a database in a container may be ahead of ours: a job is then due a moment later.
	for deadline := time.Now().Add(5 * time.Second); len(made) == 0 && time.Now().Before(deadline); {
		if err := cfg.Ticks[i].Run(p.t.Context()); err != nil {
			p.t.Fatal(err)
		}
		made = p.admin(http.MethodGet, root+"assist?target="+target, "", http.StatusOK)["suggestions"].([]any)
	}
	if len(made) != 1 {
		p.t.Fatalf("%s left %s", task, p.lastRaw)
	}
	return root + "suggestions/" + made[0].(map[string]any)["id"].(string) + "/approval"
}

// approveFromAI asks for a task and approves what it suggests.
func (p *person) approveFromAI(cfg server.Config, target, task string) {
	p.t.Helper()
	p.admin(http.MethodPost, p.suggestionFromAI(cfg, target, task), "", http.StatusNoContent)
	if applied := p.admin(http.MethodGet, "/admin/ai/assist?target="+target, "", http.StatusOK)["applied"].([]any); len(applied) != 1 {
		p.t.Errorf("after the approval: %s", p.lastRaw)
	}
}

// giveTasksTo adds a provider, agrees to what it is sent, and gives it tasks.
func (p *person) giveTasksTo(model string, tasks ...string) {
	p.t.Helper()
	const root = "/admin/ai/"
	base := model + "/v1"
	id := p.admin(http.MethodPost, root+"providers", `{"name":"Local","kind":"openai","base_url":"`+base+`","model":"local-model"}`, http.StatusOK)["id"].(string)
	p.admin(http.MethodPut, root+"providers/"+id+"/consent", `{"base_url":"`+base+`","classes":["text","media"]}`, http.StatusNoContent)
	profiles := make([]string, len(tasks))
	for i, task := range tasks {
		profiles[i] = `"` + task + `":{"provider":"` + id + `","model":"","max_tokens":0,"temperature":null,"effort":"","limit":{"tokens":null,"amount":null}}`
	}
	p.admin(http.MethodPut, root+"settings", `{"version":0,"settings":{"currency":"EUR","limit":{"tokens":100000,"amount":null},"prices":{},"tasks":{`+
		strings.Join(profiles, ",")+`}}}`, http.StatusNoContent)
}

// Spec: F-IA-02, F-IA-04, F-MED-04, ADR 0099: on the real server, a person asks for an alternative text and
// a summary, and what they approve is a draft revision that says AI wrote it.
func TestAISuggestions(t *testing.T) {
	var sent []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent = append(sent, string(body))
		answer := `{\"summary\":\"What cats eat.\"}`
		switch {
		case strings.Contains(string(body), "data:image/"):
			answer = `{\"alt\":\"A black square\"}`
		case strings.Contains(string(body), "You write the title"):
			answer = `{\"title\":\"A title the collection finds too long\"}`
		case strings.Contains(string(body), "You translate"):
			answer = `{\"texts\":[{\"id\":\"1\",\"text\":\"Nourriture\"},{\"id\":\"2\",\"text\":\"Les chats mangent du poisson.\"},{\"id\":\"3\",\"text\":\"Ce que mangent les chats.\"}]}`
		}
		_, _ = w.Write([]byte(`{"model":"local-model","choices":[{"message":{"content":"` + answer + `"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`))
	}))
	t.Cleanup(model.Close)
	cfg, p := siteWithModel(t, model.URL)
	p.giveTasksTo(model.URL, "image.alt", "entry.summary", "entry.translation", "entry.title")

	handle := "cats" + strings.ToLower(rand.Text()[:8])
	p.admin(http.MethodPost, "/collections", `{"handle":"`+handle+`","name":"Cats","schema":{"type":"object","properties":{"title":{"type":"string","maxLength":12},
		"body":{"type":"object","properties":{"type":{"const":"doc"}}}}}}`, http.StatusCreated)
	entries := "/collections/" + handle + "/entries"
	entry := p.admin(http.MethodPost, entries, `{"slug":"food","data":{"title":"Food","body":{"type":"doc","content":[
		{"type":"paragraph","content":[{"type":"text","text":"Cats eat fish."}]}]}}}`, http.StatusCreated)["id"].(string)
	asset := ingestSquare(t, cfg.Media.Service)

	p.approveFromAI(cfg, "assets/"+asset.ID, "image.alt")
	p.approveFromAI(cfg, "entries/"+handle+"/"+entry, "entry.summary")
	if len(sent) != 2 || !strings.Contains(sent[1], "Cats eat fish.") {
		t.Errorf("sent %v", sent)
	}
	if got := p.admin(http.MethodGet, "/assets/"+asset.ID, "", http.StatusOK)["alt"]; got != "A black square" {
		t.Errorf("alt = %v", got)
	}
	read := p.admin(http.MethodGet, entries+"/"+entry, "", http.StatusOK)
	if read["status"] != "draft" || read["revision"] != 2.0 || !strings.Contains(p.lastRaw, `"description":"What cats eat."`) || !strings.Contains(p.lastRaw, `"on":"seo.description"`) {
		t.Errorf("the entry is %s", p.lastRaw)
	}
	p.admin(http.MethodGet, entries+"/"+entry+"/revisions", "", http.StatusOK)
	if !strings.Contains(p.lastRaw, `"author_kind":"ai"`) {
		t.Errorf("the revisions are %s", p.lastRaw)
	}

	// The model of the collection has the last word, and the person is told which field refused.
	p.admin(http.MethodPost, p.suggestionFromAI(cfg, "entries/"+handle+"/"+entry, "entry.title"), "", http.StatusUnprocessableEntity)
	if !strings.Contains(p.lastRaw, `"pointer":"/data/title"`) {
		t.Errorf("a title that is too long is told as %s", p.lastRaw)
	}

	p.admin(http.MethodPut, "/locales", `{"default":"en","others":["fr"]}`, http.StatusOK)
	french := p.admin(http.MethodPost, entries+"/"+entry+"/translations", `{"locale":"fr"}`, http.StatusCreated)["id"].(string)
	p.approveFromAI(cfg, "entries/"+handle+"/"+french, "entry.translation")
	translated := p.admin(http.MethodGet, entries+"/"+french, "", http.StatusOK)
	if translated["locale"] != "fr" || !strings.Contains(p.lastRaw, "Les chats mangent du poisson.") || strings.Contains(p.lastRaw, "Cats eat") {
		t.Errorf("the translation is %s", p.lastRaw)
	}
}

// Spec: F-IA-02, ADR 0082, ADR 0099: on the real server, the terms a model chose join those of the entry.
func TestAITerms(t *testing.T) {
	var answer string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"model":"local-model","choices":[{"message":{"content":` + strconv.Quote(answer) + `},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`))
	}))
	t.Cleanup(model.Close)
	cfg, p := siteWithModel(t, model.URL)
	p.giveTasksTo(model.URL, "entry.terms")

	suffix := strings.ToLower(rand.Text()[:8])
	topics, posts := "/collections/topics"+suffix, "/collections/posts"+suffix
	p.admin(http.MethodPost, "/collections", `{"handle":"topics`+suffix+`","name":"Topics","classification":true,"model":{"blueprints":[{"key":"default","fields":[{"key":"title","type":"text"}]}]}}`, http.StatusCreated)
	p.admin(http.MethodPost, "/collections", `{"handle":"posts`+suffix+`","name":"Posts","model":{"blueprints":[{"key":"default","fields":[{"key":"title","type":"text"},{"key":"body","type":"blocks"},
		{"key":"topics","type":"reference","to":["topics`+suffix+`"],"multiple":true},{"key":"main","type":"reference","to":["topics`+suffix+`"]}]}]}}`, http.StatusCreated)
	term := func(slug string) string {
		return p.admin(http.MethodPost, topics+"/entries", `{"slug":"`+slug+`","data":{"title":"`+slug+`"}}`, http.StatusCreated)["id"].(string)
	}
	cats, food := term("cats"), term("food")
	post := p.admin(http.MethodPost, posts+"/entries", `{"slug":"a","data":{"title":"A","topics":["`+cats+`"],"body":{"type":"doc","content":[
		{"type":"paragraph","content":[{"type":"text","text":"Cats eat fish."}]}]}}}`, http.StatusCreated)["id"].(string)

	answer = `{"terms":[{"id":"` + food + `","name":"food"}]}`
	p.admin(http.MethodPost, p.suggestionFromAI(cfg, "entries/posts"+suffix+"/"+post, "entry.terms"), "", http.StatusNoContent)
	data := p.admin(http.MethodGet, posts+"/entries/"+post, "", http.StatusOK)["data"].(map[string]any)
	if got := fmt.Sprint(data["topics"]); got != "["+cats+" "+food+"]" || data["main"] != nil {
		t.Errorf("the entry is %s", p.lastRaw)
	}
}
