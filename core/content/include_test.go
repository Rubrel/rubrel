package content_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/permission"
)

// F-CONT-08, ADR 0011: include loads the entries that reference fields point to, up to three levels,
// each once, as the caller may read them.

type bookshelf struct {
	f                      *flow
	company, author, other content.Entry
	post1, post2, off      content.Entry
}

func newBookshelf(t *testing.T) *bookshelf {
	t.Helper()
	f := newFlow(t)
	ctx := t.Context()
	models := map[string]model.Model{
		"companies": {Blueprints: []model.Blueprint{{Key: "c", Fields: []model.Field{{Key: "name", Type: model.Text}, {Key: "logo", Type: model.Media}}}}},
		"authors": {Blueprints: []model.Blueprint{{Key: "a", Fields: []model.Field{
			{Key: "name", Type: model.Text}, {Key: "company", Type: model.Reference, To: []string{"companies"}}, {Key: "mentor", Type: model.Reference, To: []string{"authors"}}}}}},
		"posts": {Blueprints: []model.Blueprint{{Key: "p", Fields: []model.Field{
			{Key: "title", Type: model.Text}, {Key: "author", Type: model.Reference, To: []string{"authors"}},
			{Key: "authors", Type: model.Reference, To: []string{"authors"}, Multiple: true},
			{Key: "either", Type: model.Reference, To: []string{"authors", "companies"}},
			{Key: "secret", Type: model.Reference, To: []string{"companies"}}}}}},
	}
	for _, handle := range []string{"companies", "authors", "posts"} {
		schema, err := f.service.CompileModel(ctx, models[handle])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.service.CreateCollection(ctx, content.Collection{Handle: handle, Name: handle}, schema); err != nil {
			t.Fatal(err)
		}
	}
	add := func(collection, slug, data string) content.Entry {
		e, err := f.service.CreateEntry(ctx, content.Entry{Collection: collection, Slug: slug, Data: json.RawMessage(data)})
		if err != nil {
			t.Fatalf("CreateEntry(%s) = %v", slug, err)
		}
		return e
	}
	l := &bookshelf{f: f}
	l.company = add("companies", "acme", `{"name": "Acme"}`)
	l.other = add("authors", "mentor", `{"name": "Mentor"}`)
	l.author = add("authors", "ada", `{"name": "Ada", "company": "`+l.company.ID+`", "mentor": "`+l.other.ID+`"}`)
	l.post1 = add("posts", "one", `{"title": "One", "author": "`+l.author.ID+`", "authors": ["`+l.author.ID+`", "`+l.other.ID+`"], "secret": "`+l.company.ID+`"}`)
	l.post2 = add("posts", "two", `{"title": "Two", "author": "`+l.author.ID+`", "either": "`+l.company.ID+`"}`)
	l.off = add("posts", "three", `{"title": "Three"}`)
	return l
}

func ids(entries []content.Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Slug)
	}
	return out
}

func TestIncludeLoadsRelatedEntriesOnce(t *testing.T) {
	l := newBookshelf(t)
	ctx := t.Context()
	page, err := l.f.service.Entries(ctx, "posts", content.QueryParams{Sort: "slug", Include: "author,authors"})
	if err != nil {
		t.Fatalf("Entries(include) = %v", err)
	}
	// Both posts point to ada; post one also to the mentor: each author comes once, in the order met.
	if got := ids(page.Included); !slices.Equal(got, []string{"ada", "mentor"}) {
		t.Fatalf("included = %v, want ada, mentor", got)
	}
	if len(page.Entries) != 3 {
		t.Fatalf("entries = %d, want the page itself unchanged", len(page.Entries))
	}

	page, err = l.f.service.Entries(ctx, "posts", content.QueryParams{Sort: "slug", Include: "author.company,author.mentor"})
	if err != nil || !slices.Equal(ids(page.Included), []string{"ada", "acme", "mentor"}) {
		t.Fatalf("included along two paths = %v, %v; want ada, acme, mentor", ids(page.Included), err)
	}

	// Three levels: post, author, mentor, whose company is none; the walk stops where the data stops.
	page, err = l.f.service.Entries(ctx, "posts", content.QueryParams{Include: "author.mentor.company"})
	if err != nil || !slices.Equal(ids(page.Included), []string{"ada", "mentor"}) {
		t.Fatalf("included three levels deep = %v, %v", ids(page.Included), err)
	}

	// A polymorphic field leads on through whichever target has the next field.
	page, err = l.f.service.Entries(ctx, "posts", content.QueryParams{Filter: `{"slug": "two"}`, Include: "either"})
	if err != nil || !slices.Equal(ids(page.Included), []string{"acme"}) {
		t.Fatalf("polymorphic include = %v, %v", ids(page.Included), err)
	}
	page, err = l.f.service.Entries(ctx, "posts", content.QueryParams{Filter: `{"slug": "two"}`, Include: "either.company"})
	if err != nil || len(page.Included) != 1 {
		t.Fatalf("polymorphic include through one target = %v, %v", ids(page.Included), err)
	}

	// The sparse fieldset takes the references out of the entries, not out of the walk.
	page, err = l.f.service.Entries(ctx, "posts", content.QueryParams{Fields: "title", Include: "author"})
	if err != nil || len(page.Included) != 1 || strings.Contains(string(page.Entries[0].Data), "author") {
		t.Fatalf("include with a fieldset = %+v, %v", page, err)
	}
	if page, err = l.f.service.Entries(ctx, "posts", content.QueryParams{}); err != nil || page.Included != nil {
		t.Fatalf("no include = %+v, %v", page.Included, err)
	}
}

func TestIncludeRefusesWhatIsNotARelation(t *testing.T) {
	l := newBookshelf(t)
	long := "author.mentor.mentor.mentor"
	cases := map[string]struct{ include, code string }{
		"a data field":      {"title", content.CodeUnknownRelation},
		"unknown":           {"nope", content.CodeUnknownRelation},
		"not on the target": {"author.title", content.CodeUnknownRelation},
		"media field":       {"author.company.logo", content.CodeUnknownRelation},
		"too deep":          {long, content.CodeIncludeTooDeep},
		"too many":          {strings.Repeat("author,", content.MaxIncludePaths) + "authors", content.CodeMalformed},
	}
	for name, tc := range cases {
		_, err := l.f.service.Entries(t.Context(), "posts", content.QueryParams{Include: tc.include})
		var q *content.QueryError
		if !errors.As(err, &q) || q.Issues[0].Code != tc.code {
			t.Errorf("%s: %q = %v, want code %s", name, tc.include, err, tc.code)
		}
	}
	// Duplicates load once.
	page, err := l.f.service.Entries(t.Context(), "posts", content.QueryParams{Include: "author,author"})
	if err != nil || len(page.Included) != 1 {
		t.Fatalf("a path twice = %v, %v", ids(page.Included), err)
	}
}

// ADR 0011: each included entry is read as the caller reads its collection.
func TestIncludeFollowsThePermissionsOfTheCaller(t *testing.T) {
	l := newBookshelf(t)
	read := func(collections ...string) *permission.Set {
		role := permission.Role{Handle: "r", Name: "R"}
		for _, c := range collections {
			role.Grants = append(role.Grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: c, Action: capability.Read}, Scope: permission.All})
		}
		return permission.Compile(role)
	}
	// No right on authors: the authors are left out, not an error and not a leak.
	postsOnly := user(t.Context(), "u", read("posts"))
	page, err := l.f.service.Entries(postsOnly, "posts", content.QueryParams{Include: "author"})
	if err != nil || len(page.Included) != 0 || len(page.Entries) != 3 {
		t.Fatalf("include without the right to read authors = %v, %v", ids(page.Included), err)
	}
	both := user(t.Context(), "u", read("posts", "authors"))
	page, err = l.f.service.Entries(both, "posts", content.QueryParams{Include: "author.company"})
	wantIncluded(t, "include reaching a collection the caller cannot read", page, err, "ada")

	// A reference field the caller may not read is no relation, exactly as an unknown field.
	role := permission.Role{Handle: "r", Name: "R", FieldRules: []permission.FieldRule{{Collection: "posts", Field: "secret", Access: permission.Hidden}}}
	for _, c := range []string{"posts", "companies"} {
		role.Grants = append(role.Grants, permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: c, Action: capability.Read}, Scope: permission.All})
	}
	limited := user(t.Context(), "u", permission.Compile(role))
	_, err = l.f.service.Entries(limited, "posts", content.QueryParams{Include: "secret"})
	var q *content.QueryError
	if !errors.As(err, &q) || q.Issues[0].Code != content.CodeUnknownRelation {
		t.Fatalf("include of a hidden field = %v, want unknown_relation", err)
	}

	// A public reader sees included entries that are online only.
	reader := token(t, t.Context(), auth.PublicRead, "reader", read("posts", "authors"))
	for _, e := range []content.Entry{l.post1, l.author} {
		l.f.must(l.f.service.Publish(t.Context(), e.Collection, e.ID, content.Transition{}))
	}
	page, err = l.f.service.Entries(reader, "posts", content.QueryParams{Include: "author,authors"})
	wantIncluded(t, "published include (the mentor is not online)", page, err, "ada")
}

func wantIncluded(t *testing.T, what string, page content.Page, err error, want ...string) {
	t.Helper()
	if err != nil || !slices.Equal(ids(page.Included), want) {
		t.Fatalf("%s = %v, %v; want %v", what, ids(page.Included), err, want)
	}
}
