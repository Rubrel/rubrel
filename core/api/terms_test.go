package api_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// Spec: F-CONT-06, F-CONT-01, ADR-0082: classifications are collections of terms, attached to others by
// a reference field. Terms are filtered on, and entries are placed by hand, over HTTP.

const collections = "/api/v1/collections"

func idsOf(entries []any) []string {
	var ids []string
	for _, e := range entries {
		ids = append(ids, e.(map[string]any)["id"].(string))
	}
	return ids
}

func TestEntriesAreFilteredByTheirTerms(t *testing.T) {
	p := newPublisher(t, nil)
	p.expect(p.admin, http.MethodPost, collections, `{"handle": "topics", "name": "Topics", "classification": true, "sort": "tree",
		"model": {"blueprints": [{"key": "default", "fields": [
			{"key": "title", "type": "text"}, {"key": "parent", "type": "reference", "to": ["topics"]}]}]}}`, http.StatusCreated)
	p.expect(p.admin, http.MethodPost, collections, `{"handle": "posts", "name": "Posts", "model": {"blueprints": [{"key": "default", "fields": [
		{"key": "title", "type": "text"}, {"key": "topic", "type": "reference", "to": ["topics"]},
		{"key": "tags", "type": "reference", "to": ["topics"], "multiple": true}]}]}}`, http.StatusCreated)
	term := func(slug string) string {
		return p.expect(p.admin, http.MethodPost, collections+"/topics/entries", fmt.Sprintf(`{"slug": %q, "data": {"title": %q}}`, slug, slug), http.StatusCreated)["id"].(string)
	}
	news, sport := term("news"), term("sport")
	post := func(slug, topic string, tags ...string) string {
		data := fmt.Sprintf(`{"title": %q, "topic": %q, "tags": [`, slug, topic)
		for i, tag := range tags {
			if i > 0 {
				data += ","
			}
			data += fmt.Sprintf("%q", tag)
		}
		return p.expect(p.admin, http.MethodPost, collections+"/posts/entries", `{"slug": "`+slug+`", "data": `+data+`]}}`, http.StatusCreated)["id"].(string)
	}
	a, b, c := post("a", news, sport), post("b", sport), post("c", news, news, sport)
	list := func(filter string) []string {
		r := p.expect(p.admin, http.MethodGet, collections+"/posts/entries?sort=slug&filter="+url.QueryEscape(filter), "", http.StatusOK)
		return idsOf(r["entries"].([]any))
	}
	// A single reference holds an ID, a multiple one a list.
	if got := list(`{"topic": "` + news + `"}`); !slices.Equal(got, []string{a, c}) {
		t.Errorf("one term = %v, want %v", got, []string{a, c})
	}
	if got := list(`{"topic": {"in": ["` + news + `", "` + sport + `"]}}`); !slices.Equal(got, []string{a, b, c}) {
		t.Errorf("either term = %v", got)
	}
	if got := list(`{"tags": {"contains": "` + sport + `"}}`); !slices.Equal(got, []string{a, c}) {
		t.Errorf("a tag = %v", got)
	}
	if got := list(`{"topic": "` + sport + `", "tags": {"contains": "` + news + `"}}`); len(got) != 0 {
		t.Errorf("both = %v, want none", got)
	}
	r := p.send(p.admin, http.MethodGet, collections+"/posts/entries?filter="+url.QueryEscape(`{"topic": "not-an-id"}`), "")
	if r.status != http.StatusOK {
		t.Errorf("a term that matches nothing = %d", r.status)
	}
	// The collection tells the admin which collections hold terms and how.
	got := p.expect(p.admin, http.MethodGet, collections+"/topics", "", http.StatusOK)
	if got["classification"] != true || got["can_reorder"] != true {
		t.Errorf("topics = classification %v, can_reorder %v", got["classification"], got["can_reorder"])
	}
	got = p.expect(p.admin, http.MethodGet, collections+"/posts", "", http.StatusOK)
	if got["classification"] != nil || got["can_reorder"] != nil {
		t.Errorf("posts = classification %v, can_reorder %v, want neither", got["classification"], got["can_reorder"])
	}
}

func TestEntriesAreReorderedOverHTTP(t *testing.T) {
	p := newPublisher(t, nil)
	p.expect(p.admin, http.MethodPost, collections, `{"handle": "faq", "name": "FAQ", "sort": "manual", "schema": {"type": "object", "properties": {"title": {"type": "string"}}}}`, http.StatusCreated)
	var ids []string
	for _, slug := range []string{"one", "two", "three"} {
		ids = append(ids, p.expect(p.admin, http.MethodPost, collections+"/faq/entries", `{"slug": "`+slug+`", "data": {"title": "`+slug+`"}}`, http.StatusCreated)["id"].(string))
	}
	order := func() []string {
		return idsOf(p.expect(p.admin, http.MethodGet, collections+"/faq/entries", "", http.StatusOK)["entries"].([]any))
	}
	if got := order(); !slices.Equal(got, ids) {
		t.Fatalf("before = %v, want creation order %v", got, ids)
	}
	want := []string{ids[2], ids[0], ids[1]}
	p.expect(p.admin, http.MethodPost, collections+"/faq/reorder", fmt.Sprintf(`{"ids": [%q, %q, %q]}`, want[0], want[1], want[2]), http.StatusNoContent)
	if got := order(); !slices.Equal(got, want) {
		t.Errorf("after = %v, want %v", got, want)
	}
	// Refusals: no list, a stranger, an agent without the permission over all entries, a public token,
	// a collection sorted by date, no such collection.
	p.expect(p.admin, http.MethodPost, collections+"/faq/reorder", `{"ids": []}`, http.StatusUnprocessableEntity)
	p.expect(p.public, http.MethodPost, collections+"/faq/reorder", fmt.Sprintf(`{"ids": [%q]}`, ids[0]), http.StatusForbidden)
	p.expect("", http.MethodPost, collections+"/faq/reorder", fmt.Sprintf(`{"ids": [%q]}`, ids[0]), http.StatusUnauthorized)
	p.expect(p.admin, http.MethodPost, collections+"/news/reorder", fmt.Sprintf(`{"ids": [%q]}`, ids[0]), http.StatusUnprocessableEntity)
	p.expect(p.admin, http.MethodPost, collections+"/nothing/reorder", fmt.Sprintf(`{"ids": [%q]}`, ids[0]), http.StatusNotFound)
}
