package wpimport

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/outbound"
)

// Spec: F-IMP-01, ADR-0084: the REST API of a site is read page by page through the guarded client, and
// gives the same facts as an export.

// site is a WordPress REST API in memory: it answers by path, with the pages of a listing in a slice.
type site struct {
	// answers maps a route ("/types", "/posts") to its pages; a string is the body of the page.
	answers map[string][]string
	status  map[string]int
	// calls records the addresses asked for.
	calls []string
	// big makes the answers larger than a page may be.
	big bool
	// plain makes the site answer at ?rest_route= only.
	plain bool
}

func (s *site) Do(_ context.Context, r outbound.Request) (outbound.Response, error) {
	u, err := url.Parse(r.URL)
	if err != nil {
		return outbound.Response{}, err
	}
	s.calls = append(s.calls, r.URL)
	var route string
	if s.plain {
		route = strings.TrimPrefix(u.Query().Get("rest_route"), "/wp/v2")
		if u.Query().Get("rest_route") == "" {
			return outbound.Response{Status: 404}, nil
		}
	} else {
		_, after, found := strings.Cut(u.Path, "/wp-json/wp/v2")
		if !found {
			return outbound.Response{Status: 404}, nil
		}
		route = after
	}
	if st, ok := s.status[route]; ok {
		return outbound.Response{Status: st, Header: http.Header{}}, nil
	}
	pages, ok := s.answers[route]
	if !ok {
		return outbound.Response{Status: 404}, nil
	}
	page := 1
	_, _ = fmt.Sscan(u.Query().Get("page"), &page)
	header := http.Header{"X-Wp-Totalpages": {fmt.Sprint(len(pages))}}
	if page > len(pages) {
		return outbound.Response{Status: 400, Header: header}, nil
	}
	body := pages[page-1]
	if s.big {
		body += strings.Repeat(" ", 1000)
	}
	return outbound.Response{Status: 200, Header: header, Body: []byte(body)}, nil
}

func wordpress() *site {
	return &site{answers: map[string][]string{
		"/users": {`[{"id":1,"name":"Edith Editor","slug":"editor"}]`},
		"/types": {`{"post":{"slug":"post","rest_base":"posts"},"page":{"slug":"page","rest_base":"pages"},"attachment":{"slug":"attachment","rest_base":"media"},
			"event":{"slug":"event","rest_base":"events"},"wp_block":{"slug":"wp_block","rest_base":"blocks"},"nav_menu_item":{"slug":"nav_menu_item","rest_base":"menu-items"},"broken":{"slug":"broken"}}`},
		"/taxonomies": {`{"category":{"slug":"category","rest_base":"categories"},"post_tag":{"slug":"post_tag","rest_base":"tags"},"nothing":{"slug":"nothing"}}`},
		"/categories": {`[{"id":3,"name":"News","slug":"news","parent":0,"description":"All the news"}]`, `[{"id":4,"name":"Local","slug":"local","parent":3}]`},
		"/tags":       {`[{"id":5,"name":"Garden","slug":"garden","parent":0}]`},
		"/media":      {`[{"id":101,"slug":"garden","source_url":"https://old.example.org/wp-content/uploads/garden.jpg","alt_text":"Rows","mime_type":"image/jpeg","title":{"rendered":"garden"}}]`},
		"/posts": {`[{"id":10,"date_gmt":"2024-03-04T10:00:00","modified_gmt":"2024-03-05T08:00:00","slug":"hello","status":"publish","link":"https://old.example.org/hello/",
			"author":1,"featured_media":101,"categories":[4,99],"tags":[5],"parent":0,
			"title":{"rendered":" Hello "},"content":{"rendered":"<p>Body</p>","protected":false},"excerpt":{"rendered":"<p>Ex</p>"},
			"acf":{"rating":4,"subtitle":"Sub","featured":true,"link":{"url":"https://e.org","title":"E"}},"yoast_head_json":{"title":"SEO title","description":"SEO description"}}]`},
		"/pages": {`[{"id":20,"date_gmt":"bad","slug":"about","status":"publish","link":"https://old.example.org/about/","author":2,"parent":0,"title":{"rendered":"About"},
			"content":{"rendered":"<p>About</p>","protected":true},"acf":[]},{"id":21,"slug":"team","status":"publish","parent":20,"title":{"rendered":"Team"},"content":{"rendered":""},"acf":false}]`},
		"/events": {`[]`},
	}, status: map[string]int{}}
}

func TestReadsTheRESTAPI(t *testing.T) {
	s := wordpress()
	src, err := NewREST("https://old.example.org/some/page/wp-json/wp/v2/posts?x=1", s, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if src.Site() != "old.example.org" {
		t.Errorf("Site() = %q", src.Site())
	}
	got := walk(t, src)
	if len(got.authors) != 1 || got.authors[0] != (Author{ID: "1", Login: "editor", Name: "Edith Editor"}) {
		t.Errorf("authors = %+v", got.authors)
	}
	if len(got.terms) != 3 || got.terms[1] != (Term{ID: "4", Taxonomy: "category", Slug: "local", Name: "Local", Parent: "news"}) || got.terms[0].Description != "All the news" {
		t.Errorf("terms = %+v", got.terms)
	}
	byID := map[string]Item{}
	for _, it := range got.items {
		byID[it.ID] = it
	}
	if len(got.items) != 4 {
		t.Fatalf("items = %+v", got.items)
	}
	checkRESTPost(t, byID["10"])
	checkRESTOthers(t, byID)
	// Two pages of categories: the second was asked for, with the page number and a hundred a page.
	if !strings.Contains(strings.Join(s.calls, "\n"), "/wp-json/wp/v2/categories?context=view&page=2&per_page=100") {
		t.Errorf("calls = %v", s.calls)
	}
}

func checkRESTPost(t *testing.T, post Item) {
	t.Helper()
	if post.Type != "post" || post.Title != "Hello" || post.Author != "Edith Editor" || post.Featured != "101" || post.Slug != "hello" || post.Content != "<p>Body</p>" ||
		post.SEOTitle != "SEO title" || post.SEODescription != "SEO description" || post.Fields["rating"] != 4.0 || post.Fields["subtitle"] != "Sub" || post.Fields["featured"] != true ||
		post.Date.Format("2006-01-02 15:04") != "2024-03-04 10:00" || post.Modified.Day() != 5 || post.Protected {
		t.Errorf("post = %+v", post)
	}
	if len(post.Terms) != 2 || post.Terms[0] != (TermRef{Taxonomy: "category", Slug: "local"}) || post.Terms[1] != (TermRef{Taxonomy: "post_tag", Slug: "garden"}) {
		t.Errorf("terms of the post = %+v", post.Terms)
	}
}

func checkRESTOthers(t *testing.T, byID map[string]Item) {
	t.Helper()
	if page, team := byID["20"], byID["21"]; !page.Protected || page.Fields != nil || !page.Date.IsZero() || team.Parent != "20" || team.Fields != nil {
		t.Errorf("pages = %+v, %+v", page, team)
	}
	if m := byID["101"]; m.Type != "attachment" || m.URL != "https://old.example.org/wp-content/uploads/garden.jpg" || m.Alt != "Rows" || m.MIME != "image/jpeg" {
		t.Errorf("media = %+v", m)
	}
}

func TestReadsASiteWithoutPrettyPermalinks(t *testing.T) {
	s := wordpress()
	s.plain = true
	src, err := NewREST("https://old.example.org/blog/", s, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if got := walk(t, src); len(got.items) != 4 {
		t.Errorf("items = %d", len(got.items))
	}
}

func TestPrivateUsersAreNotAnError(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		s := wordpress()
		s.status["/users"] = status
		src, _ := NewREST("https://old.example.org", s, DefaultLimits())
		got := walk(t, src)
		if len(got.authors) != 0 || got.items[len(got.items)-1].Author != "" && got.items[0].Author != "" {
			t.Errorf("status %d: authors = %+v", status, got.authors)
		}
	}
}

func TestRESTRefusesWhatItCannotRead(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*site)
		limits func(*Limits)
	}{
		"no REST API":                   {func(s *site) { s.answers = map[string][]string{} }, nil},
		"types that are a list":         {func(s *site) { s.answers["/types"] = []string{`[]`} }, nil},
		"types that are not JSON":       {func(s *site) { s.answers["/types"] = []string{`<html>`} }, nil},
		"a listing that is not a list":  {func(s *site) { s.answers["/posts"] = []string{`{"a":1}`} }, nil},
		"an item that is not an object": {func(s *site) { s.answers["/posts"] = []string{`[1]`} }, nil},
		"a listing that answers 500":    {func(s *site) { s.status["/posts"] = 500 }, nil},
		"a page that is too large":      {func(s *site) { s.big = true }, func(l *Limits) { l.MaxPage = 900 }},
		"too many pages":                {func(s *site) { s.answers["/posts"] = []string{`[1]`, `[2]`, `[3]`} }, func(l *Limits) { l.MaxPages = 2 }},
		"users that answer 500":         {func(s *site) { s.status["/users"] = 500 }, nil},
	} {
		s := wordpress()
		tc.change(s)
		limits := DefaultLimits()
		if tc.limits != nil {
			tc.limits(&limits)
		}
		src, _ := NewREST("https://old.example.org", s, limits)
		if err := src.Walk(t.Context(), Visitor{Item: func(Item) error { return nil }}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Walk() = %v, want ErrInvalid", name, err)
		}
	}
}

type failing struct{}

func (failing) Do(context.Context, outbound.Request) (outbound.Response, error) {
	return outbound.Response{}, outbound.ErrBlocked
}

func TestRESTRefusesWhatTheGuardRefuses(t *testing.T) {
	src, _ := NewREST("https://old.example.org", failing{}, DefaultLimits())
	err := src.Walk(t.Context(), Visitor{})
	if !errors.Is(err, ErrInvalid) || !errors.Is(err, outbound.ErrBlocked) {
		t.Errorf("Walk() = %v", err)
	}
	for _, bad := range []string{"", "ftp://x.org", "not a url", "https://", "//x.org"} {
		if _, err := NewREST(bad, failing{}, DefaultLimits()); !errors.Is(err, ErrInvalid) {
			t.Errorf("NewREST(%q) = %v", bad, err)
		}
	}
}

func TestRESTWalkStopsOnTheVisitorsError(t *testing.T) {
	boom := errors.New("boom")
	walkFailsWith(t, boom, func() Source {
		src, _ := NewREST("https://old.example.org", wordpress(), DefaultLimits())
		return src
	})
	// Without a visitor for items, the listings are still read, and nothing is asked of the visitor.
	src, _ := NewREST("https://old.example.org", wordpress(), DefaultLimits())
	if err := src.Walk(t.Context(), Visitor{}); err != nil {
		t.Errorf("Walk(nothing) = %v", err)
	}
}
