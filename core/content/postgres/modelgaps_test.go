package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// Content model gaps (ADR 0078): indexed fields, manual and tree order, on PostgreSQL.

func eventModel(indexTitle, indexDate bool) model.Model {
	return model.Model{Blueprints: []model.Blueprint{{Key: "event", Fields: []model.Field{
		{Key: "title", Type: model.Text, Indexed: indexTitle},
		{Key: "date", Type: model.Date, Indexed: indexDate},
		{Key: "seats", Type: model.Number, Indexed: true},
		{Key: "tags", Type: model.Select, Multiple: true, Indexed: true, Options: []model.Option{{Value: "a"}}},
		{Key: "notes", Type: model.Textarea},
	}}}}
}

func eventService(t *testing.T, options ...content.Option) (*content.Service, *pgxpool.Pool) {
	t.Helper()
	db := testDB(t)
	s := content.NewService(NewRepository(db), append([]content.Option{content.WithCursorKey([]byte("key"))}, options...)...)
	schema, err := s.CompileModel(t.Context(), eventModel(true, false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCollection(t.Context(), content.Collection{Handle: "events", Name: "Events"}, schema); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct{ slug, data string }{
		{"b", `{"title": "Beta", "seats": 20, "date": "2026-03-01"}`},
		{"a", `{"title": "Alpha", "seats": 5}`},
		{"d", `{"seats": 5, "notes": "no title"}`},
		{"c", `{"title": "Gamma", "seats": 100.5, "tags": ["a"]}`},
	} {
		if _, err := s.CreateEntry(t.Context(), content.Entry{Collection: "events", Slug: e.slug, Data: json.RawMessage(e.data)}); err != nil {
			t.Fatalf("CreateEntry(%s) = %v", e.slug, err)
		}
	}
	return s, db
}

func slugList(page content.Page) string {
	var slugs []string
	for _, e := range page.Entries {
		slugs = append(slugs, e.Slug)
	}
	return strings.Join(slugs, ",")
}

// F-CONT-05: an indexed field of a single value can be sorted on, in both directions, with entries
// that have no value coming first in ascending order (JSON null sorts lowest), and a cursor walks it.
func TestSortOnAnIndexedFieldOnPostgres(t *testing.T) {
	s, _ := eventService(t)
	ctx := t.Context()
	for sort, want := range map[string]string{
		"title":         "d,a,b,c",
		"-title":        "c,b,a,d",
		"seats,-title":  "a,d,b,c", // 5, 5 then by title descending (none is lowest); 20; 100.5
		"-seats,title":  "c,b,d,a",
		"seats,slug":    "a,d,b,c",
		"title,-seats":  "d,a,b,c",
		"-created_at":   "c,d,a,b",
		"seats,-slug":   "d,a,b,c",
		"title,seats":   "d,a,b,c",
		"-title,-seats": "c,b,a,d",
	} {
		page, err := s.Entries(ctx, "events", content.QueryParams{Sort: sort})
		if err != nil || slugList(page) != want {
			t.Errorf("sort %q = %s, %v; want %s", sort, slugList(page), err, want)
		}
		var walked []string
		params := content.QueryParams{Sort: sort, PageSize: 1}
		for range 6 {
			one, err := s.Entries(ctx, "events", params)
			if err != nil {
				t.Fatalf("sort %q: %v", sort, err)
			}
			walked = append(walked, slugList(one))
			if one.Next == "" {
				break
			}
			params.After = one.Next
		}
		if strings.Join(walked, ",") != want {
			t.Errorf("sort %q walked by cursor = %v, want %s", sort, walked, want)
		}
	}
}

func TestSortRefusesWhatHasNoIndex(t *testing.T) {
	s, _ := eventService(t)
	for _, field := range []string{"notes", "date", "tags", "nothing"} {
		_, err := s.Entries(t.Context(), "events", content.QueryParams{Sort: field})
		var q *content.QueryError
		if !errors.As(err, &q) {
			t.Fatalf("sort %q = %v, want a query error", field, err)
		}
		want := content.CodeNotSortable
		if field == "nothing" {
			want = content.CodeUnknownField
		}
		if q.Issues[0].Code != want {
			t.Errorf("sort %q: code %s, want %s", field, q.Issues[0].Code, want)
		}
	}
}

func indexNames(t *testing.T, db *pgxpool.Pool) []string {
	t.Helper()
	rows, err := db.Query(t.Context(), `SELECT indexname FROM pg_indexes WHERE schemaname = current_schema() AND indexname LIKE 'entries\_ix%' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	return names
}

// F-CONT-05: the flag creates real indexes, two per field (working and published copy), without
// blocking writes; syncing again changes nothing.
func TestIndexedFieldsGetIndexesOnPostgres(t *testing.T) {
	s, db := eventService(t)
	ctx := t.Context()
	if got := indexNames(t, db); len(got) != 0 {
		t.Fatalf("indexes before the sync: %v", got)
	}
	for range 2 {
		if err := s.SyncIndexes(ctx); err != nil {
			t.Fatalf("SyncIndexes() = %v", err)
		}
	}
	// title and seats are indexed scalars; tags holds many values and date is not flagged.
	got := indexNames(t, db)
	if len(got) != 4 || !strings.HasPrefix(got[0], "entries_ixd_") || !strings.HasPrefix(got[3], "entries_ixp_") {
		t.Fatalf("indexes after the sync: %v, want two per indexed scalar field", got)
	}
	fields, err := s.IndexedFields(ctx)
	if err != nil || !slices.Equal(fields, []content.IndexedField{{Collection: "events", Field: "seats"}, {Collection: "events", Field: "title"}}) {
		t.Fatalf("IndexedFields() = %v, %v", fields, err)
	}
}

// An interrupted build leaves an invalid index: it is dropped and built again.
func TestAnInvalidIndexIsRebuilt(t *testing.T) {
	s, db := eventService(t)
	ctx := t.Context()
	if err := s.SyncIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	broken := indexNames(t, db)[0]
	if _, err := db.Exec(ctx, `UPDATE pg_index SET indisvalid = false WHERE indexrelid = $1::regclass`, broken); err != nil {
		t.Skipf("cannot mark an index invalid here: %v", err) // needs superuser; the CI database is one
	}
	if err := s.SyncIndexes(ctx); err != nil {
		t.Fatalf("SyncIndexes() with an invalid index = %v", err)
	}
	var valid bool
	if err := db.QueryRow(ctx, `SELECT indisvalid FROM pg_index WHERE indexrelid = $1::regclass`, broken).Scan(&valid); err != nil || !valid {
		t.Fatalf("the invalid index was not rebuilt: valid=%v, %v", valid, err)
	}
}

// Un-flagging title and flagging date: the title indexes go, the date ones come; a deleted collection
// takes its indexes with it.
func TestIndexesFollowTheSchemaOnPostgres(t *testing.T) {
	s, db := eventService(t)
	ctx := t.Context()
	if err := s.SyncIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	before := indexNames(t, db)
	schema, _ := s.CompileModel(ctx, eventModel(false, true))
	if _, err := s.ReviseSchema(ctx, "events", 1, schema); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	fields, _ := s.IndexedFields(ctx)
	if !slices.Equal(fields, []content.IndexedField{{Collection: "events", Field: "date"}, {Collection: "events", Field: "seats"}}) {
		t.Fatalf("IndexedFields() after the change = %v", fields)
	}
	if after := indexNames(t, db); len(after) != 4 || slices.Equal(after, before) {
		t.Fatalf("indexes after the change: %v (before %v)", after, before)
	}
	page, _ := s.Entries(ctx, "events", content.QueryParams{})
	for _, e := range page.Entries {
		_ = s.DeleteEntry(ctx, "events", e.ID)
	}
	if err := s.DeleteCollection(ctx, "events"); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	if left := indexNames(t, db); len(left) != 0 {
		t.Fatalf("indexes of a deleted collection: %v", left)
	}
}

// With WithIndexSync a schema change builds its indexes in the background.
func TestSchemaChangesBuildIndexesInTheBackground(t *testing.T) {
	s, db := eventService(t, content.WithIndexSync())
	s.WaitIndexes()
	if got := indexNames(t, db); len(got) != 4 {
		t.Fatalf("indexes after creating the collection: %v, want 4", got)
	}
	schema, _ := s.CompileModel(t.Context(), eventModel(false, false))
	if _, err := s.ReviseSchema(t.Context(), "events", 1, schema); err != nil {
		t.Fatal(err)
	}
	s.WaitIndexes()
	if got := indexNames(t, db); len(got) != 2 {
		t.Fatalf("indexes after un-flagging title: %v, want the two of seats", got)
	}
}

func TestIndexStatementQuotesWhatItWrites(t *testing.T) {
	got := createIndexStatement("my schema", "entries_ixd_1_ab", false, "it's")
	want := `CREATE INDEX CONCURRENTLY "entries_ixd_1_ab" ON "my schema"."entries" (collection_id, (coalesce(data #> ARRAY['it''s']::text[], 'null'::jsonb)), id) WHERE deleted_at IS NULL`
	if got != want {
		t.Fatalf("statement = %s\nwant      %s", got, want)
	}
	if p := createIndexStatement("s", "n", true, "f"); !strings.Contains(p, "published_data") || !strings.Contains(p, "published_revision IS NOT NULL") {
		t.Fatalf("published statement = %s", p)
	}
}

func pageService(t *testing.T, mode content.SortMode) *content.Service {
	t.Helper()
	s := content.NewService(NewRepository(testDB(t)), content.WithCursorKey([]byte("key")))
	schema, err := s.CompileModel(t.Context(), model.Model{Blueprints: []model.Blueprint{{Key: "page", Fields: []model.Field{
		{Key: "title", Type: model.Text},
		{Key: "parent", Type: model.Reference, To: []string{"pages"}},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCollection(t.Context(), content.Collection{Handle: "pages", Name: "Pages", Sort: mode}, schema); err != nil {
		t.Fatal(err)
	}
	return s
}

func addPage(t *testing.T, s *content.Service, slug, parent string) string {
	t.Helper()
	data := `{"title": "` + slug + `"}`
	if parent != "" {
		data = `{"title": "` + slug + `", "parent": "` + parent + `"}`
	}
	e, err := s.CreateEntry(t.Context(), content.Entry{Collection: "pages", Slug: slug, Data: json.RawMessage(data)})
	if err != nil {
		t.Fatalf("CreateEntry(%s) = %v", slug, err)
	}
	return e.ID
}

func pageSlugs(t *testing.T, s *content.Service, p content.QueryParams) string {
	t.Helper()
	page, err := s.Entries(t.Context(), "pages", p)
	if err != nil {
		t.Fatalf("Entries(%+v) = %v", p, err)
	}
	return slugList(page)
}

// F-CONT-01: a manual collection lists entries in the order editors placed them; those nobody placed
// follow, oldest first; the order can be asked for by name in any collection.
func TestManualOrderOnPostgres(t *testing.T) {
	s := pageService(t, content.SortManual)
	ctx := t.Context()
	a, b, c, d := addPage(t, s, "a", ""), addPage(t, s, "b", ""), addPage(t, s, "c", ""), addPage(t, s, "d", "")
	if got := pageSlugs(t, s, content.QueryParams{}); got != "a,b,c,d" {
		t.Fatalf("before any placement: %s, want the creation order a,b,c,d", got)
	}
	if err := s.Reorder(ctx, "pages", []string{c, a}); err != nil {
		t.Fatalf("Reorder() = %v", err)
	}
	if got := pageSlugs(t, s, content.QueryParams{}); got != "c,a,b,d" {
		t.Fatalf("after placing c, a: %s, want c,a,b,d", got)
	}
	if got := pageSlugs(t, s, content.QueryParams{Sort: "-_position,slug"}); got != "b,d,a,c" {
		t.Fatalf("descending positions: %s, want b,d,a,c", got)
	}
	if walked := walkPages(t, s, "pages", content.QueryParams{PageSize: 1}); strings.Join(walked, ",") != "c,a,b,d" {
		t.Fatalf("manual order walked by cursor: %v", walked)
	}
	if err := s.Reorder(ctx, "pages", []string{d, b, a, c}); err != nil {
		t.Fatal(err)
	}
	if got := pageSlugs(t, s, content.QueryParams{}); got != "d,b,a,c" {
		t.Fatalf("after placing all: %s", got)
	}
	// All or none: an entry that does not exist places nothing.
	if err := s.Reorder(ctx, "pages", []string{a, "2b3a1c7e-0000-4000-8000-000000000000"}); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("Reorder() with an unknown entry = %v, want ErrNotFound", err)
	}
	if err := s.Reorder(ctx, "pages", []string{a, "not-a-uuid"}); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("Reorder() with a bad ID = %v, want ErrNotFound", err)
	}
	if got := pageSlugs(t, s, content.QueryParams{}); got != "d,b,a,c" {
		t.Fatalf("a refused placement changed the order: %s", got)
	}
}

// walkPages follows the cursor from the first page and returns each page's slugs, joined with commas.
func walkPages(t *testing.T, s *content.Service, collection string, params content.QueryParams) []string {
	t.Helper()
	var pages []string
	for range 12 {
		page, err := s.Entries(t.Context(), collection, params)
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, slugList(page))
		if page.Next == "" {
			return pages
		}
		params.After = page.Next
	}
	t.Fatal("the cursor never ended")
	return nil
}

type tree struct {
	s                                      *content.Service
	about, team, blog, history, post, jobs string
}

func newTree(t *testing.T) tree {
	s := pageService(t, content.SortAsTree)
	x := tree{s: s}
	x.about = addPage(t, s, "about", "")
	x.team = addPage(t, s, "team", x.about)
	x.blog = addPage(t, s, "blog", "")
	x.history = addPage(t, s, "history", x.about)
	x.post = addPage(t, s, "post", x.blog)
	x.jobs = addPage(t, s, "jobs", x.team)
	return x
}

// F-CONT-01: a tree collection lists a parent, then its children in their order, depth first, whatever
// the creation order; pages of the list cut the tree anywhere.
func TestTreeOrderOnPostgres(t *testing.T) {
	x := newTree(t)
	if got := pageSlugs(t, x.s, content.QueryParams{}); got != "about,team,jobs,history,blog,post" {
		t.Fatalf("tree order = %s, want creation order within each level", got)
	}
	for _, siblings := range [][]string{{x.history, x.team}, {x.blog, x.about}} {
		if err := x.s.Reorder(t.Context(), "pages", siblings); err != nil {
			t.Fatal(err)
		}
	}
	if got := pageSlugs(t, x.s, content.QueryParams{}); got != "blog,post,about,history,team,jobs" {
		t.Fatalf("tree order after placing = %s", got)
	}
	pages := walkPages(t, x.s, "pages", content.QueryParams{Sort: "_tree", PageSize: 2})
	if strings.Join(pages, "|") != "blog,post|about,history|team,jobs" {
		t.Fatalf("tree order walked by cursor: %v", pages)
	}
	if got := pageSlugs(t, x.s, content.QueryParams{Filter: `{"title": "jobs"}`}); got != "jobs" {
		t.Fatalf("filtered tree = %s", got)
	}
	if _, err := x.s.Entries(t.Context(), "pages", content.QueryParams{Sort: "_tree,slug"}); !errors.Is(err, content.ErrInvalidQuery) {
		t.Fatalf("_tree with another key = %v, want ErrInvalidQuery", err)
	}
}

// The published tree is that of what is online: an entry whose parent is offline, or deleted, starts a
// branch of its own.
func TestTreeOrderOfWhatIsOnlineOnPostgres(t *testing.T) {
	x := newTree(t)
	ctx := t.Context()
	if err := x.s.Reorder(ctx, "pages", []string{x.blog, x.about}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{x.about, x.history, x.post} {
		e, err := x.s.Entry(ctx, "pages", id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := x.s.Publish(ctx, "pages", id, content.Transition{Revision: e.Revision}); err != nil {
			t.Fatalf("Publish() = %v", err)
		}
	}
	online, err := x.s.PublishedEntries(ctx, "pages", content.QueryParams{})
	if err != nil || slugList(online) != "about,history,post" {
		t.Fatalf("published tree = %s, %v; want about,history,post (post, unplaced, follows the placed root)", slugList(online), err)
	}
	if err := x.s.DeleteEntry(ctx, "pages", x.about, content.Confirmed()); err != nil {
		t.Fatal(err)
	}
	if got := pageSlugs(t, x.s, content.QueryParams{}); got != "blog,post,team,jobs,history" && got != "blog,post,history,team,jobs" {
		t.Fatalf("tree after deleting about = %s", got)
	}
}

func TestReorderRefusesWhatItCannotPlace(t *testing.T) {
	s := pageService(t, content.SortByDate)
	id := addPage(t, s, "a", "")
	if err := s.Reorder(t.Context(), "pages", []string{id}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("Reorder() in a collection sorted by date = %v, want ErrInvalid", err)
	}
}

// bulkEvents inserts 10,000 entries of the "events" collection, half of them published, as a site that
// has lived a while, and builds the indexes.
func bulkEvents(t *testing.T) (*content.Service, *pgxpool.Pool) {
	t.Helper()
	s, db := eventService(t)
	ctx := t.Context()
	var collection int64
	if err := db.QueryRow(ctx, `SELECT id FROM schema_definitions WHERE handle = 'events'`).Scan(&collection); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO entries (collection_id, schema_version, slug, locale, status, data,
			published_data, published_revision, published_schema_version, published_slug, published_locale, published_at, created_at)
		SELECT $1, 1, 'e' || g, 'en', CASE WHEN g % 2 = 0 THEN 'published' ELSE 'draft' END,
			jsonb_build_object('title', 'Title ' || md5(g::text), 'seats', g % 500),
			CASE WHEN g % 2 = 0 THEN jsonb_build_object('title', 'Title ' || md5(g::text), 'seats', g % 500) END,
			CASE WHEN g % 2 = 0 THEN 1 END, CASE WHEN g % 2 = 0 THEN 1 END, CASE WHEN g % 2 = 0 THEN 'e' || g END,
			CASE WHEN g % 2 = 0 THEN 'en' END, CASE WHEN g % 2 = 0 THEN now() END, now() - make_interval(secs => g)
		FROM generate_series(1, 10000) g`, collection); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `ANALYZE entries`); err != nil {
		t.Fatal(err)
	}
	return s, db
}

// ADR 0078: listing and sorting stay fast on 10,000 entries: a page of 50 well under a quarter of a second
// (a millisecond or two in practice), the first page, the next by cursor, descending, published.
func TestListingAndSortingStayFastOn10kEntries(t *testing.T) {
	s, _ := bulkEvents(t)
	ctx := t.Context()
	first, err := s.Entries(ctx, "events", content.QueryParams{Sort: "title", PageSize: 50})
	if err != nil || len(first.Entries) != 50 || first.Next == "" {
		t.Fatalf("first page = %d entries, %v", len(first.Entries), err)
	}
	cases := map[string]content.QueryParams{
		"first page":      {Sort: "title", PageSize: 50},
		"second page":     {Sort: "title", PageSize: 50, After: first.Next},
		"descending":      {Sort: "-title", PageSize: 50},
		"published":       {Sort: "title", PageSize: 50, Published: true},
		"created, newest": {PageSize: 50},
	}
	for name, params := range cases {
		start := time.Now()
		page, err := s.Entries(ctx, "events", params)
		took := time.Since(start)
		if err != nil || len(page.Entries) != 50 {
			t.Fatalf("%s: %d entries, %v", name, len(page.Entries), err)
		}
		t.Logf("%s: %v for 50 of 10,000", name, took)
		if took > 250*time.Millisecond {
			t.Errorf("%s took %v, want well under 250 ms", name, took)
		}
	}
}

// keptPlan runs the statement of a query eight times on one connection, as the pool does, then returns
// the plan PostgreSQL keeps for it. After five custom plans it may switch to a generic one, whose
// parameters are unknown and which cannot read an expression index; it must not, for it costs more.
func keptPlan(t *testing.T, db *pgxpool.Pool, name string, q content.EntryQuery) string {
	t.Helper()
	ctx := t.Context()
	sql, args := findEntries(q)
	conn, err := db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	kept := "kept_" + strings.ReplaceAll(name, " ", "_")
	if _, err := conn.Conn().Prepare(ctx, kept, sql); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for range 8 {
		rows, err := conn.Query(ctx, kept, args...)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		rows.Close()
	}
	var literals []string
	for _, arg := range args {
		literals = append(literals, literal(arg))
	}
	results, err := conn.Conn().PgConn().Exec(ctx, "EXPLAIN EXECUTE "+kept+"("+strings.Join(literals, ", ")+")").ReadAll()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var plan strings.Builder
	for _, row := range results[0].Rows {
		plan.WriteString(string(row[0]) + "\n")
	}
	return plan.String()
}

// The plan of each way of listing reads the entries in order from an index, not by sorting them.
func TestSortOnAnIndexedFieldReadsItsIndexOn10kEntries(t *testing.T) {
	_, db := bulkEvents(t)
	title := []content.SortKey{{Field: "title"}}
	cursor := &content.Cursor{Sort: title, Values: []string{`"Title m"`}, ID: "00000000-0000-4000-8000-000000000000"}
	for name, q := range map[string]content.EntryQuery{
		"ascending":  {Collection: "events", Sort: title, Limit: 51},
		"published":  {Collection: "events", Sort: title, Limit: 51, Published: true},
		"descending": {Collection: "events", Sort: []content.SortKey{{Field: "title", Descending: true}}, Limit: 51},
		"next page":  {Collection: "events", Sort: title, Limit: 51, After: cursor},
	} {
		if plan := keptPlan(t, db, name, q); !strings.Contains(plan, "entries_ix") {
			t.Errorf("%s: the plan does not read an index:\n%s", name, plan)
		}
	}
}

// literal writes a query argument as a SQL literal, for EXPLAIN EXECUTE in a test.
func literal(arg any) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	switch v := arg.(type) {
	case []string:
		var items []string
		for _, s := range v {
			items = append(items, quote(s))
		}
		return "ARRAY[" + strings.Join(items, ", ") + "]::text[]"
	case int:
		return strconv.Itoa(v)
	}
	return quote(arg.(string))
}

func TestEntriesByIDReadsWorkingAndPublishedCopies(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	s := content.NewService(repo)
	ctx := t.Context()
	if _, err := s.CreateCollection(ctx, content.Collection{Handle: "pages", Name: "Pages"}, json.RawMessage(`{"type": "object"}`)); err != nil {
		t.Fatal(err)
	}
	a, _ := s.CreateEntry(ctx, content.Entry{Collection: "pages", Slug: "a", Data: json.RawMessage(`{"v": 1}`)})
	b, _ := s.CreateEntry(ctx, content.Entry{Collection: "pages", Slug: "b", Data: json.RawMessage(`{"v": 2}`)})
	if _, err := s.Publish(ctx, "pages", a.ID, content.Transition{Revision: a.Revision}); err != nil {
		t.Fatal(err)
	}
	ghost := "2b3a1c7e-0000-4000-8000-000000000000"
	all, err := repo.EntriesByID(ctx, []string{a.ID, b.ID, ghost}, false)
	if err != nil || len(all) != 2 {
		t.Fatalf("EntriesByID(working) = %d, %v; want the two that exist", len(all), err)
	}
	online, err := repo.EntriesByID(ctx, []string{a.ID, b.ID}, true)
	if err != nil || len(online) != 1 || online[0].ID != a.ID {
		t.Fatalf("EntriesByID(published) = %v, %v; want only the one online", online, err)
	}
	if _, err := repo.EntriesByID(ctx, []string{"not-a-uuid"}, false); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("EntriesByID(not a UUID) = %v", err)
	}
}

func TestIndexSyncReportsDatabaseFailures(t *testing.T) {
	db := testDB(t)
	repo := NewRepository(db)
	wanted := []content.IndexedField{{Collection: "none", Field: "x"}}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := repo.SyncIndexes(canceled, wanted); err == nil {
		t.Fatal("SyncIndexes() with a canceled context = nil")
	}
	// A collection that does not exist has nothing to index, and nothing is built or dropped.
	if err := repo.SyncIndexes(t.Context(), wanted); err != nil {
		t.Fatalf("SyncIndexes() for an unknown collection = %v", err)
	}
	db.Close()
	if err := repo.SyncIndexes(t.Context(), wanted); err == nil {
		t.Fatal("SyncIndexes() on a closed pool = nil")
	}
}

// An instance that waits for the index lock holds nothing the holder's concurrent build waits for: two
// instances starting together do not deadlock (F-CONT-05, ADR-0078).
func TestIndexSyncWaitsWithoutBlockingTheHoldersBuild(t *testing.T) {
	db := testDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	holder, err := db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	if err := lockIndexes(ctx, holder); err != nil {
		t.Fatal(err)
	}
	waiter := make(chan error, 1)
	go func() { waiter <- NewRepository(db).SyncIndexes(ctx, nil) }()
	// Long enough for the second instance to be asking for the lock.
	time.Sleep(10 * indexLockPoll)
	_, built := holder.Exec(ctx, `CREATE INDEX CONCURRENTLY entries_waiting_probe ON entries (id)`)
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_unlock($1)`, indexLock); err != nil {
		t.Fatal(err)
	}
	if built != nil {
		t.Fatalf("concurrent build while another instance waits = %v", built)
	}
	if err := <-waiter; err != nil {
		t.Fatalf("SyncIndexes() after waiting = %v", err)
	}
	canceled, stop := context.WithTimeout(ctx, 2*indexLockPoll)
	defer stop()
	if err := lockIndexes(ctx, holder); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = holder.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, indexLock) }()
	if err := NewRepository(db).SyncIndexes(canceled, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("SyncIndexes() that never gets the lock = %v", err)
	}
}

// A failing build or drop is reported with the index it concerns.
func TestIndexSyncReportsFailingStatements(t *testing.T) {
	s, db := eventService(t)
	ctx := t.Context()
	if err := s.SyncIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	names := indexNames(t, db)
	// A rename of the field makes the old indexes stale; a view of the same name blocks the drop.
	if _, err := db.Exec(ctx, `ALTER TABLE entries ADD CONSTRAINT keep_it UNIQUE USING INDEX `+names[0]); err != nil {
		t.Skipf("cannot make an index undroppable here: %v", err)
	}
	schema, _ := s.CompileModel(ctx, eventModel(false, false))
	if _, err := s.ReviseSchema(ctx, "events", 1, schema); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncIndexes(ctx); err == nil || !strings.Contains(err.Error(), "drop index") {
		t.Fatalf("SyncIndexes() with an undroppable index = %v, want a drop error", err)
	}
}

func TestIndexSyncReportsAFailingBuild(t *testing.T) {
	s, db := eventService(t)
	ctx := t.Context()
	if err := s.SyncIndexes(ctx); err != nil {
		t.Fatal(err)
	}
	taken := indexNames(t, db)[0]
	if _, err := db.Exec(ctx, `DROP INDEX `+taken+`; CREATE TABLE `+taken+` (x int)`); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncIndexes(ctx); err == nil || !strings.Contains(err.Error(), "create index "+taken) {
		t.Fatalf("SyncIndexes() with a name taken = %v, want a create error", err)
	}
}
