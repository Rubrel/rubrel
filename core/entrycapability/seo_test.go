package entrycapability_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-SEO-01, F-IA-03, ADR-0045, ADR-0051: the search and sharing fields are written through the
// same drafts, permissions and field rules as the others.

// advertised is the schema of a collection's entries as the caller is told it.
func (f *fixture) advertised(role permission.Role, collection string) *validation.Schema {
	f.t.Helper()
	out := f.must(f.as(role), "site.listCollections", `{}`)
	for _, c := range out["collections"].([]any) {
		info := c.(map[string]any)
		if info["handle"] != collection {
			continue
		}
		schema, err := validation.Compile(json.RawMessage(asJSON(f.t, info["schema"])))
		if err != nil {
			f.t.Fatal(err)
		}
		return schema
	}
	f.t.Fatalf("%s is not listed", collection)
	return nil
}

func TestCollectionsAdvertiseTheSEOFields(t *testing.T) {
	f := newFixture(t)
	schema := f.advertised(admin(), "blog-posts")
	if err := schema.Validate(json.RawMessage(`{"title":"T","seo":{"title":"S","description":"D","canonical":"/x","noindex":true}}`)); err != nil {
		t.Errorf("the advertised schema refuses the SEO fields: %v", err)
	}
	if err := schema.Validate(json.RawMessage(`{"title":"T","seo":{"keywords":"x"}}`)); err == nil {
		t.Error("the advertised schema takes an unknown SEO field")
	}
}

func TestDraftsCarryTheSEOFields(t *testing.T) {
	f := newFixture(t)
	ctx := f.as(admin())
	made := f.must(ctx, "blogPosts.createDraft", `{"slug":"a","data":{"title":"T","seo":{"title":"Search title"}}}`)
	input := `{"id":"` + made["id"].(string) + `","updatedAt":"` + made["updatedAt"].(string) + `","data":{"seo":{"description":"D"}}}`
	f.must(ctx, "blogPosts.updateDraft", input)
	got := f.must(ctx, "blogPosts.get", `{"id":"`+made["id"].(string)+`"}`)
	data := asJSON(t, got["data"])
	// The object is one field: it is replaced as a whole, as the description of the update says.
	if !strings.Contains(data, `"seo":{"description":"D"}`) || got["status"] != "draft" {
		t.Errorf("entry = %s, %v", data, got["status"])
	}
	_, err := f.invoke(ctx, "blogPosts.createDraft", `{"slug":"b","data":{"title":"T","seo":{"canonical":"javascript:alert(1)"}}}`)
	if err == nil || !strings.Contains(err.Error(), "canonical") {
		t.Errorf("an unsafe canonical address = %v", err)
	}
}

func TestSEOFollowsTheFieldRules(t *testing.T) {
	f := newFixture(t)
	role := func(access permission.FieldAccess) permission.Role {
		return permission.Role{
			Grants:     grants("blog-posts", capability.Read, capability.Create),
			FieldRules: []permission.FieldRule{{Collection: "blog-posts", Field: "seo", Access: access}},
		}
	}
	for _, access := range []permission.FieldAccess{permission.Hidden, permission.ReadOnly} {
		_, err := f.invoke(f.as(role(access)), "blogPosts.createDraft", `{"slug":"a","data":{"title":"T","seo":{"title":"S"}}}`)
		if err == nil {
			t.Errorf("%s: the SEO fields were written", access)
		}
	}
	out := f.must(f.as(role(permission.Hidden)), "site.listCollections", `{}`)
	if listed := asJSON(t, out); strings.Contains(listed, `"seo"`) {
		t.Errorf("a hidden SEO field is advertised: %s", listed)
	}
}

// A collection that declares its own seo property keeps its meaning of it.
func TestOwnSEOFieldIsLeftAlone(t *testing.T) {
	f := newFixture(t)
	f.collection("notes", "Notes", `{"type":"object","additionalProperties":false,"properties":{"seo":{"type":"string"}}}`)
	if err := f.advertised(admin(), "notes").Validate(json.RawMessage(`{"seo":"words"}`)); err != nil {
		t.Errorf("own seo field: %v", err)
	}
}

// Menus and global content have no page, so they neither advertise nor take SEO fields (ADR 0055).
func TestMenusAndGlobalContentHaveNoSEOFields(t *testing.T) {
	f := newFixture(t)
	for handle, c := range map[string]struct {
		kind   content.Kind
		schema json.RawMessage
	}{
		"shared": {content.KindGlobal, json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"text":{"type":"string"}}}`)},
		"header": {content.KindMenu, nil},
	} {
		if _, err := f.service.CreateCollection(t.Context(), content.Collection{Handle: handle, Name: handle, Kind: c.kind}, c.schema); err != nil {
			t.Fatal(err)
		}
		if err := f.advertised(admin(), handle).Validate(json.RawMessage(`{"seo":{"title":"S"}}`)); err == nil {
			t.Errorf("%s advertises the SEO fields", handle)
		}
		_, err := f.invoke(f.as(admin()), handle+".createDraft", `{"slug":"`+handle+`","data":{"seo":{"title":"S"}}}`)
		if err == nil || !strings.Contains(err.Error(), "seo") {
			t.Errorf("%s takes the SEO fields: %v", handle, err)
		}
	}
}
