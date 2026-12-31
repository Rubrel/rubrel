package postgres

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/media"
)

// Spec: F-MED-01, F-MED-05, F-MED-06, ADR-0049: the assets table.

func open(t *testing.T) (*pgxpool.Pool, *Repository) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	return db, NewRepository(db)
}

var line = audit.New(context.Background(), audit.Actor{Kind: audit.User, ID: "tester"}, "assets.test", "assets/")

func create(t *testing.T, r *Repository, key, name string, width int) media.Asset {
	t.Helper()
	a, err := r.Create(t.Context(), media.Asset{Library: media.DefaultLibrary, Filename: name, MIMEType: "image/png", Size: 3,
		SHA256: "abc", StorageKey: key, Width: width, Height: width, UploadedBy: "u1"}, line)
	if err != nil {
		t.Fatalf("Create() = %v", err)
	}
	return a
}

// Spec: F-EDIT-01, ADR-0102: the library narrows to what a player takes.
func TestAssetsNarrowToAKindOfPlayer(t *testing.T) {
	_, r := open(t)
	want := map[string]string{}
	for kind, mime := range map[string]string{media.KindVideo: "video/webm", media.KindAudio: "audio/mpeg", media.KindCaptions: "text/vtt", "": "application/pdf"} {
		a, err := r.Create(t.Context(), media.Asset{Library: media.DefaultLibrary, Filename: "f", MIMEType: mime, Size: 3, SHA256: mime, StorageKey: mime}, line)
		if err != nil {
			t.Fatal(err)
		}
		want[kind] = a.ID
	}
	for _, kind := range []string{media.KindVideo, media.KindAudio, media.KindCaptions} {
		page, err := r.Assets(t.Context(), media.Query{Kind: kind, Limit: 10})
		if err != nil || len(page.Assets) != 1 || page.Assets[0].ID != want[kind] {
			t.Errorf("%s: %+v, %v", kind, page.Assets, err)
		}
	}
}

func TestAssetsRoundTrip(t *testing.T) {
	db, r := open(t)
	ctx := t.Context()
	created := create(t, r, "originals/a.png", "Photo_1.png", 10)
	day := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	changed := created
	changed.FocalPoint = media.FocalPoint{X: 0.25, Y: 0.75}
	changed.Crops = map[string]media.Rect{"square": {X: 1, Y: 1, Width: 5, Height: 5}}
	changed.Alt, changed.Credit, changed.License, changed.ExpiresOn = "A pixel", "Ada", "CC0", &day
	changed.Data = []byte(`{"k": 1}`)
	edit := line
	edit.Target = "assets/" + created.ID
	if _, err := r.Update(ctx, changed, edit); err != nil {
		t.Fatalf("Update() = %v", err)
	}
	got, err := r.Asset(ctx, created.ID)
	if err != nil || got.FocalPoint != changed.FocalPoint || got.Crops["square"] != changed.Crops["square"] || got.Alt != "A pixel" ||
		got.Credit != "Ada" || got.License != "CC0" || !got.ExpiresOn.Equal(day) || string(got.Data) != `{"k": 1}` || got.UploadedBy != "u1" {
		t.Fatalf("Asset() = %+v, %v", got, err)
	}
	if got, err = r.Update(ctx, media.Asset{ID: created.ID}, edit); err != nil || len(got.Crops) != 0 || got.Data != nil || got.ExpiresOn != nil {
		t.Fatalf("Update() to nothing = %+v, %v", got, err)
	}
	if err := r.Delete(ctx, created.ID, edit); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
	var lines int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE target = $1`, edit.Target).Scan(&lines); err != nil || lines != 4 {
		t.Fatalf("audit lines = %d, %v; want one per write", lines, err)
	}
}

// Spec: F-MED-05. A page is read in order from an index, and the duplicates of its files by their sha256, whatever
// the size of the library and whether PostgreSQL has statistics on it yet: a large import has none until the next
// ANALYZE. Files imported together share their date, so the ID is part of the order.
func TestAPageReadsOnlyItsOwnFiles(t *testing.T) {
	db, r := open(t)
	if _, err := db.Exec(t.Context(), `INSERT INTO assets (filename, mime_type, size, sha256, storage_key)
		SELECT 'photo-' || n || '.jpg', 'image/jpeg', 1, md5(n::text), 'bulk/' || n FROM generate_series(1, 50000) AS n`); err != nil {
		t.Fatalf("insert = %v", err)
	}
	first, err := r.Assets(t.Context(), media.Query{Limit: 50})
	if err != nil {
		t.Fatalf("Assets() = %v", err)
	}
	created, id, err := media.ParseCursor(first.Next)
	if err != nil {
		t.Fatalf("ParseCursor() = %v", err)
	}
	for _, statement := range []string{"VACUUM assets", "ANALYZE assets"} { // VACUUM counts the rows, and nothing else
		if _, err := db.Exec(t.Context(), statement); err != nil {
			t.Fatalf("%s = %v", statement, err)
		}
		for name, args := range map[string][]any{
			"first page":  {"%%", "", nil, nil, "", 51, false, ""},
			"next page":   {"%%", "", nil, created, id, 51, false, ""},
			"one library": {"%%", "", nil, nil, "", 51, false, media.DefaultLibrary},
		} {
			got := plan(t, db, listAssets, args...)
			if strings.Contains(got, "Sort Key: assets.") || strings.Contains(got, "Seq Scan") || !strings.Contains(got, "Index Cond: (sha256 = assets.sha256)") {
				t.Errorf("after %s, %s: the plan reads more than the page:\n%s", statement, name, got)
			}
		}
	}
}

// plan is what PostgreSQL would do for a query. The simple protocol gives it the values, as it has them when it runs one.
func plan(t *testing.T, db *pgxpool.Pool, query string, args ...any) string {
	t.Helper()
	rows, _ := db.Query(t.Context(), "EXPLAIN "+query, append([]any{pgx.QueryExecModeSimpleProtocol}, args...)...)
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("EXPLAIN = %v", err)
	}
	return strings.Join(lines, "\n")
}

func TestMissingAssetsAreNotFound(t *testing.T) {
	_, r := open(t)
	for _, id := range []string{"nope", "00000000-0000-0000-0000-000000000000"} {
		_, read := r.Asset(t.Context(), id)
		_, edit := r.Update(t.Context(), media.Asset{ID: id}, line)
		for name, err := range map[string]error{"read": read, "update": edit, "delete": r.Delete(t.Context(), id, line)} {
			if !errors.Is(err, media.ErrNotFound) {
				t.Errorf("%s of %q = %v, want ErrNotFound", name, id, err)
			}
		}
	}
	if usages, err := r.Usages(t.Context(), "nope"); err != nil || usages != nil {
		t.Errorf("Usages() = %v, %v", usages, err)
	}
}

func TestSearchFiltersAndPages(t *testing.T) {
	_, r := open(t)
	ctx := t.Context()
	first := create(t, r, "originals/1.png", "100% wool.png", 10)
	second := create(t, r, "originals/2.png", "1000 wool.png", 10)
	doc := create(t, r, "originals/3.pdf", "report.pdf", 0)
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	first.ExpiresOn = &day
	if _, err := r.Update(ctx, first, line); err != nil {
		t.Fatal(err)
	}
	later := day.AddDate(0, 1, 0)
	ids := func(q media.Query) ([]string, string) {
		if q.Limit == 0 {
			q.Limit = 10
		}
		page, err := r.Assets(ctx, q)
		if err != nil {
			t.Fatalf("Assets(%+v) = %v", q, err)
		}
		var out []string
		for _, a := range page.Assets {
			out = append(out, a.ID)
		}
		return out, page.Next
	}
	for name, tc := range map[string]struct {
		q    media.Query
		want []string
	}{
		"all":                  {media.Query{}, []string{doc.ID, second.ID, first.ID}},
		"a percent is literal": {media.Query{Search: "100%"}, []string{first.ID}},
		"ignores case":         {media.Query{Search: "WOOL"}, []string{second.ID, first.ID}},
		"images":               {media.Query{Kind: media.KindImage}, []string{second.ID, first.ID}},
		"files":                {media.Query{Kind: media.KindFile}, []string{doc.ID}},
		"expiring":             {media.Query{ExpiringBefore: &later}, []string{first.ID}},
	} {
		if got, _ := ids(tc.q); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	got, next := ids(media.Query{Limit: 2})
	rest, end := ids(media.Query{Limit: 2, After: next})
	if !slices.Equal(append(got, rest...), []string{doc.ID, second.ID, first.ID}) || end != "" {
		t.Errorf("pages = %v then %v", got, rest)
	}
	for _, after := range []string{"%%%", media.Cursor(media.Asset{ID: "not-a-uuid"})} {
		if _, err := r.Assets(ctx, media.Query{After: after, Limit: 1}); !errors.Is(err, media.ErrInvalid) {
			t.Errorf("cursor %q = %v, want ErrInvalid", after, err)
		}
	}
}

// An entry uses a file when its working copy, its published copy or its scheduled revision holds the
// file's ID; a trashed entry does not.
func TestUsagesFindEveryCopyThePublicCouldSee(t *testing.T) {
	db, r := open(t)
	ctx := t.Context()
	a := create(t, r, "originals/1.png", "a.png", 10)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO schema_definitions (kind, handle, name, current_version) VALUES ('collection', 'news', 'News', 1)`)
	exec(`INSERT INTO schema_revisions (definition_id, version, schema) SELECT id, 1, '{}' FROM schema_definitions`)
	entry := `INSERT INTO entries (collection_id, schema_version, slug, locale, data, author_id)
		SELECT id, 1, $1, 'en', jsonb_build_object('title', $1::text, 'image', $2::text), 'u1' FROM schema_definitions`
	exec(entry, "a-working", a.ID)
	exec(entry, "b-published", "none")
	exec(entry, "c-scheduled", "none")
	exec(entry, "d-trashed", a.ID)
	exec(entry, "e-other", "none")
	exec(`UPDATE entries SET published_revision = 1, published_schema_version = 1, published_slug = slug, published_locale = locale,
		published_data = jsonb_build_object('image', $1::text), published_at = now() WHERE slug = 'b-published'`, a.ID)
	exec(`INSERT INTO entry_revisions (entry_id, number, schema_version, slug, locale, data, reason, author_kind, author_id)
		SELECT id, 2, 1, slug, locale, jsonb_build_object('image', $1::text), 'update', 'user', 'u1' FROM entries WHERE slug = 'c-scheduled'`, a.ID)
	exec(`UPDATE entries SET status = 'scheduled', scheduled_revision = 2, publish_at = now() WHERE slug = 'c-scheduled'`)
	exec(`UPDATE entries SET deleted_at = now() WHERE slug = 'd-trashed'`)
	usages, err := r.Usages(ctx, a.ID)
	if err != nil {
		t.Fatalf("Usages() = %v", err)
	}
	got := map[string]bool{}
	for _, u := range usages {
		if u.Collection != "news" || u.AuthorID != "u1" || u.EntryID == "" || u.Title != u.Slug {
			t.Errorf("usage = %+v", u)
		}
		got[u.Slug] = u.Published
	}
	want := map[string]bool{"a-working": false, "b-published": true, "c-scheduled": true}
	if len(got) != len(want) {
		t.Fatalf("usages = %v, want %v", got, want)
	}
	for slug, published := range want {
		if p, found := got[slug]; !found || p != published {
			t.Errorf("%s: published = %v, found %v", slug, p, found)
		}
	}
}

func TestDatabaseFailuresAreReported(t *testing.T) {
	db, r := open(t)
	a := create(t, r, "originals/1.png", "a.png", 10)
	db.Close()
	_, create := r.Create(t.Context(), a, line)
	_, list := r.Assets(t.Context(), media.Query{Limit: 1})
	_, usages := r.Usages(t.Context(), a.ID)
	_, read := r.Asset(t.Context(), a.ID)
	for name, err := range map[string]error{"create": create, "list": list, "usages": usages, "read": read} {
		if err == nil {
			t.Errorf("%s succeeded on a closed database", name)
		}
	}
}

// F-MED-05: the sha256 index finds the other files with the same bytes, at creation, on read, in the
// list and in the "duplicates only" filter; a file the same size but other bytes is no duplicate.
func TestDuplicatesOnPostgres(t *testing.T) {
	_, r := open(t)
	ctx := t.Context()
	asset := func(key, digest string) media.Asset {
		a, err := r.Create(ctx, media.Asset{Library: media.DefaultLibrary, Filename: key, MIMEType: "image/png", Size: 3,
			SHA256: digest, StorageKey: key, Width: 1, Height: 1}, line)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	one := asset("a.png", "same")
	if len(one.Duplicates) != 0 {
		t.Fatalf("a first file has duplicates: %v", one.Duplicates)
	}
	lone := asset("b.png", "other")
	two := asset("c.png", "same")
	if !slices.Equal(two.Duplicates, []string{one.ID}) {
		t.Fatalf("Create() = %v, want the first file as duplicate", two.Duplicates)
	}
	got, err := r.Asset(ctx, one.ID)
	if err != nil || !slices.Equal(got.Duplicates, []string{two.ID}) {
		t.Fatalf("Asset() = %v, %v", got.Duplicates, err)
	}
	all, err := r.Assets(ctx, media.Query{Limit: 10})
	if err != nil || len(all.Assets) != 3 {
		t.Fatalf("Assets() = %d, %v", len(all.Assets), err)
	}
	only, err := r.Assets(ctx, media.Query{Limit: 10, DuplicatesOnly: true})
	if err != nil || len(only.Assets) != 2 || only.Assets[0].ID != two.ID || only.Assets[1].ID != one.ID {
		t.Fatalf("Assets(DuplicatesOnly) = %+v, %v; want the two copies, newest first (not %s)", only.Assets, err, lone.ID)
	}
	// The list of duplicates is bounded.
	for i := range media.MaxDuplicates + 2 {
		asset("many-"+strconv.Itoa(i)+".png", "same")
	}
	if got, _ := r.Asset(ctx, one.ID); len(got.Duplicates) != media.MaxDuplicates {
		t.Fatalf("Duplicates = %d IDs, want at most %d", len(got.Duplicates), media.MaxDuplicates)
	}
}
