package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-RECH-03, ADR-0093: pinned entries first, then those sharing the most terms, never those excluded.

const nobody = "00000000-0000-0000-0000-000000000000"

// magazine is a flow with a classification, a collection of posts that shows related entries, and pages
// that do not.
type magazine struct {
	*flow
	go1, web, css content.Entry
}

func newMagazine(t *testing.T) *magazine {
	t.Helper()
	f := newFlow(t)
	ctx := t.Context()
	collection := func(c content.Collection, fields ...model.Field) {
		schema, err := f.service.CompileModel(ctx, shape(fields...))
		if err == nil {
			_, err = f.service.CreateCollection(ctx, c, schema)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	topics := []string{"topics"}
	collection(content.Collection{Handle: "topics", Name: "Topics", Classification: true, Sort: content.SortAsTree, Related: true},
		titleField, model.Field{Key: content.ParentField, Type: model.Reference, To: topics})
	collection(content.Collection{Handle: "posts", Name: "Posts", URLPattern: "/{slug}", Related: true}, titleField,
		model.Field{Key: "topics", Type: model.Reference, To: topics, Multiple: true},
		model.Field{Key: "main", Type: model.Reference, To: topics},
		model.Field{Key: "source", Type: model.Reference, To: []string{"news"}})
	collection(content.Collection{Handle: "pages", Name: "Pages"}, titleField)
	m := &magazine{flow: f}
	m.go1, m.web, m.css = m.add("topics", "go", ``), m.add("topics", "web", ``), m.add("topics", "css", ``)
	return m
}

// add creates an entry titled after its slug; more is the rest of its data.
func (m *magazine) add(collection, slug, more string) content.Entry {
	m.t.Helper()
	return m.must(m.service.CreateEntry(m.t.Context(), content.Entry{Collection: collection, Slug: slug, Data: json.RawMessage(`{"title": "` + slug + `"` + more + `}`)}))
}

func (m *magazine) write(collection, id, data string) {
	m.t.Helper()
	m.must(m.service.UpdateEntry(m.t.Context(), content.Entry{Collection: collection, ID: id, Data: json.RawMessage(data)}))
}

func (m *magazine) publish(entries ...content.Entry) {
	m.t.Helper()
	for _, e := range entries {
		m.must(m.service.Publish(m.t.Context(), e.Collection, e.ID, content.Transition{}))
	}
}

func about(terms ...content.Entry) string {
	return `, "topics": ["` + strings.Join(idsOf(terms), `", "`) + `"]`
}

func idsOf(entries []content.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.ID
	}
	return out
}

func choices(pinned, excluded []content.Entry) string {
	raw, _ := json.Marshal(content.RelatedChoices{Pinned: idsOf(pinned), Excluded: idsOf(excluded)})
	return `, "_related": ` + string(raw)
}

// names reads a list as "slug/reason".
func names(list content.RelatedList) []string {
	out := []string{}
	for _, r := range list.Entries {
		out = append(out, r.Entry.Slug+"/"+string(r.Reason))
	}
	return out
}

func (m *magazine) expect(ctx context.Context, what string, e content.Entry, limit int, want ...string) content.RelatedList {
	m.t.Helper()
	list, err := m.service.Related(ctx, e.Collection, e.ID, limit)
	if got := names(list); err != nil || !slices.Equal(got, append([]string{}, want...)) {
		m.t.Fatalf("%s: Related() = %v, %v; want %v", what, got, err, want)
	}
	return list
}

func TestRelatedEntriesAreRankedByTheTermsTheyShare(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	news := m.create(ctx, "press", "Press")
	start := m.add("posts", "start", about(m.go1, m.web)+`, "main": "`+m.css.ID+`", "source": "`+news.ID+`"`)
	m.expect(ctx, "alone", start, 6)
	m.add("posts", "one", about(m.go1))
	// The same term in two fields counts once; a term counts whichever field holds it.
	m.add("posts", "twice", about(m.go1)+`, "main": "`+m.go1.ID+`"`)
	m.add("posts", "three", about(m.go1, m.css)+`, "main": "`+m.web.ID+`"`)
	// A reference that is not to a classification brings nothing closer.
	m.add("posts", "source", `, "source": "`+news.ID+`"`)
	list := m.expect(ctx, "terms", start, 6, "three/terms", "twice/terms", "one/terms")
	if list.Entries[0].SharedTerms != 3 || list.Entries[1].SharedTerms != 1 {
		t.Fatalf("shared terms = %+v", list.Entries)
	}
	if want := idsOf([]content.Entry{m.go1, m.web, m.css}); !slices.Equal(list.Sources, want) || !slices.Equal(list.Groups, want) {
		t.Errorf("sources = %v, groups = %v", list.Sources, list.Groups)
	}
	m.expect(ctx, "a limit", start, 1, "three/terms")
	for _, limit := range []int{0, content.MaxRelated + 1} {
		if _, err := m.service.Related(ctx, "posts", start.ID, limit); !errors.Is(err, content.ErrInvalid) {
			t.Errorf("limit %d: %v", limit, err)
		}
	}
	if _, err := m.service.Related(ctx, "posts", nobody, 6); !errors.Is(err, content.ErrNotFound) {
		t.Errorf("no such entry: %v", err)
	}
	// The place of a term in its tree is not a term it holds.
	parent := `, "parent": "` + m.web.ID + `"`
	m.add("topics", "html", parent)
	m.expect(ctx, "siblings in a tree", m.add("topics", "js", parent), 6)
	// A term in the trash ranks nothing.
	for _, term := range []content.Entry{m.go1, m.web} {
		if err := m.service.DeleteEntry(ctx, "topics", term.ID, content.Confirmed()); err != nil {
			t.Fatal(err)
		}
	}
	m.expect(ctx, "deleted terms", start, 6, "three/terms")
}

func TestEditorsPinAndExclude(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	a, b, c := m.add("posts", "a", about(m.go1)), m.add("posts", "b", about(m.go1)), m.add("posts", "c", about(m.go1))
	page := m.add("pages", "page", ``)
	start := m.add("posts", "start", about(m.go1)+choices([]content.Entry{page, b}, []content.Entry{a}))
	m.expect(ctx, "pins and exclusions", start, 6, "page/pinned", "b/pinned", "c/terms")
	m.expect(ctx, "pins fill the limit", start, 1, "page/pinned")
	// Pinning itself shows nothing.
	m.write("posts", start.ID, `{"title": "start"`+choices([]content.Entry{start, c}, nil)+`}`)
	m.expect(ctx, "itself", start, 6, "c/pinned")

	for name, data := range map[string]string{
		"no such entry": `{"title": "x", "_related": {"pinned": ["` + nobody + `"]}}`,
		"not an ID":     `{"title": "x", "_related": {"pinned": ["a"]}}`,
		"twice":         `{"title": "x", "_related": {"excluded": ["` + a.ID + `", "` + a.ID + `"]}}`,
		"unknown key":   `{"title": "x", "_related": {"boost": 1}}`,
	} {
		_, err := m.service.CreateEntry(ctx, content.Entry{Collection: "posts", Slug: "bad", Data: json.RawMessage(data)})
		if !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
	// An exclusion is not a use, a pin is: deleting the pinned entry asks first.
	if err := m.service.DeleteEntry(ctx, "posts", a.ID); err != nil {
		t.Errorf("delete an excluded entry: %v", err)
	}
	if err := m.service.DeleteEntry(ctx, "posts", c.ID); !errors.Is(err, content.ErrReferenced) {
		t.Errorf("delete a pinned entry: %v", err)
	}
	usage, err := m.service.UsedIn(ctx, "posts", c.ID)
	if err != nil || len(usage.Entries) != 1 || usage.Entries[0].ID != start.ID {
		t.Errorf("UsedIn() = %+v, %v", usage, err)
	}
	// A pin whose entry is gone does not stop the next save.
	if err := m.service.DeleteEntry(ctx, "posts", c.ID, content.Confirmed()); err != nil {
		t.Fatal(err)
	}
	m.write("posts", start.ID, `{"title": "again"`+choices([]content.Entry{c}, nil)+`}`)
	m.expect(ctx, "a deleted pin", start, 6)
}

func TestRelatedEntriesAreTurnedOnPerCollection(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	a := m.add("posts", "a", about(m.go1))
	start := m.add("posts", "start", about(m.go1)+choices([]content.Entry{a}, nil))
	posts, err := m.service.Collection(ctx, "posts")
	if err != nil || !posts.Related {
		t.Fatalf("Collection() = %+v, %v", posts, err)
	}
	posts.Related = false
	if _, err := m.service.UpdateCollection(ctx, posts); err != nil {
		t.Fatal(err)
	}
	m.expect(ctx, "turned off", start, 6)
	for _, kind := range []content.Kind{content.KindGlobal, content.KindMenu} {
		_, err := m.service.CreateCollection(ctx, content.Collection{Handle: "single", Name: "Single", Kind: kind, Related: true}, nil)
		if !errors.Is(err, content.ErrInvalid) {
			t.Errorf("%s with related entries: %v", kind, err)
		}
	}
}

func TestThePublicSeesRelatedEntriesThatAreOnline(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	draft, online := m.add("posts", "draft", about(m.go1)), m.add("posts", "online", about(m.go1))
	expired, page := m.add("posts", "expired", about(m.go1)), m.add("pages", "page", ``)
	start := m.add("posts", "start", about(m.go1)+choices([]content.Entry{page, draft}, nil))
	m.publish(m.go1, online, start)
	m.must(m.service.Publish(ctx, "posts", expired.ID, content.Transition{UnpublishAt: time.Now().Add(time.Hour)}))
	if _, err := m.db.Exec(ctx, `UPDATE entries SET unpublish_at = now() - interval '1 second' WHERE id = $1`, expired.ID); err != nil {
		t.Fatal(err)
	}
	// A term added to the working copy is not public before it is published.
	later := m.add("posts", "later", ``)
	m.publish(later)
	m.write("posts", later.ID, `{"title": "later"`+about(m.go1)+`}`)

	public := func(want ...string) {
		t.Helper()
		list, err := m.service.PublishedRelated(ctx, m.current(start), 6)
		if got := names(list); err != nil || !slices.Equal(got, want) {
			t.Fatalf("PublishedRelated() = %v, %v; want %v", got, err, want)
		}
		if !slices.Contains(list.Sources, page.ID) || !slices.Contains(list.Sources, draft.ID) {
			t.Errorf("the pins that are offline are not among the sources: %v", list.Sources)
		}
	}
	public("online/terms")
	m.publish(page)
	public("page/pinned", "online/terms")
	m.expect(ctx, "an editor", start, 6, "page/pinned", "draft/pinned", "later/terms", "expired/terms", "online/terms")
}

func (m *magazine) current(e content.Entry) content.Entry {
	m.t.Helper()
	return m.must(m.service.Entry(m.t.Context(), e.Collection, e.ID))
}

// What a caller may not read is neither listed nor told by the ranking.
func TestRelatedEntriesFollowThePermissions(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	page := m.add("pages", "page", ``)
	m.add("posts", "a", about(m.go1))
	start := m.add("posts", "start", about(m.go1)+choices([]content.Entry{page}, nil))
	as := func(scope permission.Scope, rules []permission.FieldRule, collections ...string) context.Context {
		var grants []permission.Grant
		for _, c := range collections {
			grants = append(grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: c, Action: capability.Read}, Scope: scope})
		}
		return auth.WithPrincipal(ctx, auth.UserPrincipal("ann", permission.Compile(permission.Role{Grants: grants, FieldRules: rules})))
	}
	hide := func(field string) []permission.FieldRule {
		return []permission.FieldRule{{Collection: "posts", Field: field, Access: permission.Hidden}}
	}
	m.expect(as(permission.All, nil, "posts", "pages"), "both collections", start, 6, "page/pinned", "a/terms")
	m.expect(as(permission.All, nil, "posts"), "posts only", start, 6, "a/terms")
	m.expect(as(permission.All, hide("topics"), "posts", "pages"), "hidden terms", start, 6, "page/pinned")
	m.expect(as(permission.All, hide("_related"), "posts", "pages"), "hidden choices", start, 6, "a/terms")
	if _, err := m.service.Related(as(permission.All, nil, "pages"), "posts", start.ID, 6); !errors.Is(err, content.ErrForbidden) {
		t.Errorf("without permission: %v", err)
	}
	ann := as(permission.Own, nil, "posts")
	own := m.add("posts", "own", about(m.go1))
	m.add("posts", "own2", about(m.go1))
	if _, err := m.db.Exec(ctx, `UPDATE entries SET author_id = 'ann' WHERE slug LIKE 'own%'`); err != nil {
		t.Fatal(err)
	}
	m.expect(ann, "her own entries", own, 6, "own2/terms")
	usage, err := m.service.UsedIn(as(permission.All, hide("_related"), "posts", "pages"), "pages", page.ID)
	if err != nil || len(usage.Entries) != 0 || usage.Others != 1 {
		t.Errorf("UsedIn() with hidden choices = %+v, %v", usage, err)
	}
}

func TestRelatedEntriesAreInTheLanguageOfTheEntry(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	if err := m.languages(`{"default": "en", "others": ["fr"]}`); err != nil {
		t.Fatal(err)
	}
	french := func(e content.Entry, slug string) content.Entry {
		t.Helper()
		return m.must(m.service.CreateTranslation(ctx, e.Collection, e.ID, "fr", slug))
	}
	goFR := french(m.go1, "go-fr")
	pin, hidden, page := m.add("posts", "pin", about(m.go1)), m.add("posts", "hidden", about(m.go1)), m.add("pages", "page", ``)
	m.add("posts", "english", about(m.go1))
	french(pin, "epingle")
	french(hidden, "cache")
	start := m.add("posts", "start", about(m.go1)+choices([]content.Entry{pin, page}, []content.Entry{hidden}))
	// The copy still names the English entries: it shows their translations, and hides them.
	debut := french(start, "debut")
	// It points to the term in its own language, and shares it with those that point to the English one.
	voisin := french(m.add("posts", "neighbour", ``), "voisin")
	m.write("posts", voisin.ID, `{"title": "voisin"`+about(goFR)+`}`)
	list := m.expect(ctx, "in French", debut, 6, "epingle/pinned", "page/pinned", "voisin/terms")
	if list.Entries[0].PinnedID != pin.ID || list.Entries[1].PinnedID != page.ID {
		t.Errorf("pinned IDs = %q, %q; want those the editor pinned", list.Entries[0].PinnedID, list.Entries[1].PinnedID)
	}
	if list.Entries[2].SharedTerms != 1 {
		t.Errorf("shared terms = %+v", list.Entries[2])
	}
	m.expect(ctx, "in English", start, 6, "pin/pinned", "page/pinned", "english/terms")
}

// likeness proposes what a test tells it to.
type likeness struct {
	matches []content.RelatedMatch
	asked   []content.RelatedQuery
	err     error
}

func (l *likeness) RankRelated(_ context.Context, q content.RelatedQuery) ([]content.RelatedMatch, error) {
	l.asked = append(l.asked, q)
	return l.matches, l.err
}

// A ranker by likeness fills what pins and terms leave, and is never trusted with what may be shown.
func TestLikenessComesLastAndIsChecked(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	page, excluded := m.add("pages", "page", ``), m.add("posts", "excluded", ``)
	shares, close1, close2 := m.add("posts", "shares", about(m.go1)), m.add("posts", "close1", ``), m.add("posts", "close2", ``)
	start := m.add("posts", "start", about(m.go1)+choices(nil, []content.Entry{excluded}))
	l := &likeness{}
	for _, id := range []string{start.ID, page.ID, excluded.ID, shares.ID, nobody, close1.ID, close2.ID} {
		l.matches = append(l.matches, content.RelatedMatch{ID: id})
	}
	m.service = content.NewService(postgres.NewRepository(m.db), content.WithSimilarEntries(l))
	m.expect(ctx, "likeness", start, 6, "shares/terms", "close1/similar", "close2/similar")
	if q := l.asked[0]; q.Limit != 5 || q.Entry.ID != start.ID || !slices.Contains(q.Leave, shares.ID) {
		t.Errorf("asked %+v", q)
	}
	m.expect(ctx, "likeness within the limit", start, 2, "shares/terms", "close1/similar")
	m.expect(ctx, "nothing left to fill", start, 1, "shares/terms")
	if len(l.asked) != 2 {
		t.Errorf("asked %d times, want 2", len(l.asked))
	}
	l.err = errDown
	if _, err := m.service.Related(ctx, "posts", start.ID, 6); !errors.Is(err, errDown) {
		t.Errorf("a ranker that fails: %v", err)
	}
}

// The core's own fields survive a schema that closes the collection (F-CONT-09).
func TestAClosedSchemaKeepsTheFieldsOfTheCore(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	open := json.RawMessage(`{"type": "object", "properties": {"title": {"type": "string"}}}`)
	if _, err := m.service.CreateCollection(ctx, content.Collection{Handle: "open", Name: "Open", Related: true}, open); err != nil {
		t.Fatal(err)
	}
	pin := m.add("open", "pin", ``)
	e := m.add("open", "e", `, "seo": {"title": "S"}`+choices([]content.Entry{pin}, nil))
	closed := json.RawMessage(`{"type": "object", "additionalProperties": false, "properties": {"title": {"type": "string"}}}`)
	if _, err := m.service.ReviseSchema(ctx, "open", 1, closed); err != nil {
		t.Fatalf("ReviseSchema() = %v", err)
	}
	m.expect(ctx, "after the revision", e, 6, "pin/pinned")
}

func (f flaky) TranslationGroups(ctx context.Context, ids []string) (map[string]string, error) {
	if f.down("TranslationGroups") {
		return nil, errDown
	}
	return f.Repository.TranslationGroups(ctx, ids)
}

func (f flaky) EntriesByID(ctx context.Context, ids []string, published bool) ([]content.Entry, error) {
	if f.down("EntriesByID") {
		return nil, errDown
	}
	return f.Repository.EntriesByID(ctx, ids, published)
}

func (f flaky) Collections(ctx context.Context) ([]content.Collection, error) {
	if f.down("Collections") {
		return nil, errDown
	}
	return f.Repository.Collections(ctx)
}

func TestRelatedEntriesReportAStoreThatFails(t *testing.T) {
	m := newMagazine(t)
	ctx := t.Context()
	a := m.add("posts", "a", about(m.go1))
	start := m.add("posts", "start", about(m.go1)+choices([]content.Entry{a}, nil))
	m.add("posts", "b", about(m.go1))
	for method, calls := range map[string]int{"Collection": 2, "Collections": 1, "SchemaRevision": 1, "TranslationGroups": 1, "EntriesByID": 2, "Translations": 1} {
		for after := range calls {
			n := after
			service := content.NewService(flaky{postgres.NewRepository(m.db), method, &n})
			if _, err := service.Related(ctx, "posts", start.ID, 6); !errors.Is(err, errDown) {
				t.Errorf("%s down at call %d: %v", method, after+1, err)
			}
		}
	}
	n := 0
	service := content.NewService(flaky{postgres.NewRepository(m.db), "Collections", &n})
	if _, err := service.CreateEntry(ctx, content.Entry{Collection: "posts", Slug: "x", Data: json.RawMessage(`{"title": "x"` + choices([]content.Entry{a}, nil) + `}`)}); !errors.Is(err, errDown) {
		t.Errorf("a pin that cannot be checked: %v", err)
	}
}
