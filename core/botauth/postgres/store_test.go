package postgres

import (
	"encoding/json"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/botauth"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
)

func testStore(t *testing.T) (*Store, *database.Pool) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return New(db), db
}

func line(action string) audit.Event {
	return audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u1"}, Action: action, Address: netip.MustParseAddr("192.0.2.7"), Detail: json.RawMessage(`{}`)}
}

func count(t *testing.T, db *database.Pool, query string, args ...any) (n int) {
	t.Helper()
	if err := db.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ADR 0085: rules are stored with their audit line in one transaction.
func TestRulesRoundTrip(t *testing.T) {
	s, db := testStore(t)
	ctx := t.Context()
	a, err := s.CreateAgent(ctx, botauth.Agent{Name: "Model", Origin: "https://bot.example", Token: "GPTBot", Policy: botauth.Limit, Rate: 30}, line("botauth.agent.create"))
	if err != nil || a.ID == "" || a.Origin != "https://bot.example" || a.Rate != 30 || a.CreatedAt.IsZero() {
		t.Fatalf("CreateAgent = %+v, %v", a, err)
	}
	onlyToken, err := s.CreateAgent(ctx, botauth.Agent{Name: "Crawler", Token: "CCBot", Policy: botauth.Block}, line("botauth.agent.create"))
	if err != nil || onlyToken.Origin != "" {
		t.Fatalf("a rule with a token only = %+v, %v", onlyToken, err)
	}
	all, err := s.Agents(ctx)
	if err != nil || len(all) != 2 || all[0].Name != "Crawler" {
		t.Fatalf("Agents = %+v, %v", all, err)
	}
	a.Policy, a.Rate = botauth.Allow, 0
	if a, err = s.UpdateAgent(ctx, a, line("botauth.agent.update")); err != nil || a.Policy != botauth.Allow || a.Rate != 0 {
		t.Fatalf("UpdateAgent = %+v, %v", a, err)
	}
	if err := s.DeleteAgent(ctx, onlyToken.ID, line("botauth.agent.delete")); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action LIKE 'botauth.%'`); n != 4 {
		t.Errorf("%d audit lines, want 4", n)
	}
	if err := s.Record(ctx, line("botauth.list")); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u1"}, Action: "botauth.list"}); err != nil {
		t.Fatalf("a line without an address or detail: %v", err)
	}
}

func TestRulesThatCannotBeStored(t *testing.T) {
	s, db := testStore(t)
	ctx := t.Context()
	a := botauth.Agent{Name: "Model", Origin: "https://bot.example", Token: "GPTBot", Policy: botauth.Block}
	made, err := s.CreateAgent(ctx, a, line("botauth.agent.create"))
	if err != nil {
		t.Fatal(err)
	}
	// The same origin, or the same token in another case, is a conflict, and leaves no audit line.
	for name, other := range map[string]botauth.Agent{
		"origin": {Name: "Other", Origin: "https://bot.example", Policy: botauth.Block},
		"token":  {Name: "Other", Token: "gptbot", Policy: botauth.Block},
	} {
		if _, err := s.CreateAgent(ctx, other, line("botauth.agent.create")); !errors.Is(err, permission.ErrConflict) {
			t.Errorf("same %s: error = %v", name, err)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action = 'botauth.agent.create'`); n != 1 {
		t.Errorf("%d creation lines for one rule", n)
	}
	missing := botauth.Agent{ID: "00000000-0000-0000-0000-000000000000", Name: "x", Token: "xx", Policy: botauth.Allow}
	if _, err := s.UpdateAgent(ctx, missing, line("botauth.agent.update")); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("update of a missing rule: %v", err)
	}
	if err := s.DeleteAgent(ctx, "not-a-uuid", line("botauth.agent.delete")); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("delete of an id that is not one: %v", err)
	}
	if err := s.DeleteAgent(ctx, missing.ID, line("botauth.agent.delete")); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("delete of a missing rule: %v", err)
	}
	// The database refuses what the service never sends.
	for name, bad := range map[string]botauth.Agent{
		"nothing to match": {Name: "x", Policy: botauth.Allow},
		"a limit of none":  {Name: "x", Token: "xx", Policy: botauth.Limit},
		"a bad policy":     {Name: "x", Token: "xx", Policy: "maybe"},
	} {
		if _, err := s.CreateAgent(ctx, bad, line("botauth.agent.create")); err == nil {
			t.Errorf("%s was stored", name)
		}
	}
	_ = made
}

func TestSettings(t *testing.T) {
	s, _ := testStore(t)
	ctx := t.Context()
	got, err := s.Settings(ctx)
	if err != nil || got != botauth.DefaultSettings() {
		t.Fatalf("Settings = %+v, %v; want the defaults", got, err)
	}
	want := botauth.Settings{DefaultPolicy: botauth.Limit, DefaultRate: 20, RetentionDays: 7}
	if err := s.SaveSettings(ctx, want, line("botauth.settings.update")); err != nil {
		t.Fatal(err)
	}
	if got, err = s.Settings(ctx); err != nil || got != want {
		t.Fatalf("Settings = %+v, %v", got, err)
	}
}

// The counts add up per hour, and what is older than the retention is forgotten.
func TestTrafficCounts(t *testing.T) {
	s, db := testStore(t)
	ctx := t.Context()
	hour := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	bot := botauth.Count{Bucket: hour, Agent: "https://bot.example", Class: botauth.Verified, Decision: botauth.Served, Requests: 3}
	more := bot
	more.Requests = 4
	next := bot
	next.Bucket, next.Requests = hour.Add(time.Hour), 1
	blocked := botauth.Count{Bucket: hour, Agent: "GPTBot", Class: botauth.Claimed, Decision: botauth.Blocked, Reason: botauth.ReasonUnchecked, Requests: 9}
	old := botauth.Count{Bucket: hour.Add(-90 * 24 * time.Hour), Agent: "", Class: botauth.Human, Decision: botauth.Served, Requests: 5}
	for _, batch := range [][]botauth.Count{{bot, blocked, old}, {more, next}, nil} {
		if err := s.AddTraffic(ctx, batch); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Traffic(ctx, hour.Add(-time.Hour))
	if err != nil || len(got) != 2 {
		t.Fatalf("Traffic = %+v, %v", got, err)
	}
	if got[0].Agent != "GPTBot" || got[0].Requests != 9 || got[1].Requests != 8 || !got[1].LastSeen.Equal(hour.Add(time.Hour)) {
		t.Errorf("Traffic = %+v", got)
	}
	if n, err := s.Prune(ctx, hour.Add(-30*24*time.Hour)); err != nil || n != 1 {
		t.Fatalf("Prune = %d, %v", n, err)
	}
	if n := count(t, db, `SELECT count(*) FROM agent_traffic`); n != 3 {
		t.Errorf("%d rows left", n)
	}
	// The database keeps a count of nothing out.
	if err := s.AddTraffic(ctx, []botauth.Count{{Bucket: hour, Class: "robot", Decision: botauth.Served, Requests: 1}}); err == nil {
		t.Error("a count of a class that does not exist was stored")
	}
}
