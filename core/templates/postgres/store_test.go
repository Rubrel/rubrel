package postgres

import (
	"encoding/json"
	"errors"
	"net/netip"
	"testing"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/templates"
)

const user = "00000000-0000-0000-0000-00000000000a"

func fixture(t *testing.T) (*Store, *database.Pool) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, name) VALUES ('` + user + `', 'ana@example.com', 'Ana')`,
		`INSERT INTO schema_definitions (kind, handle, name, current_version) VALUES ('collection', 'articles', 'Articles', 1), ('collection', 'pages', 'Pages', 1)`,
	} {
		if _, err := db.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	return New(db), db
}

func line(action string) audit.Event {
	return audit.Event{Actor: audit.Actor{Kind: audit.User, ID: user}, Action: action, Address: netip.MustParseAddr("192.0.2.7"), Detail: json.RawMessage(`{}`)}
}

func logged(t *testing.T, db *database.Pool, action string) (n int) {
	t.Helper()
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE action = $1`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// F-EDIT-02, ADR 0080: a template belongs to one collection, and each change is logged with it.
func TestTemplatesRoundTrip(t *testing.T) {
	s, db := fixture(t)
	ctx := t.Context()
	saved, err := s.Save(ctx, "articles", user, templates.Template{Name: "Weekly", Description: "d", Data: json.RawMessage(`{"title":"T"}`)}, line("templates.save"))
	if err != nil || saved.ID == "" || saved.CreatedAt.IsZero() || string(saved.Data) != `{"title": "T"}` {
		t.Fatalf("Save = %+v, %v", saved, err)
	}
	if _, err := s.Save(ctx, "articles", user, templates.Template{Name: "alpha", Data: json.RawMessage(`{}`)}, line("templates.save")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, "pages", user, templates.Template{Name: "Weekly", Data: json.RawMessage(`{}`)}, line("templates.save")); err != nil {
		t.Fatalf("the same name in another collection: %v", err)
	}
	all, err := s.Templates(ctx, "articles")
	if err != nil || len(all) != 2 || all[0].Name != "alpha" || all[1].ID != saved.ID {
		t.Fatalf("Templates = %+v, %v", all, err)
	}
	if _, err := s.Save(ctx, "articles", user, templates.Template{Name: "WEEKLY", Data: json.RawMessage(`{}`)}, line("templates.save")); !errors.Is(err, permission.ErrConflict) {
		t.Errorf("a name used in the collection = %v", err)
	}
	if n := logged(t, db, "templates.save"); n != 3 {
		t.Errorf("%d save lines; want 3: a refused save leaves none", n)
	}
	if err := s.Delete(ctx, saved.ID, line("templates.delete")); err != nil || logged(t, db, "templates.delete") != 1 {
		t.Fatalf("Delete = %v", err)
	}
	for _, id := range []string{saved.ID, "not-an-id"} {
		if err := s.Delete(ctx, id, line("templates.delete")); !errors.Is(err, permission.ErrNotFound) {
			t.Errorf("Delete(%q) = %v", id, err)
		}
	}
	if n := logged(t, db, "templates.delete"); n != 1 {
		t.Errorf("%d delete lines; want 1", n)
	}
}

// F-EDIT-02: what the new entries of a collection start from belongs to that collection, not to its handle.
func TestTheStartOfACollection(t *testing.T) {
	s, db := fixture(t)
	ctx := t.Context()
	starts := func(collection, want string) {
		t.Helper()
		if got, err := s.Start(ctx, collection); err != nil || got != want {
			t.Errorf("Start(%s) = %q, %v; want %q", collection, got, err, want)
		}
	}
	starts("articles", "")
	for _, id := range []string{"faq", "article"} {
		if err := s.SetStart(ctx, "articles", id, line("templates.start")); err != nil {
			t.Fatal(err)
		}
		starts("articles", id)
	}
	starts("pages", "")
	if err := s.SetStart(ctx, "nope", "faq", line("templates.start")); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("an unknown collection = %v", err)
	}
	if n := logged(t, db, "templates.start"); n != 2 {
		t.Errorf("%d lines; want 2", n)
	}
	for _, q := range []string{
		`DELETE FROM schema_definitions WHERE handle = 'articles'`,
		`INSERT INTO schema_definitions (kind, handle, name, current_version) VALUES ('collection', 'articles', 'Articles', 1)`,
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	starts("articles", "")
	if err := s.SetStart(ctx, "articles", "faq", line("templates.start")); err != nil {
		t.Fatal(err)
	}
	starts("articles", "faq")
	db.Close()
	if _, err := s.Start(ctx, "articles"); err == nil {
		t.Error("Start() with the database closed succeeded")
	}
	if err := s.SetStart(ctx, "articles", "faq", line("templates.start")); err == nil {
		t.Error("SetStart() with the database closed succeeded")
	}
}

func TestACollectionThatIsNotThere(t *testing.T) {
	s, db := fixture(t)
	ctx := t.Context()
	if _, err := s.Templates(ctx, "nope"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Templates = %v", err)
	}
	if _, err := s.Save(ctx, "nope", user, templates.Template{Name: "x", Data: json.RawMessage(`{}`)}, line("templates.save")); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("Save = %v", err)
	}
	if err := s.Record(ctx, line("templates.save")); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := s.Templates(ctx, "articles"); err == nil {
		t.Error("Templates on a closed pool succeeded")
	}
}

func TestATemplateOutlivesItsAuthorButNotItsCollection(t *testing.T) {
	s, db := fixture(t)
	ctx := t.Context()
	if _, err := s.Save(ctx, "articles", user, templates.Template{Name: "x", Data: json.RawMessage(`{}`)}, line("templates.save")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.Templates(ctx, "articles"); len(all) != 1 {
		t.Fatalf("deleting the author deleted the template: %+v", all)
	}
	if _, err := db.Exec(ctx, `DELETE FROM schema_definitions WHERE handle = 'articles'`); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = db.QueryRow(ctx, `SELECT count(*) FROM entry_templates`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d templates left of a deleted collection", n)
	}
}
