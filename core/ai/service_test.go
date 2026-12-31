package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-IA-05, ADR 0098: nothing leaves without a consent, for the kinds of data it names, at the
// address it was given for.
func TestNothingLeavesWithoutConsent(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	id, err := f.Create(ctx, f.by, claude)
	f.must(err)
	f.must(f.SetKey(ctx, f.by, id, fakeKey))
	refused := func(when string, classes ...Class) {
		t.Helper()
		if _, _, err := f.Connect(ctx, id, classes...); !errors.Is(err, ErrNoConsent) {
			t.Errorf("%s: Connect() = %v", when, err)
		}
	}
	refused("before any consent")
	_, err = f.Test(ctx, f.by, id)
	f.want(err, ErrNoConsent)

	f.must(f.Consent(ctx, f.by, id, Agreement{BaseURL: claude.BaseURL, Classes: []Class{Text}}))
	if _, _, err := f.Connect(ctx, id, Text); err != nil {
		t.Errorf("with a consent: %v", err)
	}
	refused("for media, with a consent for text", Text, Media)

	f.Sessions = fresh(false) // taking it back never waits
	f.must(f.Revoke(ctx, f.by, id))
	refused("once revoked", Text)
	if len(f.sender.sent) != 0 {
		t.Fatalf("%d requests left", len(f.sender.sent))
	}
}

func TestAConsentNamesWhatAndWhere(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	p := f.provider(claude)
	give := func(id, address string, classes ...Class) error {
		return f.Consent(ctx, f.by, id, Agreement{BaseURL: address, Classes: classes})
	}
	f.want(give(p.ID, "https://elsewhere.example", Text), permission.ErrConflict)
	f.want(give(p.ID, claude.BaseURL), permission.ErrInvalid)
	f.want(give(p.ID, claude.BaseURL, "accounts"), permission.ErrInvalid)
	f.want(give("nope", claude.BaseURL, Text), permission.ErrNotFound)
	f.must(give(p.ID, claude.BaseURL, Media, Text, Media))
	if got := f.store.providers[p.ID].Consent; fmt.Sprint(got.Classes) != "[text media]" || got.GivenBy != "user-1" {
		t.Errorf("consent = %+v", got)
	}
	last := f.store.lines[len(f.store.lines)-1]
	if last.Action != "ai.consent.give" || !strings.Contains(string(last.Detail), `"classes":["text","media"]`) || !strings.Contains(string(last.Detail), `"ai":true`) {
		t.Errorf("audit line = %s %s", last.Action, last.Detail)
	}
}

// ADR 0098: a key goes to the destination it was given for, and to no other.
func TestAKeyIsBoundToItsDestination(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	p := f.provider(claude)
	sealed := f.store.sealed[p.ID]

	moved := p
	moved.BaseURL = "https://attacker.example"
	for name, q := range map[string]Provider{
		"address": moved, "kind": {ID: p.ID, Kind: OpenAI, BaseURL: p.BaseURL}, "row": {ID: "other", Kind: p.Kind, BaseURL: p.BaseURL},
	} {
		if _, err := f.Sealer.open(sealed, q); !errors.Is(err, ErrUnreadable) {
			t.Errorf("the key opens for another %s: %v", name, err)
		}
	}
	// Even when the row was changed behind the service's back.
	f.store.providers[p.ID] = moved
	_, _, err := f.Connect(ctx, p.ID, Text)
	f.want(err, ErrUnreadable)
	f.store.providers[p.ID] = p

	in := claude
	in.BaseURL = "https://attacker.example/"
	f.must(f.Update(ctx, f.by, p.ID, in))
	if got := f.store.providers[p.ID]; got.HasKey || got.Consent != nil || got.BaseURL != "https://attacker.example" {
		t.Errorf("after moving: %+v", got)
	}
}

func TestTheOperatorsKeyGoesToItsOriginOnly(t *testing.T) {
	env := map[string]string{AnthropicKeyEnv: fakeKey, OpenAIKeyEnv: fakeKey + "2", OpenAIURLEnv: "https://llm.example:443/v1"}
	keys, err := EnvKeysFrom(func(name string) string { return env[name] })
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kind    Kind
		address string
		want    bool
	}{
		{Anthropic, "https://api.anthropic.com", true},
		{Anthropic, "https://api.anthropic.com.attacker.example", false},
		{Anthropic, "http://api.anthropic.com", false},
		{OpenAI, "https://LLM.example/v1", true},
		{OpenAI, "https://llm.example:8443/v1", false},
		{OpenAI, "https://api.openai.com/v1", false},
		{OpenAI, "https://api.anthropic.com", false},
		{OpenAI, "://", false},
	} {
		if _, ok := keys.For(Provider{Kind: c.kind, BaseURL: c.address}); ok != c.want {
			t.Errorf("%s %s: %v", c.kind, c.address, ok)
		}
	}
	for name, value := range map[string]string{OpenAIURLEnv: "http://llm.example", AnthropicKeyEnv: "two words"} {
		if _, err := EnvKeysFrom(func(n string) string { return map[string]string{name: value}[n] }); err == nil || strings.Contains(err.Error(), "two words") {
			t.Errorf("%s=%s: %v", name, value, err)
		}
	}
}

func TestWhichKeyIsUsed(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	p := f.provider(claude)
	connect := func() error {
		_, _, err := f.Connect(ctx, p.ID, Text)
		return err
	}
	f.must(connect())
	sealer := f.Sealer
	f.Sealer = nil
	f.want(connect(), ErrUnavailable)
	f.want(f.SetKey(ctx, f.by, p.ID, fakeKey), ErrUnavailable)
	f.Sealer = sealer
	f.store.sealed[p.ID] = []byte("short")
	f.want(connect(), ErrUnreadable)

	f.must(f.RemoveKey(ctx, f.by, p.ID))
	f.want(connect(), ErrNoKey)
	f.EnvKeys = EnvKeys{envTarget{Anthropic, claude.BaseURL}: Key{fakeKey}}
	f.must(connect())

	f.want(f.RemoveKey(ctx, f.by, "nope"), permission.ErrNotFound)
	f.want(f.SetKey(ctx, f.by, "nope", fakeKey), permission.ErrNotFound)
	f.want(f.SetKey(ctx, f.by, p.ID, "with a space"), permission.ErrInvalid)
}

// A model on the operator's own network is reached over HTTP, without a key.
func TestAKeyNeverTravelsInTheClear(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.Clients.Local = localSender{f.sender}
	id, err := f.Create(ctx, f.by, Input{Name: "Local", Kind: OpenAI, BaseURL: "http://llm.internal/v1"})
	f.must(err)
	f.want(f.SetKey(ctx, f.by, id, fakeKey), permission.ErrInvalid)
	f.must(f.Consent(ctx, f.by, id, Agreement{BaseURL: "http://llm.internal/v1", Classes: Classes}))
	models, err := f.Test(ctx, f.by, id)
	if err != nil || fmt.Sprint(models) != "[a b]" || f.sender.sent[0].Header.Get("Authorization") != "" {
		t.Errorf("Test() = %v, %v, %v", models, err, f.sender.sent)
	}
}

// Whoever does not manage the settings, or did not prove who they are lately, changes nothing.
func TestWhoMayDecide(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	p := f.provider(claude)
	actions := map[string]func() error{
		"ai.providers.list":   func() error { _, err := f.List(ctx, f.by); return err },
		"ai.consent.revoke":   func() error { return f.Revoke(ctx, f.by, p.ID) },
		"ai.providers.create": func() error { _, err := f.Create(ctx, f.by, claude); return err },
		"ai.providers.update": func() error { return f.Update(ctx, f.by, p.ID, claude) },
		"ai.providers.delete": func() error { return f.Delete(ctx, f.by, p.ID) },
		"ai.providers.test":   func() error { _, err := f.Test(ctx, f.by, p.ID); return err },
		"ai.key.set":          func() error { return f.SetKey(ctx, f.by, p.ID, fakeKey) },
		"ai.key.remove":       func() error { return f.RemoveKey(ctx, f.by, p.ID) },
		"ai.consent.give": func() error {
			return f.Consent(ctx, f.by, p.ID, Agreement{BaseURL: claude.BaseURL, Classes: Classes})
		},
	}
	refusedAs := func(name, reason string) {
		t.Helper()
		last := f.store.lines[len(f.store.lines)-1]
		var detail map[string]any
		_ = json.Unmarshal(last.Detail, &detail)
		if last.Action != name || last.Actor.Kind != audit.User || detail["outcome"] != "refused" || detail["reason"] != reason {
			t.Errorf("%s: audit line %s %s", name, last.Action, last.Detail)
		}
	}
	f.Sessions = fresh(false)
	for name, act := range actions {
		if unhurried[name] {
			f.must(act())
			continue
		}
		f.want(act(), accounts.ErrReauth)
		refusedAs(name, "reauthentication")
	}
	f.Sessions, f.by = fresh(true), sessionOf(permission.Role{Handle: "editor"})
	for name, act := range actions {
		f.want(act(), permission.ErrForbidden)
		refusedAs(name, "permission")
	}
	if len(f.sender.sent) != 0 {
		t.Errorf("%d requests left", len(f.sender.sent))
	}
}

func TestTheConnectionTestIsRecorded(t *testing.T) {
	f := newFixture(t)
	p := f.provider(claude)
	for _, c := range []struct {
		status  int
		outcome string
	}{{200, `"outcome":"answered"`}, {401, `"outcome":"failed","reason":"the provider refused the API key (401)"`}} {
		f.sender.answer.Status = c.status
		_, err := f.Test(t.Context(), f.by, p.ID)
		if last := f.store.lines[len(f.store.lines)-1]; (err == nil) != (c.status == 200) || !strings.Contains(string(last.Detail), c.outcome) {
			t.Errorf("%d: %v, %s", c.status, err, last.Detail)
		}
	}
}

func TestInputsAreChecked(t *testing.T) {
	f := newFixture(t)
	f.Clients.Local = outbound.New(outbound.LocalAI(outbound.Policy{}))
	for name, change := range map[string]func(*Input){
		"no name":        func(in *Input) { in.Name = " " },
		"a long name":    func(in *Input) { in.Name = strings.Repeat("é", 101) },
		"a kind":         func(in *Input) { in.Kind = "gopher" },
		"a model":        func(in *Input) { in.Model = "a b" },
		"a long address": func(in *Input) { in.BaseURL = "https://a.example/" + strings.Repeat("a", 2048) },
		"not a URL":      func(in *Input) { in.BaseURL = "https://%zz" },
		"a scheme":       func(in *Input) { in.BaseURL = "ftp://a.example" },
		"a password":     func(in *Input) { in.BaseURL = "https://me:secret@a.example" },
		"loopback":       func(in *Input) { in.BaseURL = "https://127.0.0.1" },
		"metadata":       func(in *Input) { in.BaseURL = "https://169.254.169.254" },
		"plain HTTP":     func(in *Input) { in.BaseURL = "http://a.example" },
		"a query":        func(in *Input) { in.BaseURL = "https://a.example?key=1" },
	} {
		in := claude
		change(&in)
		_, err := f.Create(t.Context(), f.by, in)
		f.want(err, permission.ErrInvalid)
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
		f.want(f.Update(t.Context(), f.by, "id", in), permission.ErrInvalid)
	}
}

func TestKeysNeverPrint(t *testing.T) {
	key, err := NewKey(" " + fakeKey + "\n")
	if err != nil || key.hint() != "wxyz" {
		t.Fatalf("hint %q, %v", key.hint(), err)
	}
	if (Key{"0123456789"}).hint() != "" {
		t.Error("a short key shows its end")
	}
	encoded, _ := json.Marshal(map[string]any{"key": key})
	var logged strings.Builder
	slog.New(slog.NewTextHandler(&logged, nil)).Info("x", "key", key)
	for _, shown := range []string{fmt.Sprintf("%v %+v %#v %s %q", key, key, key, key, key), string(encoded), logged.String()} {
		if strings.Contains(shown, "wxyz") || !strings.Contains(shown, redacted) {
			t.Errorf("printed as %s", shown)
		}
	}
	if _, err := NewSealer("short"); err == nil {
		t.Error("a short RUBREL_SECRET_KEY was accepted")
	}
}
