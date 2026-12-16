package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/webhooks"
	webhookspg "github.com/rubrel/rubrel/core/webhooks/postgres"
)

// followed is content with everything that follows a change of it (ADR 0088): a page cache and a search
// that count what they are told, and the real queue of webhook deliveries.
type followed struct {
	t                   *testing.T
	db                  *database.Pool
	service             *content.Service
	purges, forgettings int
	// atPurge looks at the database as the purge runs, over another connection than the writer's.
	atPurge func()
}

type spiedPages struct{ f *followed }

func (s spiedPages) Purge(...string) int {
	s.f.purges++
	if s.f.atPurge != nil {
		s.f.atPurge()
	}
	return 0
}

func (f *followed) Purge() { f.forgettings++ }

func newFollowed(t *testing.T) *followed {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	f := &followed{t: t, db: db}
	store := webhookspg.New(db)
	hooks := webhookParts{service: &webhooks.Service{Store: store}}
	receiver := webhooks.Webhook{Name: "r", URL: "https://example.com/hook", Events: webhooks.Events, Enabled: true}
	if _, err := store.Create(t.Context(), receiver, []byte("sealed"), audit.New(t.Context(), audit.Actor{Kind: audit.Anonymous}, "webhooks.create", "")); err != nil {
		t.Fatal(err)
	}
	f.service = content.NewService(postgres.NewRepository(db),
		content.WithOnChange(contentChanged(spiedPages{f}, f, hooks.notifyContent)))
	return f
}

func (f *followed) count(query string, args ...any) (n int) {
	f.t.Helper()
	if err := f.db.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// told is how often each follower was told so far.
func (f *followed) told() [3]int {
	f.t.Helper()
	return [3]int{f.purges, f.forgettings, f.count(`SELECT count(*) FROM webhook_deliveries`)}
}

// silent runs a write that must fail, and fails the test if anything followed it.
func (f *followed) silent(name string, write func() error) {
	f.t.Helper()
	before := f.told()
	if err := write(); err == nil {
		f.t.Errorf("%s: the write was accepted", name)
	}
	if after := f.told(); after != before {
		f.t.Errorf("%s: purges, forgettings and deliveries went from %v to %v", name, before, after)
	}
}

const titled = `{"type": "object", "required": ["title"], "properties": {"title": {"type": "string"}}}`

// seed makes a sorted collection with one draft, and checks that writes are followed.
func (f *followed) seed() content.Entry {
	f.t.Helper()
	ctx := f.t.Context()
	_, err := f.service.CreateCollection(ctx, content.Collection{Handle: "news", Name: "News", Sort: content.SortManual}, json.RawMessage(titled))
	if err != nil {
		f.t.Fatal(err)
	}
	before := f.told()
	e, err := f.service.CreateEntry(ctx, content.Entry{Collection: "news", Slug: "a", Data: json.RawMessage(`{"title": "A"}`)})
	if err != nil {
		f.t.Fatal(err)
	}
	if want := [3]int{before[0] + 1, before[1] + 1, before[2] + 1}; f.told() != want {
		f.t.Fatalf("a created entry: told %v, want %v", f.told(), want)
	}
	return e
}

// writes are the writes of an entry that exists, one of each kind that can be followed.
func (f *followed) writes(e content.Entry) map[string]func() error {
	ctx := f.t.Context()
	other := content.Entry{Collection: "news", Slug: "b", Data: json.RawMessage(`{"title": "B"}`)}
	return map[string]func() error{
		"create":  func() error { _, err := f.service.CreateEntry(ctx, other); return err },
		"update":  func() error { _, err := f.service.UpdateEntry(ctx, e); return err },
		"publish": func() error { _, err := f.service.Publish(ctx, "news", e.ID, content.Transition{}); return err },
		"reorder": func() error { return f.service.Reorder(ctx, "news", []string{e.ID}) },
		"delete":  func() error { return f.service.DeleteEntry(ctx, "news", e.ID) },
		"schema": func() error {
			_, err := f.service.ReviseSchema(ctx, "news", 1, json.RawMessage(`{"type": "object"}`))
			return err
		},
	}
}

// ADR 0012, 0077, 0088: a refused write purges nothing and sends nothing.
func TestARefusedWriteIsFollowedByNothing(t *testing.T) {
	f := newFollowed(t)
	e := f.seed()
	ctx := t.Context()
	invalid := e
	invalid.Data = json.RawMessage(`{}`)
	f.silent("invalid data", func() error { _, err := f.service.UpdateEntry(ctx, invalid); return err })
	f.silent("a slug already taken", func() error {
		_, err := f.service.CreateEntry(ctx, content.Entry{Collection: "news", Slug: "a", Data: e.Data})
		return err
	})
	f.silent("a stale update", func() error {
		_, err := f.service.UpdateEntryIf(ctx, e, content.Expect{Revision: 99})
		return err
	})
	f.silent("a stale publication", func() error {
		_, err := f.service.Publish(ctx, "news", e.ID, content.Transition{Revision: 99})
		return err
	})
	var reads permission.Role
	for _, action := range []capability.Action{capability.Read, capability.Update} {
		reads.Grants = append(reads.Grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: "news", Action: action}, Scope: permission.All})
	}
	mayNot := auth.WithPrincipal(ctx, auth.UserPrincipal("writer", permission.Compile(reads)))
	f.silent("a publication by someone who may not publish", func() error {
		_, err := f.service.Publish(mayNot, "news", e.ID, content.Transition{})
		if !errors.Is(err, content.ErrForbidden) {
			t.Errorf("Publish() = %v, want ErrForbidden", err)
		}
		return err
	})
	f.silent("an unknown entry in an order", func() error {
		return f.service.Reorder(ctx, "news", []string{e.ID, "00000000-0000-0000-0000-000000000000"})
	})
	f.silent("a schema that loses data", func() error {
		_, err := f.service.ReviseSchema(ctx, "news", 1, json.RawMessage(`{"type": "object", "properties": {"title": {"type": "integer"}}}`))
		var loss *content.DataLossError
		if !errors.As(err, &loss) {
			t.Errorf("ReviseSchema() = %v, want a data loss", err)
		}
		return err
	})
	f.silent("a collection with entries", func() error { return f.service.DeleteCollection(ctx, "news") })
}

// A write the database rolls back at COMMIT, after every statement of it succeeded, is followed by
// nothing: what follows a change comes after its commit.
func TestARolledBackWriteIsFollowedByNothing(t *testing.T) {
	f := newFollowed(t)
	e := f.seed()
	_, err := f.db.Exec(t.Context(), `CREATE FUNCTION refuse_commit() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RAISE EXCEPTION 'refused at commit'; END $$;
		CREATE CONSTRAINT TRIGGER refuse_commit AFTER INSERT ON audit_log DEFERRABLE INITIALLY DEFERRED
		FOR EACH ROW EXECUTE FUNCTION refuse_commit()`)
	if err != nil {
		t.Fatal(err)
	}
	for name, write := range f.writes(e) {
		f.silent(name, write)
	}
}

// The purge runs once the write is visible to everyone: one that ran before would let a concurrent
// request cache the old page again.
func TestThePurgeFollowsTheCommit(t *testing.T) {
	f := newFollowed(t)
	e := f.seed()
	published := 0
	f.atPurge = func() {
		published = f.count(`SELECT count(*) FROM entries WHERE id = $1 AND published_revision IS NOT NULL`, e.ID)
	}
	before := f.told()
	if _, err := f.service.Publish(t.Context(), "news", e.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	if want := [3]int{before[0] + 1, before[1] + 1, before[2] + 1}; f.told() != want || published != 1 {
		t.Errorf("told %v, want %v; published when purged: %d", f.told(), want, published)
	}
}
