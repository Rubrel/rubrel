package entrycapability_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/entrycapability"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/styles"
)

// ADR 0042, ADR 0013: a token never holds styles.manage, so custom values are refused through MCP
// whatever its owner holds. Spec: ADR-0045.
func TestStylesGuard(t *testing.T) {
	f := newFixture(t)
	config, err := styles.Parse("styles.json", []byte(`{"version":1,"layout":{"content":"40rem","wide":"70rem"},"tokens":{"spacing":{"space-4":"1rem"},"color":{"ink":"#111"}}}`),
		map[string]styles.Supports{"paragraph": {"className": true, "anchor": true}})
	if err != nil {
		t.Fatal(err)
	}
	f.catalog.Styles = config
	ctx := f.as(admin())
	styled := func(attrs string) string {
		return `{"title":"T","body":{"type":"doc","content":[{"type":"paragraph","attrs":{"id":"p1",` + attrs + `}}]}}`
	}
	_, err = f.invoke(ctx, "blogPosts.createDraft", `{"slug":"a","data":`+styled(`"className":"mine"`)+`}`)
	wantProblem(t, err, problem.Forbidden)
	_, err = f.invoke(ctx, "blogPosts.createDraft", `{"slug":"a","data":`+styled(`"anchor":"not valid !"`)+`}`)
	if !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("invalid anchor: %v", err)
	}
	created := f.must(ctx, "blogPosts.createDraft", `{"slug":"a","data":`+styled(`"anchor":"intro"`)+`}`)
	read := f.must(ctx, "blogPosts.get", `{"id":"`+created["id"].(string)+`"}`)
	_, err = f.invoke(ctx, "blogPosts.updateDraft", `{"id":"`+read["id"].(string)+`","updatedAt":"`+read["updatedAt"].(string)+
		`","data":`+styled(`"className":"mine"`)+`}`)
	wantProblem(t, err, problem.Forbidden)
}

// broken fails one method of the content service, or changes what it reads.
type broken struct {
	entrycapability.Content
	fail   string
	status string
}

var errDown = errors.New("down")

func (b *broken) Collection(ctx context.Context, handle string) (content.Collection, error) {
	if b.fail == "collection" {
		return content.Collection{}, errDown
	}
	return b.Content.Collection(ctx, handle)
}

func (b *broken) CurrentSchema(ctx context.Context, handle string) (content.SchemaRevision, error) {
	rev, err := b.Content.CurrentSchema(ctx, handle)
	switch b.fail {
	case "schema":
		return rev, errDown
	case "garbled":
		rev.Schema = json.RawMessage(`[]`)
	case "defs":
		rev.Schema = json.RawMessage(`{"$defs":{"n":{"type":"string"}},"properties":{"title":{"$ref":"#/$defs/n"},"notes":{}}}`)
	}
	return rev, err
}

func (b *broken) Collections(ctx context.Context) ([]content.Collection, error) {
	if b.fail == "collections" {
		return nil, errDown
	}
	return b.Content.Collections(ctx)
}

func (b *broken) Entries(ctx context.Context, collection string, p content.QueryParams) (content.Page, error) {
	if b.fail == "entries" {
		return content.Page{}, errDown
	}
	return b.Content.Entries(ctx, collection, p)
}

func (b *broken) Entry(ctx context.Context, collection, id string) (content.Entry, error) {
	e, err := b.Content.Entry(ctx, collection, id)
	if b.status != "" {
		e.Status = b.status
	}
	if b.fail == "data" {
		e.Data = json.RawMessage(`[]`)
	}
	return e, err
}

// raced changes the entry between the check of a write and the write itself.
type raced struct {
	entrycapability.Content
	after func(content.Entry)
}

func (r *raced) Entry(ctx context.Context, collection, id string) (content.Entry, error) {
	e, err := r.Content.Entry(ctx, collection, id)
	if err == nil {
		r.after(e)
	}
	return e, err
}

// F-EDIT-03, ADR 0044: the write is conditional on the draft that was checked, so an entry that a person
// publishes or sends to review in between is left as it is.
func TestAnEntryThatMovedOnIsNotWritten(t *testing.T) {
	f := newFixture(t)
	ctx := f.as(admin())
	for slug, move := range map[string]func(context.Context, string, string, content.Transition) (content.Entry, error){
		"published": f.service.Publish,
		"in-review": f.service.Submit,
	} {
		created := f.must(ctx, "blogPosts.createDraft", `{"slug":"`+slug+`","data":{"title":"A"}}`)
		id := created["id"].(string)
		f.catalog.Content = &raced{Content: f.service, after: func(e content.Entry) {
			if _, err := move(ctx, "blog-posts", e.ID, content.Transition{}); err != nil {
				t.Fatal(err)
			}
		}}
		_, err := f.invoke(ctx, "blogPosts.updateDraft", `{"id":"`+id+`","updatedAt":"`+created["updatedAt"].(string)+`","data":{"title":"B"}}`)
		if !errors.Is(err, content.ErrConflict) {
			t.Errorf("%s: %v", slug, err)
		}
		f.catalog.Content = f.service
		stored, err := f.service.Entry(ctx, "blog-posts", id)
		if err != nil || !strings.Contains(string(stored.Data), `"A"`) {
			t.Errorf("%s: %s %v", slug, stored.Data, err)
		}
	}
}

// Only a draft is changed (ADR 0008): the seam of the publication workflow.
func TestOnlyDraftsChange(t *testing.T) {
	f := newFixture(t)
	ctx := f.as(admin())
	created := f.must(ctx, "blogPosts.createDraft", `{"slug":"a","data":{"title":"A"}}`)
	f.catalog.Content = &broken{Content: f.service, status: "published"}
	_, err := f.invoke(ctx, "blogPosts.updateDraft",
		`{"id":"`+created["id"].(string)+`","updatedAt":"`+created["updatedAt"].(string)+`","data":{"title":"B"}}`)
	wantProblem(t, err, problem.Conflict)
}

func TestFailuresOfTheService(t *testing.T) {
	f := newFixture(t)
	full, limited := f.as(admin()), f.as(restricted())
	created := f.must(full, "blogPosts.createDraft", `{"slug":"a","data":{"title":"A"}}`)
	id, at := created["id"].(string), created["updatedAt"].(string)
	b := &broken{Content: f.service}
	f.catalog.Content = b
	for _, c := range []struct {
		fail string
		ctx  context.Context
		call string
		args string
	}{
		{"collections", full, "site.listCollections", `{}`},
		{"entries", full, "blogPosts.list", `{}`},
		{"collection", full, "site.listCollections", `{}`},
		{"schema", full, "site.listCollections", `{}`},
		{"garbled", limited, "site.listCollections", `{}`},
		{"data", limited, "blogPosts.get", `{"id":"` + id + `"}`},
		{"data", full, "blogPosts.updateDraft", `{"id":"` + id + `","updatedAt":"` + at + `","data":{}}`},
	} {
		b.fail = c.fail
		if _, err := f.invoke(c.ctx, c.call, c.args); err == nil {
			t.Errorf("%s with a failing %s succeeded", c.call, c.fail)
		}
	}
	// Shared definitions stay in the schema of a caller with hidden fields.
	b.fail = "defs"
	got := asJSON(t, f.must(limited, "site.listCollections", `{}`))
	if !strings.Contains(got, `"$defs"`) || strings.Contains(got, `"notes"`) || strings.Contains(got, `"required":[`+`"title"]`) {
		t.Errorf("collections = %s", got)
	}
}

// A role that hides nothing reads the schema as it is stored.
func TestReadOnlyRulesKeepTheSchema(t *testing.T) {
	f := newFixture(t)
	role := restricted()
	role.FieldRules = []permission.FieldRule{{Collection: "blog-posts", Field: "source", Access: permission.ReadOnly}}
	got := asJSON(t, f.must(f.as(role), "site.listCollections", `{}`))
	if !strings.Contains(got, `"additionalProperties":false`) {
		t.Errorf("collections = %s", got)
	}
}

type allowAll struct{}

func (allowAll) Authorize(context.Context, capability.Permission) error { return nil }

// A handler refuses on its own a call without a caller, even behind an authorizer that lets all pass.
func TestHandlersNeedACaller(t *testing.T) {
	f := newFixture(t)
	registry, err := f.catalog.Registry(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	at := `"updatedAt":"2000-01-01T00:00:00Z"`
	for id, args := range map[string]string{
		"site.listCollections": `{}`, "blogPosts.list": `{}`, "blogPosts.get": `{"id":"x"}`,
		"blogPosts.createDraft": `{"slug":"z","data":{}}`, "blogPosts.updateDraft": `{"id":"x",` + at + `,"data":{}}`,
	} {
		_, err := registry.Invoke(t.Context(), capability.MCP, allowAll{}, id, json.RawMessage(args))
		if !errors.Is(err, capability.ErrForbidden) {
			t.Errorf("%s: %v", id, err)
		}
	}
}
