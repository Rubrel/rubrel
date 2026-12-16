package botauth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/permission"
)

func TestOnlyWhoManagesSettingsAdministersAgents(t *testing.T) {
	s, store := newService(t)
	ctx := t.Context()
	admin := session(t, "settings.manage")
	a, err := s.CreateAgent(ctx, admin, Agent{Name: "Model", Token: "GPTBot", Policy: Block})
	if err != nil {
		t.Fatal(err)
	}
	nobody := session(t, "entries:articles.update", "settings.read", "audit.read")
	before := len(store.lines)
	for name, call := range map[string]func() error{
		"overview": func() error { _, err := s.Overview(ctx, nobody, 7); return err },
		"create": func() error {
			_, err := s.CreateAgent(ctx, nobody, Agent{Name: "x", Token: "xx", Policy: Allow})
			return err
		},
		"update": func() error {
			_, err := s.UpdateAgent(ctx, nobody, a.ID, Agent{Name: "x", Token: "xx", Policy: Allow})
			return err
		},
		"delete":   func() error { return s.DeleteAgent(ctx, nobody, a.ID) },
		"settings": func() error { _, err := s.SaveSettings(ctx, nobody, DefaultSettings()); return err },
	} {
		if err := call(); !errors.Is(err, permission.ErrForbidden) {
			t.Errorf("%s: error = %v, want a refusal", name, err)
		}
	}
	if len(store.lines) != before+5 || !strings.Contains(string(store.lines[before].Detail), "refused") || len(store.agents) != 1 {
		t.Errorf("the refusals are not all in the audit log: %d lines", len(store.lines)-before)
	}
	store.failWith = errBroken
	if err := s.DeleteAgent(ctx, nobody, a.ID); !errors.Is(err, errBroken) || !errors.Is(err, permission.ErrForbidden) {
		t.Errorf("a refusal that could not be recorded: %v", err)
	}
}

func TestAgentsAreCheckedBeforeTheyAreStored(t *testing.T) {
	s, _ := newService(t)
	admin := session(t, "settings.manage")
	long := strings.Repeat("a", 101)
	for name, a := range map[string]Agent{
		"no name":                      {Token: "GPTBot", Policy: Block},
		"a long name":                  {Name: long, Token: "GPTBot", Policy: Block},
		"nothing to match":             {Name: "x", Policy: Block},
		"a bad policy":                 {Name: "x", Token: "GPTBot", Policy: "maybe"},
		"an http origin":               {Name: "x", Origin: "http://bot.example", Policy: Block},
		"an origin path":               {Name: "x", Origin: "https://bot.example/dir", Policy: Block},
		"a bad token":                  {Name: "x", Token: "GPT Bot!", Policy: Block}, //nolint:gosec // G101: a product token, not a credential
		"a short token":                {Name: "x", Token: "G", Policy: Block},
		"a browser's name":             {Name: "x", Token: "Mozilla", Policy: Block},
		"a browser's name in capitals": {Name: "x", Token: "SAFARI", Policy: Block},
		"a limit of none":              {Name: "x", Token: "GPTBot", Policy: Limit},
		"a limit too large":            {Name: "x", Token: "GPTBot", Policy: Limit, Rate: 6001},
	} {
		if _, err := s.CreateAgent(t.Context(), admin, a); !errors.Is(err, permission.ErrInvalid) {
			t.Errorf("%s: CreateAgent error = %v", name, err)
		}
	}
	a, err := s.CreateAgent(t.Context(), admin, Agent{Name: " Bot ", Origin: "https://Bot.Example/", Token: " GPTBot ", Policy: Allow, Rate: 99}) //nolint:gosec // G101: a product token, not a credential
	if err != nil || a.Name != "Bot" || a.Origin != "https://bot.example" || a.Token != "GPTBot" || a.Rate != 0 {
		t.Fatalf("CreateAgent = %+v, %v", a, err)
	}
	if _, err := s.CreateAgent(t.Context(), admin, Agent{Name: "Again", Origin: "https://bot.example", Policy: Block}); !errors.Is(err, permission.ErrConflict) {
		t.Errorf("a second rule for the origin: %v", err)
	}
}

func TestChangingAgentsAndSettings(t *testing.T) {
	s, store := newService(t)
	ctx, admin := t.Context(), session(t, "settings.manage")
	changed := 0
	s.OnChange = func() { changed++ }
	a, err := s.CreateAgent(ctx, admin, Agent{Name: "Crawler", Token: "CCBot", Policy: Limit, Rate: 30})
	if err != nil {
		t.Fatal(err)
	}
	if a, err = s.UpdateAgent(ctx, admin, a.ID, Agent{Name: "Crawler", Token: "CCBot", Policy: Block}); err != nil || a.Policy != Block || a.ID == "" {
		t.Fatalf("UpdateAgent = %+v, %v", a, err)
	}
	if _, err := s.UpdateAgent(ctx, admin, "nobody", Agent{Name: "x", Token: "xx", Policy: Allow}); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("update of a missing rule: %v", err)
	}
	if _, err := s.UpdateAgent(ctx, admin, a.ID, Agent{}); !errors.Is(err, permission.ErrInvalid) {
		t.Errorf("update with nothing: %v", err)
	}
	tokens, err := s.Blocked(ctx)
	if err != nil || len(tokens) != 1 || tokens[0] != "CCBot" {
		t.Fatalf("Blocked = %v, %v", tokens, err)
	}
	checkTheSettings(t, s, admin)
	if err := s.DeleteAgent(ctx, admin, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAgent(ctx, admin, a.ID); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("delete twice: %v", err)
	}
	// create, update, settings x2, delete: each told the world once.
	if changed != 5 {
		t.Errorf("OnChange ran %d times", changed)
	}
	if len(store.lines) != 5 {
		t.Errorf("%d audit lines", len(store.lines))
	}
	for _, l := range store.lines {
		if !strings.HasPrefix(l.Action, "botauth.") {
			t.Errorf("audit action %q", l.Action)
		}
	}
}

func checkTheSettings(t *testing.T, s *Service, admin auth.Session) {
	t.Helper()
	ctx := t.Context()
	if _, err := s.SaveSettings(ctx, admin, Settings{DefaultPolicy: Limit, DefaultRate: 20, RetentionDays: 7}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]Settings{
		"a bad policy": {DefaultPolicy: "x", DefaultRate: 1, RetentionDays: 7},
		"a bad limit":  {DefaultPolicy: Limit, DefaultRate: 0, RetentionDays: 7},
		"no retention": {DefaultPolicy: Allow, DefaultRate: 1, RetentionDays: 0},
		"too long":     {DefaultPolicy: Allow, DefaultRate: 1, RetentionDays: 366},
	} {
		if _, err := s.SaveSettings(ctx, admin, in); !errors.Is(err, permission.ErrInvalid) {
			t.Errorf("%s: SaveSettings error = %v", name, err)
		}
	}
	if out, err := s.SaveSettings(ctx, admin, Settings{DefaultPolicy: Block, DefaultRate: 5, RetentionDays: 1}); err != nil || out.DefaultRate != 60 {
		t.Errorf("a rate that does not apply is reset: %+v, %v", out, err)
	}
}

func TestRulesAreKeptForAWhile(t *testing.T) {
	s, store := newService(t)
	clock := epoch
	s.Now = func() time.Time { return clock }
	admin := session(t, "settings.manage")
	if _, err := s.CreateAgent(t.Context(), admin, Agent{Name: "A", Token: "AAbot", Policy: Block}); err != nil {
		t.Fatal(err)
	}
	r, err := s.Rules(t.Context())
	if err != nil || len(r.Agents) != 1 {
		t.Fatalf("Rules = %+v, %v", r, err)
	}
	store.mu.Lock()
	store.agents = nil
	store.mu.Unlock()
	if r, _ := s.Rules(t.Context()); len(r.Agents) != 1 {
		t.Error("the rules were read again at once")
	}
	clock = clock.Add(time.Minute)
	if r, _ := s.Rules(t.Context()); len(r.Agents) != 0 {
		t.Error("the rules were not read again after their time")
	}
	store.failWith = errBroken
	clock = clock.Add(time.Hour)
	if _, err := s.Rules(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("Rules with the database down: %v", err)
	}
	if _, err := s.Blocked(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("Blocked with the database down: %v", err)
	}
	if _, err := s.Overview(t.Context(), admin, 7); !errors.Is(err, errBroken) {
		t.Errorf("Overview with the database down: %v", err)
	}
	store.failWith = nil
	store.settings = Settings{DefaultPolicy: Allow, DefaultRate: 1, RetentionDays: 1}
	o, err := s.Overview(t.Context(), admin, 1000)
	if err != nil || o.Days != maxDays || o.Settings.RetentionDays != 1 {
		t.Errorf("Overview = %+v, %v", o, err)
	}
}

func TestTheCountsAreWrittenAndOldOnesForgotten(t *testing.T) {
	s, store := newService(t)
	s.Traffic.Add(epoch, "https://bot.example", Verified, Served, "")
	stop := s.Maintain(t.Context(), 10*time.Millisecond)
	s.Traffic.Add(epoch, "https://bot.example", Verified, Served, "")
	deadline := time.Now().Add(2 * time.Second)
	for store.total("https://bot.example", Verified, Served) < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	s.Traffic.Add(epoch, "late", Claimed, Blocked, "x")
	stop()
	if store.total("https://bot.example", Verified, Served) != 2 || store.total("late", Claimed, Blocked) != 1 {
		t.Fatalf("counts = %v", store.counts)
	}
	// Pruning keeps what the retention says.
	want := epoch.Add(-30 * 24 * time.Hour)
	if !store.pruned.Equal(want) {
		t.Errorf("pruned before %v, want %v", store.pruned, want)
	}
	store.failWith = errBroken
	s.retain(t.Context())
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	s.retain(cancelled)
}

func TestRecorderFoldsWhatIsNotCountedForAndSaysWhenItLosesCounts(t *testing.T) {
	store := newMemoryStore()
	r := &Recorder{Sink: store}
	for i := range maxKinds + 5 {
		r.Add(epoch, "https://bot"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+strings.Repeat("y", i/26)+".example", Verified, Served, "")
	}
	r.Flush(t.Context())
	if store.total("other", Verified, Served) < 1 {
		t.Error("kinds past the limit were not folded")
	}
	r.Flush(t.Context()) // nothing to write
	store.failWith = errBroken
	r.Add(epoch, "", Human, Served, "")
	r.Flush(t.Context()) // lost, and logged
	if len(r.held) != 0 {
		t.Error("lost counts were held for ever")
	}
}
