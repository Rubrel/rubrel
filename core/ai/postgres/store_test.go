package postgres

import (
	"errors"
	"fmt"
	"net/netip"
	"testing"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
)

type fixture struct {
	*testing.T
	*Store
	db *database.Pool
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return fixture{t, New(db), db}
}

func (f fixture) must(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func (f fixture) want(err, wanted error) {
	f.Helper()
	if !errors.Is(err, wanted) {
		f.Errorf("got %v, want %v", err, wanted)
	}
}

func (f fixture) count(query string, args ...any) (n int) {
	f.Helper()
	f.must(f.db.QueryRow(f.Context(), query, args...).Scan(&n))
	return n
}

func line(action string) audit.Event {
	return audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u1"}, Action: action, Address: netip.MustParseAddr("192.0.2.7")}
}

const (
	first  = "00000000-0000-4000-8000-000000000001"
	second = "00000000-0000-4000-8000-000000000002"
)

func sample(id, name string) ai.Provider {
	return ai.Provider{ID: id, Name: name, Kind: ai.Anthropic, BaseURL: "https://api.example", Model: "m"}
}

// configured is a provider with a key and a consent for both kinds of data.
func (f fixture) configured(id, name string) ai.Provider {
	f.Helper()
	p := sample(id, name)
	f.must(f.Create(f.Context(), p, line("create")))
	f.must(f.SetKey(f.Context(), p, []byte("sealed"), "wxyz", line("key")))
	f.must(f.Consent(f.Context(), p, []ai.Class{ai.Text, ai.Media}, "u1", line("consent")))
	return p
}

// Spec: F-IA-05, ADR 0098, ADR 0099.
func TestProvidersKeysAndConsents(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	var user string
	f.must(f.db.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ('ada@example.test', 'Ada') RETURNING id::text`).Scan(&user))
	p := f.configured(first, "B")
	f.must(f.Consent(ctx, p, []ai.Class{ai.Text}, user, line("consent")))
	f.must(f.Create(ctx, sample(second, "a"), line("create")))

	got, sealed, err := f.Provider(ctx, first)
	if err != nil || string(sealed) != "sealed" || !got.HasKey || got.KeyHint != "wxyz" || got.Consent == nil ||
		fmt.Sprint(got.Consent.Classes) != "[text]" || got.Consent.GivenByName != "Ada" || got.Consent.GivenAt.IsZero() {
		t.Fatalf("provider = %+v %+v, %v", got, got.Consent, err)
	}
	all, err := f.Providers(ctx)
	if err != nil || len(all) != 2 || all[0].Name != "a" || all[0].Consent != nil || all[0].HasKey {
		t.Fatalf("providers = %+v, %v", all, err)
	}
	// The consent before is ended, and kept.
	if n := f.count(`SELECT count(*) FROM ai_consents WHERE revoked_at IS NOT NULL AND revoked_by = $1`, user); n != 1 {
		t.Errorf("%d ended consents", n)
	}

	// A new name keeps both; a new address keeps neither.
	p.Name = "C"
	f.must(f.Update(ctx, p, "u2", line("update")))
	if got, _, _ := f.Provider(ctx, first); got.Consent == nil || !got.HasKey {
		t.Errorf("renamed: %+v", got)
	}
	old := p
	p.BaseURL = "https://elsewhere.example"
	f.must(f.Update(ctx, p, "u2", line("update")))
	if got, sealed, _ := f.Provider(ctx, first); got.Consent != nil || got.HasKey || sealed != nil || got.KeyHint != "" {
		t.Errorf("moved: %+v", got)
	}
	if n := f.count(`SELECT count(*) FROM ai_consents WHERE revoked_by = 'u2'`); n != 1 {
		t.Errorf("%d consents ended by the move", n)
	}
	// What was decided for the old address does not land on the new one.
	f.want(f.SetKey(ctx, old, []byte("x"), "", line("key")), permission.ErrConflict)
	f.want(f.Consent(ctx, old, []ai.Class{ai.Text}, "u1", line("consent")), permission.ErrConflict)
}

func TestRevokingAndDeleting(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.configured(first, "A")
	f.must(f.Revoke(ctx, first, "u2", line("revoke")))
	if got, _, _ := f.Provider(ctx, first); got.Consent != nil {
		t.Errorf("still consented: %+v", got.Consent)
	}
	f.want(f.Revoke(ctx, first, "u2", line("revoke")), permission.ErrNotFound)
	f.configured(second, "B")
	f.must(f.Delete(ctx, second, "u3", line("delete")))
	// The record of the agreement outlives the provider.
	if n := f.count(`SELECT count(*) FROM ai_consents WHERE provider_id IS NULL AND provider_name = 'B' AND revoked_by = 'u3'`); n != 1 {
		t.Errorf("%d records left", n)
	}
	f.must(f.Record(ctx, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u1"}, Action: "refusal"}))
	if n := f.count(`SELECT count(*) FROM audit_log`); n != 9 {
		t.Errorf("%d audit lines", n)
	}
}

// A change that does not apply leaves nothing behind, not even its audit line.
func TestChangesThatDoNotApply(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.must(f.Create(ctx, sample(first, "A"), line("create")))
	f.want(f.Create(ctx, sample(second, "a"), line("create")), permission.ErrConflict)
	f.want(f.Update(ctx, sample(second, "B"), "u", line("update")), permission.ErrNotFound)
	f.want(f.Delete(ctx, second, "u", line("delete")), permission.ErrNotFound)
	f.want(f.Delete(ctx, "not-an-id", "u", line("delete")), permission.ErrNotFound)
	if _, _, err := f.Provider(ctx, second); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Provider() = %v", err)
	}
	if n := f.count(`SELECT count(*) FROM audit_log`); n != 1 {
		t.Errorf("%d audit lines", n)
	}
	f.db.Close()
	if err := f.Create(ctx, sample(second, "B"), line("create")); err == nil || errors.Is(err, permission.ErrNotFound) {
		t.Errorf("a closed database = %v", err)
	}
}
