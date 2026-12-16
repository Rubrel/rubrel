package webhooks

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/permission"
)

func valid() Input {
	return Input{Name: "Site rebuild", URL: "https://hooks.example.org/build/abc-private-path", Events: []Event{EntryPublished, EntryUnpublished}, Enabled: true}
}

// ADR 0077: a webhook is made with a secret shown once, listed without it, and every change leaves a
// line of the audit log that holds the receiver's host and not its URL.
func TestAWebhookLivesAndItsSecretIsShownOnce(t *testing.T) {
	s, store := newService(t)
	ctx := t.Context()
	admin := session(t, "webhooks.manage")
	w, secret, err := s.Create(ctx, admin, valid())
	if err != nil || w.ID == "" || secret.Reveal() == "" || w.SecretPrefix != secret.prefix() || !w.Enabled {
		t.Fatalf("Create() = %+v, %v", w, err)
	}
	checkTheSecretIsKept(t, s, store, admin, w, secret)

	in := valid()
	in.Name, in.Events, in.Collections, in.Enabled = "Rebuild", []Event{EntryDeleted}, []string{"articles"}, false
	updated, err := s.Update(ctx, admin, w.ID, in)
	if err != nil || updated.Name != "Rebuild" || updated.Enabled || updated.SecretPrefix != w.SecretPrefix || !slices.Equal(updated.Collections, []string{"articles"}) {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}
	if got, err := s.Get(ctx, admin, w.ID); err != nil || got.Name != "Rebuild" {
		t.Fatalf("Get() = %+v, %v", got, err)
	}
	second, err := s.Rotate(ctx, admin, w.ID)
	if err != nil || second.Reveal() == secret.Reveal() || store.hooks[w.ID].SecretPrefix != second.prefix() {
		t.Fatalf("Rotate() = %v", err)
	}
	if err := s.Delete(ctx, admin, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, admin, w.ID); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Get(deleted) = %v", err)
	}
	if want := []string{"webhooks.create", "webhooks.update", "webhooks.rotate", "webhooks.delete"}; !slices.Equal(store.actions(), want) {
		t.Errorf("audit lines %v, want %v", store.actions(), want)
	}
	checkTheLines(t, store, secret.Reveal(), second.Reveal())
}

// The audit lines name the receiver's host, and hold neither its path nor a secret.
func checkTheLines(t *testing.T, store *memoryStore, secrets ...string) {
	t.Helper()
	for _, line := range store.lines {
		text := string(line.Detail)
		if strings.Contains(text, "abc-private-path") || slices.ContainsFunc(secrets, func(s string) bool { return strings.Contains(text, s) }) {
			t.Errorf("an audit line holds the URL's path or a secret: %s", text)
		}
	}
	if !strings.Contains(string(store.lines[0].Detail), `"host":"hooks.example.org"`) {
		t.Errorf("the creation line = %s", store.lines[0].Detail)
	}
}

// checkTheSecretIsKept: what the admin reads never holds the secret, and the database holds it sealed.
func checkTheSecretIsKept(t *testing.T, s *Service, store *memoryStore, admin auth.Session, w Webhook, secret Secret) {
	t.Helper()
	shown, err := json.Marshal(map[string]any{"w": w, "list": must(s.List(t.Context(), admin))})
	if err != nil || strings.Contains(string(shown), secret.Reveal()) {
		t.Fatalf("the secret is in %s", shown)
	}
	opened, err := s.Sealer.Open(store.secrets[w.ID])
	if err != nil || string(opened) != secret.Reveal() || strings.Contains(string(store.secrets[w.ID]), secret.Reveal()) {
		t.Fatalf("the stored secret is not sealed: %v", err)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestOnlyWhoManagesWebhooksAdministersThem(t *testing.T) {
	s, store := newService(t)
	ctx := t.Context()
	w, _, err := s.Create(ctx, session(t, "webhooks.manage"), valid())
	if err != nil {
		t.Fatal(err)
	}
	nobody := session(t, "entries:articles.update", "settings.manage", "audit.read")
	calls := map[string]func() error{
		"list":       func() error { _, err := s.List(ctx, nobody); return err },
		"get":        func() error { _, err := s.Get(ctx, nobody, w.ID); return err },
		"create":     func() error { _, _, err := s.Create(ctx, nobody, valid()); return err },
		"update":     func() error { _, err := s.Update(ctx, nobody, w.ID, valid()); return err },
		"delete":     func() error { return s.Delete(ctx, nobody, w.ID) },
		"rotate":     func() error { _, err := s.Rotate(ctx, nobody, w.ID); return err },
		"test":       func() error { return s.Test(ctx, nobody, w.ID) },
		"deliveries": func() error { _, err := s.Deliveries(ctx, nobody, w.ID, 10); return err },
	}
	before := len(store.lines)
	for name, call := range calls {
		if err := call(); !errors.Is(err, permission.ErrForbidden) {
			t.Errorf("%s = %v, want a refusal", name, err)
		}
	}
	if got := len(store.lines) - before; got != len(calls) {
		t.Errorf("%d refusals recorded for %d refused calls", got, len(calls))
	}
	last := store.lines[len(store.lines)-1]
	if !strings.Contains(string(last.Detail), `"outcome":"refused"`) || !strings.Contains(string(last.Detail), "permission") {
		t.Errorf("refusal line = %s", last.Detail)
	}
	// A refusal that cannot be recorded is reported with the refusal.
	store.failWith = errors.New("the log is down")
	if err := s.Delete(ctx, nobody, w.ID); !errors.Is(err, permission.ErrForbidden) || !strings.Contains(err.Error(), "the log is down") {
		t.Errorf("Delete() = %v", err)
	}
}

// Changes that send data elsewhere ask for a fresh proof of identity, reading does not.
func TestChangesNeedAFreshSession(t *testing.T) {
	s, store := newService(t)
	ctx := t.Context()
	admin := session(t, "webhooks.manage")
	w, _, err := s.Create(ctx, admin, valid())
	if err != nil {
		t.Fatal(err)
	}
	s.Sessions = freshness(false)
	for name, err := range map[string]error{
		"create": func() error { _, _, err := s.Create(ctx, admin, valid()); return err }(),
		"update": func() error { _, err := s.Update(ctx, admin, w.ID, valid()); return err }(),
		"delete": s.Delete(ctx, admin, w.ID),
		"rotate": func() error { _, err := s.Rotate(ctx, admin, w.ID); return err }(),
	} {
		if !errors.Is(err, accounts.ErrReauth) {
			t.Errorf("%s = %v, want a request to confirm identity", name, err)
		}
	}
	if _, err := s.List(ctx, admin); err != nil {
		t.Errorf("List() = %v", err)
	}
	if err := s.Test(ctx, admin, w.ID); err != nil {
		t.Errorf("Test() = %v", err)
	}
	if !strings.Contains(string(store.lines[len(store.lines)-1].Detail), "reauthentication") {
		t.Errorf("the refusal says %s", store.lines[len(store.lines)-1].Detail)
	}
}

func TestWithoutAKeyNoSecretIsMade(t *testing.T) {
	s, _ := newService(t)
	admin := session(t, "webhooks.manage")
	w, _, err := s.Create(t.Context(), admin, valid())
	if err != nil {
		t.Fatal(err)
	}
	s.Sealer = nil
	if _, _, err := s.Create(t.Context(), admin, valid()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Create() = %v", err)
	}
	if _, err := s.Rotate(t.Context(), admin, w.ID); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Rotate() = %v", err)
	}
	if _, err := s.Update(t.Context(), admin, w.ID, valid()); err != nil {
		t.Errorf("Update() still works: %v", err)
	}
}

func TestInputIsChecked(t *testing.T) {
	s, _ := newService(t)
	admin := session(t, "webhooks.manage")
	long := strings.Repeat("a", 101)
	cases := map[string]func(in *Input){
		"no name":           func(in *Input) { in.Name = " " },
		"long name":         func(in *Input) { in.Name = long },
		"no URL":            func(in *Input) { in.URL = "" },
		"long URL":          func(in *Input) { in.URL = "https://example.org/" + strings.Repeat("a", maxURL) },
		"file URL":          func(in *Input) { in.URL = "file:///etc/passwd" },
		"loopback":          func(in *Input) { in.URL = "http://127.0.0.1/hook" },
		"metadata":          func(in *Input) { in.URL = "http://169.254.169.254/latest/meta-data/" },
		"decimal address":   func(in *Input) { in.URL = "http://2130706433/" },
		"IPv6 loopback":     func(in *Input) { in.URL = "http://[::1]/" },
		"odd port":          func(in *Input) { in.URL = "https://example.org:22/" },
		"user in URL":       func(in *Input) { in.URL = "https://user:pw@example.org/" },
		"no event":          func(in *Input) { in.Events = nil },
		"unknown event":     func(in *Input) { in.Events = []Event{"entry.exploded"} },
		"ping is not asked": func(in *Input) { in.Events = []Event{Ping} },
		"event twice":       func(in *Input) { in.Events = []Event{EntryDeleted, EntryDeleted} },
		"bad collection":    func(in *Input) { in.Collections = []string{"Articles"} },
		"collection twice":  func(in *Input) { in.Collections = []string{"a", "a"} },
		"too many":          func(in *Input) { in.Collections = slices.Repeat([]string{"a"}, maxCollections+1) },
	}
	for name, change := range cases {
		in := valid()
		change(&in)
		if _, _, err := s.Create(t.Context(), admin, in); !errors.Is(err, permission.ErrInvalid) {
			t.Errorf("%s: Create() = %v", name, err)
		}
	}
	w, _, err := s.Create(t.Context(), admin, Input{Name: "  Padded  ", URL: " https://example.org/hook ", Events: []Event{MediaCreated}})
	if err != nil || w.Name != "Padded" || w.URL != "https://example.org/hook" || w.Enabled {
		t.Errorf("a clean input: %+v, %v", w, err)
	}
	if _, err := s.Update(t.Context(), admin, "nope", valid()); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Update(unknown) = %v", err)
	}
	for name, err := range map[string]error{
		"rotate":     func() error { _, err := s.Rotate(t.Context(), admin, "nope"); return err }(),
		"test":       s.Test(t.Context(), admin, "nope"),
		"deliveries": func() error { _, err := s.Deliveries(t.Context(), admin, "nope", 5); return err }(),
	} {
		if !errors.Is(err, permission.ErrNotFound) {
			t.Errorf("%s(unknown) = %v", name, err)
		}
	}
}

// What is told goes to the webhooks that asked for it, enabled, for that collection, and only them.
func checkThePayload(t *testing.T, j *Job) {
	t.Helper()
	var doc map[string]any
	_ = json.Unmarshal(j.Body, &doc)
	data, _ := doc["data"].(map[string]any)
	if doc["id"] != j.ID || doc["event"] != "entry.published" || doc["created_at"] == nil ||
		data["collection"] != "articles" || data["id"] != "e1" || data["slug"] != "hello" || data["locale"] != "en" {
		t.Errorf("payload %s", j.Body)
	}
}

func TestNotifyReachesTheWebhooksThatAsked(t *testing.T) {
	s, store := newService(t)
	admin := session(t, "webhooks.manage")
	make := func(name string, enabled bool, collections []string, events ...Event) string {
		in := Input{Name: name, URL: "https://example.org/" + name, Events: events, Collections: collections, Enabled: enabled}
		w, _, err := s.Create(t.Context(), admin, in)
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
	all := make("all", true, nil, EntryPublished)
	articles := make("articles", true, []string{"articles"}, EntryPublished, MediaUpdated)
	off := make("off", false, nil, EntryPublished)
	other := make("other", true, nil, EntryDeleted)

	s.Notify(Notice{Event: EntryPublished, Collection: "articles", ID: "e1", Slug: "hello", Locale: "en"})
	s.Notify(Notice{Event: EntryPublished, Collection: "pages", ID: "e2"})
	s.Notify(Notice{Event: MediaUpdated, ID: "a1"})
	reached := func(id string) int {
		n := 0
		for _, j := range store.deliveries {
			if j.WebhookID == id {
				n++
			}
		}
		return n
	}
	if reached(all) != 2 || reached(articles) != 2 || reached(off) != 0 || reached(other) != 0 {
		t.Errorf("deliveries: all %d, articles %d, off %d, other %d; want 2, 2, 0, 0", reached(all), reached(articles), reached(off), reached(other))
	}
	checkThePayload(t, store.deliveries[0])

	// A ping goes to one webhook, whatever it asked for, even when it is off.
	if err := s.Test(t.Context(), admin, off); err != nil || reached(off) != 1 {
		t.Fatalf("Test() = %v, %d deliveries", err, reached(off))
	}
	log, err := s.Deliveries(t.Context(), admin, off, 10)
	if err != nil || len(log) != 1 || log[0].Event != Ping {
		t.Errorf("Deliveries() = %+v, %v", log, err)
	}

	s.Now = func() time.Time { return time.Unix(0, 0) }
	s.Notify(Notice{Event: EntryDeleted, ID: "x"})
	if !strings.Contains(string(store.deliveries[len(store.deliveries)-1].Body), "1970-01-01T00:00:00Z") {
		t.Error("the service's clock is not used")
	}
	// An event lost is logged, never raised: the write that caused it stands.
	store.failWith = errors.New("database down")
	s.Notify(Notice{Event: EntryPublished})
}
