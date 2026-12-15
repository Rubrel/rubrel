package postgres

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/search"
)

// F-RECH-02 at the index: what the triggers of migration 0010 keep, and what the queries refuse to show
// whatever the index holds (ADR 0076). The rules of who may search where are tested in core/search.

type searchFixture struct {
	t *testing.T
	s *content.Service
	i *Search
}

func newSearchFixture(t *testing.T) searchFixture {
	t.Helper()
	db := testDB(t)
	f := searchFixture{t: t, s: content.NewService(NewRepository(db)), i: NewSearch(db)}
	for _, c := range []content.Collection{
		{Handle: "articles", Name: "Articles", URLPattern: "/blog/{slug}"},
		{Handle: "notes", Name: "Notes", URLPattern: "/notes/{slug}"},
	} {
		if _, err := f.s.CreateCollection(t.Context(), c, json.RawMessage(`{"type": "object"}`)); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// doc is a block document with one paragraph.
func doc(text string) map[string]any {
	return map[string]any{"type": "doc", "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": "b1"},
		"content": []any{map[string]any{"type": "text", "text": text, "marks": []any{map[string]any{"type": "link", "attrs": map[string]any{"href": "https://example.org/hidden-address"}}}}},
	}}}
}

func (f searchFixture) create(collection, slug string, data map[string]any) content.Entry {
	f.t.Helper()
	raw, _ := json.Marshal(data)
	e, err := f.s.CreateEntry(f.t.Context(), content.Entry{Collection: collection, Slug: slug, Locale: "en", Data: raw})
	if err != nil {
		f.t.Fatal(err)
	}
	return e
}

func (f searchFixture) publish(e content.Entry) content.Entry {
	f.t.Helper()
	e, err := f.s.Publish(f.t.Context(), e.Collection, e.ID, content.Transition{})
	if err != nil {
		f.t.Fatal(err)
	}
	return e
}

func (f searchFixture) edit(e content.Entry, data map[string]any) content.Entry {
	f.t.Helper()
	raw, _ := json.Marshal(data)
	e.Data = raw
	e, err := f.s.UpdateEntry(f.t.Context(), e)
	if err != nil {
		f.t.Fatal(err)
	}
	return e
}

func (f searchFixture) find(text string, scopes ...search.Scope) []search.Hit {
	f.t.Helper()
	return f.findIn("en", text, false, scopes...)
}

func (f searchFixture) findIn(locale, text string, fuzzy bool, scopes ...search.Scope) []search.Hit {
	f.t.Helper()
	if len(scopes) == 0 {
		scopes = []search.Scope{{Collection: "articles"}, {Collection: "notes"}}
	}
	hits, err := f.i.Find(f.t.Context(), search.Request{Text: text, Locale: locale, Scopes: scopes, Fuzzy: fuzzy, Limit: 10})
	if err != nil {
		f.t.Fatal(err)
	}
	return hits
}

func slugs(hits []search.Hit) string {
	var out []string
	for _, h := range hits {
		out = append(out, h.Slug)
	}
	return strings.Join(out, ",")
}

func text(fragments []search.Fragment) (all string, matched []string) {
	for _, f := range fragments {
		all += f.Text
		if f.Match {
			matched = append(matched, strings.TrimSpace(f.Text))
		}
	}
	return all, matched
}

// finds checks what a search for a word gives: the slugs, comma separated, or nothing.
func (f *searchFixture) finds(word, want, why string) {
	f.t.Helper()
	if got := slugs(f.find(word)); got != want {
		f.t.Fatalf("find(%q) = [%s], want [%s]: %s", word, got, want, why)
	}
}

func TestSearchReadsThePublishedCopyOnly(t *testing.T) {
	f := newSearchFixture(t)
	a := f.create("articles", "tomatoes", map[string]any{"title": "Growing tomatoes", "body": doc("Water the plants every morning.")})
	f.finds("tomatoes", "", "a draft is found")
	a = f.publish(a)
	hits := f.find("tomato")
	if slugs(hits) != "tomatoes" || hits[0].Title != "Growing tomatoes" || hits[0].Collection != "articles" || hits[0].Locale != "en" || hits[0].PublishedAt.IsZero() {
		t.Fatalf("find(tomato) = %+v; want the published article, found by a stem of its title", hits)
	}
	f.finds("morning", "tomatoes", "the article is found through its body")

	// A save changes the working copy, not what visitors search.
	a = f.edit(a, map[string]any{"title": "Growing orchids", "body": doc("Mist the leaves.")})
	f.finds("orchids", "", "an unpublished edit is found")
	f.finds("tomatoes", "tomatoes", "the published copy is lost after an edit")
	a = f.publish(a)
	f.finds("orchids", "tomatoes", "the republished copy is not found")
	f.finds("tomatoes", "", "the replaced copy is still found")

	// What is not text is not searched: block types, ids and link addresses.
	for _, word := range []string{"paragraph", "b1", "hidden-address", "example.org"} {
		f.finds(word, "", "a structural value is indexed")
	}

	if _, err := f.s.Unpublish(t.Context(), "articles", a.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	f.finds("orchids", "", "an unpublished entry is found")
	a = f.publish(a)
	f.finds("orchids", "tomatoes", "a republished entry is not found")
	if err := f.s.DeleteEntry(t.Context(), "articles", a.ID); err != nil {
		t.Fatal(err)
	}
	f.finds("orchids", "", "a deleted entry is found")
}

func TestSearchChecksTheEntryNotJustTheIndex(t *testing.T) {
	f := newSearchFixture(t)
	e := f.publish(f.create("articles", "ending", map[string]any{"title": "Ending soon"}))
	past := time.Now().Add(-time.Minute)
	// The index still holds the entry: the scheduler has not run, but the planned end has passed.
	if _, err := NewRepository(f.i.db).ChangeEntry(t.Context(), e.ID, func(e content.Entry) (content.Entry, audit.Event, error) {
		e.Publication.UnpublishAt = &past
		return e, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "test"}, Action: "entries.test", Target: "articles/" + e.ID}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.find("ending"); len(got) != 0 {
		t.Fatalf("an entry past its planned end is found: %s", slugs(got))
	}
	counts, err := f.i.Count(t.Context(), search.Request{Text: "ending", Locale: "en", Scopes: []search.Scope{{Collection: "articles"}}})
	if err != nil || len(counts) != 0 {
		t.Fatalf("Count() = %v, %v; want no match", counts, err)
	}
	if got, err := f.i.Lookup(t.Context(), search.Request{Locale: "en", Scopes: []search.Scope{{Collection: "articles"}}}, []string{e.ID}); err != nil || len(got) != 0 {
		t.Fatalf("Lookup() = %v, %v; want nothing", got, err)
	}
}

func TestSearchRanksTitlesAboveBodiesAndFacetsByCollection(t *testing.T) {
	f := newSearchFixture(t)
	f.publish(f.create("articles", "in-body", map[string]any{"title": "Garden diary", "body": doc("The compost heap grows.")}))
	f.publish(f.create("articles", "in-title", map[string]any{"title": "Compost heap", "body": doc("Kitchen waste.")}))
	f.publish(f.create("notes", "short", map[string]any{"title": "Compost note"}))
	if got := f.find("compost heap", search.Scope{Collection: "articles"}); slugs(got) != "in-title,in-body" {
		t.Fatalf("order = %s, want the title match first", slugs(got))
	}
	counts, err := f.i.Count(t.Context(), search.Request{Text: "compost", Locale: "en", Scopes: []search.Scope{{Collection: "articles"}, {Collection: "notes"}}})
	if err != nil || counts["articles"] != 2 || counts["notes"] != 1 {
		t.Fatalf("Count() = %v, %v", counts, err)
	}
	if got := f.find("compost", search.Scope{Collection: "notes"}); slugs(got) != "short" {
		t.Fatalf("a search in one collection found %s", slugs(got))
	}
	if got := f.find("compost", search.Scope{Collection: "ghost"}); len(got) != 0 {
		t.Fatalf("a search in an unknown collection found %s", slugs(got))
	}
	// Quotes, exclusion and alternatives of the usual syntax.
	if got := f.find(`"heap grows" -kitchen`); slugs(got) != "in-body" {
		t.Fatalf("a phrase = %s", slugs(got))
	}
	if got := f.find(`kitchen or diary`); len(got) != 2 {
		t.Fatalf("an alternative = %s", slugs(got))
	}
	if got := f.find(`the`); len(got) != 0 {
		t.Fatalf("a stop word found %s", slugs(got))
	}
	if page, err := f.i.Find(t.Context(), search.Request{Text: "compost", Locale: "en", Scopes: []search.Scope{{Collection: "articles"}}, Limit: 1, Offset: 1}); err != nil || len(page) != 1 {
		t.Fatalf("a second page = %+v, %v", page, err)
	}
}

func TestSearchFoldsAccentsAndStemsByLocale(t *testing.T) {
	f := newSearchFixture(t)
	raw := json.RawMessage(`{"title": "Un été à la campagne", "body": {"type": "doc", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "Les chevaux mangent des pommes."}]}]}}`)
	e, err := f.s.CreateEntry(t.Context(), content.Entry{Collection: "articles", Slug: "ete", Locale: "fr", Data: raw})
	if err != nil {
		t.Fatal(err)
	}
	f.publish(e)
	for _, word := range []string{"ete", "été", "cheval", "pomme"} {
		if got := f.findIn("fr", word, false); slugs(got) != "ete" {
			t.Errorf("find(%q) in French = %s, want the entry", word, slugs(got))
		}
	}
	if got := f.findIn("en", "ete", false); len(got) != 0 {
		t.Errorf("a French entry is found in English: %s", slugs(got))
	}
	hits := f.findIn("fr", "pommes", false)
	if all, matched := text(hits[0].Snippet); !strings.Contains(all, "pommes") || !slices.Equal(matched, []string{"pommes"}) {
		t.Fatalf("snippet = %q, matches %v; want the page's own spelling with its match marked", all, matched)
	}
	// A language without a stemmer is matched by its words.
	if got := f.findIn("ja", "x", false); len(got) != 0 {
		t.Fatalf("find in another locale = %s", slugs(got))
	}
}

func TestSearchToleratesTypos(t *testing.T) {
	f := newSearchFixture(t)
	f.publish(f.create("articles", "intro", map[string]any{"title": "Introduction to gardening", "body": doc("Soil first.")}))
	f.publish(f.create("articles", "other", map[string]any{"title": "Weather diary"}))
	if got := f.find("gardning"); len(got) != 0 {
		t.Fatalf("words matched a misspelling: %s", slugs(got))
	}
	hits := f.findIn("en", "gardning", true)
	if slugs(hits) != "intro" {
		t.Fatalf("fuzzy find = %s, want the entry whose title is close", slugs(hits))
	}
	if all, matched := text(hits[0].Snippet); all != "Soil first." || len(matched) != 0 {
		t.Fatalf("a close match shows %q with matches %v; want the opening of the body", all, matched)
	}
	counts, err := f.i.Count(t.Context(), search.Request{Text: "gardning", Locale: "en", Fuzzy: true, Scopes: []search.Scope{{Collection: "articles"}}})
	if err != nil || counts["articles"] != 1 {
		t.Fatalf("fuzzy Count() = %v, %v", counts, err)
	}
}

// ADR 0013: a field the caller may not read is not matched, not counted and not quoted. The rest of
// the entry still is.
func TestSearchLeavesOutTheFieldsACallerMayNotRead(t *testing.T) {
	f := newSearchFixture(t)
	f.publish(f.create("articles", "private-note", map[string]any{
		"title": "Quarterly report", "internal": "salary bands", "body": doc("Revenue grew."),
	}))
	open := search.Scope{Collection: "articles"}
	restricted := search.Scope{Collection: "articles", Hidden: []string{"internal"}}
	if got := f.find("salary", open); slugs(got) != "private-note" {
		t.Fatalf("an unrestricted caller finds %s", slugs(got))
	}
	if got := f.find("salary", restricted); len(got) != 0 {
		t.Fatalf("a hidden field is matched: %s", slugs(got))
	}
	if got := f.findIn("en", "salry", true, restricted); len(got) != 0 {
		t.Fatalf("a hidden field is matched by typos: %s", slugs(got))
	}
	counts, err := f.i.Count(t.Context(), search.Request{Text: "salary", Locale: "en", Scopes: []search.Scope{restricted}})
	if err != nil || len(counts) != 0 {
		t.Fatalf("a hidden field is counted: %v, %v", counts, err)
	}
	// A word in a visible field still finds it, and across fields: title and body together.
	if got := f.find("quarterly revenue", restricted); slugs(got) != "private-note" {
		t.Fatalf("find across visible fields = %s", slugs(got))
	}
	if got := f.find("quarterly salary", restricted); len(got) != 0 {
		t.Fatalf("one visible word and one hidden = %s; the hidden one does not count", slugs(got))
	}
	// The snippet never comes from the hidden field, even when it matches too.
	f.publish(f.create("articles", "both", map[string]any{"title": "Report", "internal": "report of salary", "body": doc("The report is short.")}))
	for _, h := range f.find("report", restricted) {
		if all, _ := text(h.Snippet); strings.Contains(all, "salary") {
			t.Fatalf("snippet %q quotes a hidden field", all)
		}
	}
	// A hit found by title and body, in a restricted collection, keeps its title.
	if got := f.find("quarterly", restricted); len(got) != 1 || got[0].Title != "Quarterly report" {
		t.Fatalf("restricted hits = %+v", got)
	}
}

func TestSearchLimitsAnAuthorToTheirOwnEntries(t *testing.T) {
	f := newSearchFixture(t)
	mine := f.create("notes", "mine", map[string]any{"title": "Lighthouse"})
	theirs := f.create("notes", "theirs", map[string]any{"title": "Lighthouse keeper"})
	// The service takes the author from the caller; there is none here.
	for id, author := range map[string]string{mine.ID: "u1", theirs.ID: "u2"} {
		if _, err := f.i.db.Exec(t.Context(), `UPDATE entries SET author_id = $2 WHERE id = $1`, id, author); err != nil {
			t.Fatal(err)
		}
	}
	f.publish(mine)
	f.publish(theirs)
	own := search.Scope{Collection: "notes", Author: "u1"}
	if got := f.find("lighthouse", own); slugs(got) != "mine" {
		t.Fatalf("an own scope finds %s", slugs(got))
	}
	if got := f.findIn("en", "lighthose", true, own); slugs(got) != "mine" {
		t.Fatalf("an own scope finds %s by typos", slugs(got))
	}
	both := []search.Scope{own, {Collection: "articles"}}
	f.publish(f.create("articles", "a-lighthouse", map[string]any{"title": "Lighthouse history"}))
	if got := f.find("lighthouse", both...); slugs(got) != "a-lighthouse,mine" && slugs(got) != "mine,a-lighthouse" {
		t.Fatalf("scopes of different rules = %s", slugs(got))
	}
}

func TestSearchDoesNotIndexWhatAsksNotToBe(t *testing.T) {
	f := newSearchFixture(t)
	f.publish(f.create("articles", "hidden", map[string]any{"title": "Secret garden", "seo": map[string]any{"noindex": true}}))
	f.publish(f.create("articles", "shown", map[string]any{"title": "Secret recipe", "seo": map[string]any{"title": "Best recipe", "description": "Cooking", "canonical": "https://example.org/x"}}))
	if got := f.find("secret"); slugs(got) != "shown" {
		t.Fatalf("find(secret) = %s; want the entry that did not ask to stay out", slugs(got))
	}
	if got := f.find("cooking"); slugs(got) != "shown" {
		t.Fatalf("the SEO description is not searched: %s", slugs(got))
	}
}

func TestSearchLookupAnswersOnlyForVisibleEntries(t *testing.T) {
	f := newSearchFixture(t)
	a := f.publish(f.create("articles", "one", map[string]any{"title": "One"}))
	b := f.publish(f.create("articles", "two", map[string]any{"title": "Two"}))
	draft := f.create("articles", "draft", map[string]any{"title": "Draft"})
	other := f.publish(f.create("notes", "elsewhere", map[string]any{"title": "Elsewhere"}))
	req := search.Request{Locale: "en", Scopes: []search.Scope{{Collection: "articles"}}}
	got, err := f.i.Lookup(t.Context(), req, []string{b.ID, "not-an-id", draft.ID, other.ID, a.ID})
	if err != nil || slugs(got) != "two,one" {
		t.Fatalf("Lookup() = %s, %v; want the two published articles in the order asked", slugs(got), err)
	}
	if got, err := f.i.Lookup(t.Context(), req, []string{"nope"}); err != nil || got != nil {
		t.Fatalf("Lookup() of nothing valid = %v, %v", got, err)
	}
	if got, err := f.i.Find(t.Context(), search.Request{Text: "x", Locale: "en"}); err != nil || got != nil {
		t.Fatalf("Find() in no scope = %v, %v", got, err)
	}
	if counts, err := f.i.Count(t.Context(), search.Request{Text: "x", Locale: "en"}); err != nil || len(counts) != 0 {
		t.Fatalf("Count() in no scope = %v, %v", counts, err)
	}
}

func TestSearchFollowsASchemaMigrationOfPublishedEntries(t *testing.T) {
	f := newSearchFixture(t)
	f.publish(f.create("articles", "old", map[string]any{"title": "Old title"}))
	// A migration rewrites stored copies in place; the trigger follows without any code of ours.
	if _, err := f.i.db.Exec(t.Context(), `UPDATE entries SET published_data = jsonb_set(published_data, '{title}', '"Renamed by a migration"') WHERE published_slug = 'old'`); err != nil {
		t.Fatal(err)
	}
	if got := f.find("renamed"); slugs(got) != "old" {
		t.Fatalf("a rewritten copy is not found: %s", slugs(got))
	}
	if got := f.find("old"); len(got) != 0 {
		t.Fatalf("the old words are still found: %s", slugs(got))
	}
}

// Entries that are online when the migration runs are indexed by it.
func TestSearchMigrationIndexesWhatIsAlreadyOnline(t *testing.T) {
	f := newSearchFixture(t)
	f.publish(f.create("articles", "before", map[string]any{"title": "Published before the migration"}))
	down, err := os.ReadFile("../../database/migrations/0010_search.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, err := os.ReadFile("../../database/migrations/0010_search.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, script := range [][]byte{down, up} {
		if _, err := f.i.db.Exec(t.Context(), string(script)); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.find("migration"); slugs(got) != "before" {
		t.Fatalf("an entry already online is not indexed by the migration: %s", slugs(got))
	}
}

func TestSearchTextKeepsWordsOnly(t *testing.T) {
	db := testDB(t)
	var got string
	err := db.QueryRow(t.Context(), `SELECT search_text($1::jsonb)`, `{
		"title": "Hello", "type": "x", "heroUrl": "https://a.example", "authorId": "7", "date": "2026-12-01",
		"tags": ["one", "/path/only", "9b2f4f3a-0a1b-4c5d-8e9f-001122334455", "#a1b2c3"], "n": 3, "ok": true, "none": null,
		"deep": {"type": "doc", "marks": [{"type": "bold"}], "content": [{"text": "World"}]}}`).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	words := strings.Fields(got)
	slices.Sort(words)
	if want := []string{"Hello", "World", "one"}; !slices.Equal(words, want) {
		t.Fatalf("search_text() = %v, want %v", words, want)
	}
	var deep string
	nested := strings.Repeat(`{"a":`, 40) + `"too deep"` + strings.Repeat(`}`, 40)
	if err := db.QueryRow(t.Context(), fmt.Sprintf(`SELECT search_text('%s'::jsonb)`, nested)).Scan(&deep); err != nil || deep != "" {
		t.Fatalf("search_text() of a document nested 40 deep = %q, %v; want nothing: the walk is bounded", deep, err)
	}
}
