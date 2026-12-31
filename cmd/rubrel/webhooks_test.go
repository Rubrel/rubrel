package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/webhooks"
)

// ADR 0077: the server sends what happens to entries to the receivers that asked, signed, through the
// guarded client, and the admin's routes make them.
type received struct{ event, header, body string }

// checkReceived verifies a request as a receiver would, and that it holds identifiers only.
func checkReceived(t *testing.T, r received, secret string, want []string) {
	t.Helper()
	if !slices.Contains(want, r.event) {
		t.Fatalf("unexpected event %s", r.event)
	}
	if err := webhooks.Verify(secret, r.header, []byte(r.body), time.Now(), webhooks.Tolerance); err != nil {
		t.Errorf("%s: %v", r.event, err)
	}
	var body struct {
		Event string            `json:"event"`
		Data  map[string]string `json:"data"`
	}
	if err := json.Unmarshal([]byte(r.body), &body); err != nil || body.Event != r.event || body.Data["collection"] != "articles" || body.Data["id"] == "" {
		t.Errorf("%s body %s", r.event, r.body)
	}
	if strings.Contains(r.body, "Hello") {
		t.Errorf("%s: the body carries content: %s", r.event, r.body)
	}
}

func TestWebhooksTellWhatHappensToEntries(t *testing.T) {
	deliveryInterval = 20 * time.Millisecond
	t.Cleanup(func() { deliveryInterval = 5 * time.Second })
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}

	got := make(chan received, 10)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got <- received{r.Header.Get(webhooks.EventHeader), r.Header.Get(webhooks.SignatureHeader), string(body)}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)
	u, _ := url.Parse(receiver.URL)

	key := rand.Text() + rand.Text()
	vars := map[string]string{webhooks.KeyEnv: key, outbound.NetworksEnv: "127.0.0.1/32", outbound.PortsEnv: u.Port()}
	cfg, closeSite, err := assemble(t.Context(), env(vars), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	if err := createAdmin(t.Context(), []string{"hooks@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	// With the key the server also asks administrators for a second factor (ADR 0096), tested on its own.
	if _, err := db.Exec(t.Context(), `UPDATE roles SET second_factor = false`); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()

	made := p.admin(http.MethodPost, "/admin/webhooks", `{"name": "Receiver", "url": "`+receiver.URL+`/hook",
		"events": ["entry.created", "entry.published", "entry.unpublished", "entry.deleted", "entry.review_requested"]}`, http.StatusOK)
	secret, _ := made["secret"].(string)
	if !strings.HasPrefix(secret, "rbl_whk_") || strings.Contains(p.admin(http.MethodGet, "/admin/webhooks", "", http.StatusOK)["webhooks"].([]any)[0].(map[string]any)["url"].(string), secret) {
		t.Fatalf("created %v", made)
	}
	if listed := p.admin(http.MethodGet, "/admin/webhooks/"+made["id"].(string), "", http.StatusOK); listed["secret"] != nil {
		t.Errorf("the secret is read out again: %v", listed)
	}
	// Every address the receiver's policy forbids is refused at creation.
	p.admin(http.MethodPost, "/admin/webhooks", `{"name": "Metadata", "url": "http://169.254.169.254/latest/", "events": ["entry.created"]}`, http.StatusUnprocessableEntity)

	p.admin(http.MethodPost, "/collections", `{"handle": "articles", "name": "Articles", "schema": {"type": "object", "required": ["title"],
		"properties": {"title": {"type": "string"}}}}`, http.StatusCreated)
	const entries = "/collections/articles/entries"
	entry := entries + "/" + p.admin(http.MethodPost, entries, `{"slug": "hello", "data": {"title": "Hello"}}`, http.StatusCreated)["id"].(string)
	p.admin(http.MethodPost, entry+"/submit", `{"revision": 1}`, http.StatusOK)
	p.admin(http.MethodPost, entry+"/publish", `{"revision": 1}`, http.StatusOK)
	p.admin(http.MethodPost, entry+"/unpublish", `{"revision": 1}`, http.StatusOK)
	p.admin(http.MethodDelete, entry, "", http.StatusNoContent)

	want := []string{"entry.created", "entry.review_requested", "entry.published", "entry.unpublished", "entry.deleted"}
	for range want {
		select {
		case r := <-got:
			// The deliveries are sent by a worker taking a batch: order is not promised, content is.
			checkReceived(t, r, secret, want)
		case <-time.After(10 * time.Second):
			t.Fatal("a request is missing")
		}
	}
	log := p.admin(http.MethodGet, "/admin/webhooks/"+made["id"].(string)+"/deliveries", "", http.StatusOK)["deliveries"].([]any)
	if len(log) != len(want) {
		t.Errorf("the log has %d deliveries, want %d", len(log), len(want))
	}
	p.admin(http.MethodPost, "/admin/webhooks/"+made["id"].(string)+"/test", "", http.StatusNoContent)
	if r := <-got; r.event != "webhook.ping" {
		t.Errorf("the test sent %s", r.event)
	}
}

func TestWebhooksConfiguration(t *testing.T) {
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	for name, vars := range map[string]map[string]string{
		"a short key":   {webhooks.KeyEnv: "short"},
		"a bad network": {outbound.NetworksEnv: "10.0.0.0"},
		"a bad port":    {outbound.PortsEnv: "http"},
	} {
		if _, err := newWebhooks(db, env(vars)); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, _, err := assemble(t.Context(), env(vars), db, "key", false); err == nil {
			t.Errorf("%s: the server started", name)
		}
	}
	// Without a key the admin lists what exists, and nothing is sent.
	parts, err := newWebhooks(db, env(nil))
	if err != nil || parts.dispatcher != nil || parts.service.Sealer != nil {
		t.Fatalf("no key: %+v, %v", parts, err)
	}
	parts.start(t.Context())()
}
