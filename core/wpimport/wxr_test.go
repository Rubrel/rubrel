package wpimport

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// Spec: F-IMP-01, ADR-0084: a WXR export is read as a stream: authors, terms and items, with the facts
// of each, and nothing the file says can make the server read anything else.

func fixture(t testing.TB) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/export.xml")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type everything struct {
	authors []Author
	terms   []Term
	items   []Item
}

func walk(t testing.TB, s Source) everything {
	t.Helper()
	var got everything
	err := s.Walk(t.Context(), Visitor{
		Author: func(a Author) error { got.authors = append(got.authors, a); return nil },
		Term:   func(x Term) error { got.terms = append(got.terms, x); return nil },
		Item:   func(i Item) error { got.items = append(got.items, i); return nil },
	})
	if err != nil {
		t.Fatalf("Walk() = %v", err)
	}
	return got
}

func TestReadsAnExport(t *testing.T) {
	src := NewWXRBytes(fixture(t), DefaultLimits())
	if src.Site() != "old.example.org" {
		t.Errorf("Site() = %q", src.Site())
	}
	got := walk(t, src)
	if len(got.authors) != 2 || got.authors[0] != (Author{ID: "1", Login: "editor", Name: "Edith Editor", Email: "editor@old.example.org"}) {
		t.Errorf("authors = %+v", got.authors)
	}
	wantTerms := []Term{
		{ID: "3", Taxonomy: "category", Slug: "news", Name: "News"},
		{ID: "4", Taxonomy: "category", Slug: "local", Name: "Local news", Parent: "news"},
		{ID: "5", Taxonomy: "post_tag", Slug: "garden", Name: "Garden"},
		{ID: "6", Taxonomy: "genre", Slug: "jazz", Name: "Jazz"},
	}
	if len(got.terms) != len(wantTerms) {
		t.Fatalf("terms = %+v", got.terms)
	}
	if !slices.Equal(got.terms, wantTerms) {
		t.Errorf("terms = %+v, want %+v", got.terms, wantTerms)
	}
	checkExportPost(t, got.items[0])
	checkExportItems(t, got.items)
}

func checkExportPost(t *testing.T, post Item) {
	t.Helper()
	if post.ID != "10" || post.Type != "post" || post.Status != "publish" || post.Slug != "hello-garden" || post.Author != "editor" ||
		post.Featured != "101" || post.SEOTitle != "Hello, garden: spring planting" || post.SEODescription != "What to plant in spring." ||
		!post.Date.Equal(time.Date(2024, 3, 4, 10, 0, 0, 0, time.UTC)) || !post.Modified.Equal(time.Date(2024, 3, 5, 8, 0, 0, 0, time.UTC)) ||
		post.Link != "https://old.example.org/2024/03/hello-garden/" || post.Parent != "" || post.Protected {
		t.Errorf("post = %+v", post)
	}
	if len(post.Terms) != 3 || post.Terms[0] != (TermRef{Taxonomy: "category", Slug: "local", Name: "Local news"}) {
		t.Errorf("terms of the post = %+v", post.Terms)
	}
	// The ACF fields are those that have a "_name" reference; the plugin's own field and WordPress's are not.
	if len(post.Fields) != 4 || post.Fields["rating"] != "4" || post.Fields["subtitle"] != "A short subtitle" || post.Fields["orphan"] != nil || post.Fields["_edit_lock"] != nil {
		t.Errorf("fields = %v", post.Fields)
	}
	if !strings.Contains(post.Content, "wp:acme/slider") || post.Excerpt != "Spring is <b>here</b>." {
		t.Errorf("content or excerpt lost: %q", post.Excerpt)
	}
}

func checkExportItems(t *testing.T, items []Item) {
	t.Helper()
	byID := map[string]Item{}
	for _, it := range items {
		byID[it.ID] = it
	}
	if it := byID["21"]; it.Parent != "20" || it.Type != "page" {
		t.Errorf("child page = %+v", it)
	}
	if !byID["22"].Protected {
		t.Error("a password protected page is not marked")
	}
	if it := byID["101"]; it.Type != "attachment" || it.URL != "https://old.example.org/wp-content/uploads/2024/03/garden.jpg" || it.Alt != "Rows of young plants" {
		t.Errorf("attachment = %+v", it)
	}
	if byID["11"].Slug != "caf%c3%a9-society" {
		t.Errorf("slug = %q", byID["11"].Slug)
	}
}

func TestRefusesWhatIsNotAnExport(t *testing.T) {
	limits := DefaultLimits()
	deep := strings.Repeat("<a>", 40) + strings.Repeat("</a>", 40)
	cases := map[string]struct {
		xml    string
		limits func(*Limits)
	}{
		"a document type declaration":     {`<?xml version="1.0"?><!DOCTYPE rss [<!ENTITY x "boom">]><rss><channel></channel></rss>`, nil},
		"a document type in the channel":  {`<rss><channel><!DOCTYPE x><title>a</title></channel></rss>`, nil},
		"another XML document":            {`<html><body/></html>`, nil},
		"no document at all":              {``, nil},
		"not XML":                         {`this is not xml at all`, nil},
		"a cut file":                      {`<rss><channel><item><title>x`, nil},
		"a mismatched tag":                {`<rss><channel><item></title></item></channel></rss>`, nil},
		"elements nested too deeply":      {`<rss><channel><item>` + deep + `</item></channel></rss>`, nil},
		"an item with too much text":      {`<rss><channel><item><title>` + strings.Repeat("x", 5000) + `</title></item></channel></rss>`, func(l *Limits) { l.MaxItemBytes = 1000 }},
		"an attribute that is too large":  {`<rss><channel><item><category domain="` + strings.Repeat("x", 5000) + `"/></item></channel></rss>`, func(l *Limits) { l.MaxItemBytes = 1000 }},
		"a file over the limit":           {`<rss><channel><title>` + strings.Repeat("x", 500) + `</title></channel></rss>`, func(l *Limits) { l.MaxFile = 100 }},
		"more items than a run may read":  {`<rss><channel><item/><item/><item/></channel></rss>`, func(l *Limits) { l.MaxItems = 2 }},
		"a head too large to be a header": {`<rss><channel><title>` + strings.Repeat("x", maxSmallTxt+1) + `</title></channel></rss>`, nil},
	}
	for name, tc := range cases {
		l := limits
		if tc.limits != nil {
			tc.limits(&l)
		}
		err := NewWXRBytes([]byte(tc.xml), l).Walk(t.Context(), Visitor{Item: func(Item) error { return nil }})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Walk() = %v, want ErrInvalid", name, err)
		}
	}
}

// A file that defines an entity is refused whole, and the entity is never expanded.
func TestNoEntityIsExpanded(t *testing.T) {
	bomb := `<?xml version="1.0"?><!DOCTYPE lolz [<!ENTITY lol "lol"><!ENTITY lol2 "&lol;&lol;&lol;&lol;">]><rss><channel><item><title>&lol2;</title></item></channel></rss>`
	err := NewWXRBytes([]byte(bomb), DefaultLimits()).Walk(t.Context(), Visitor{Item: func(Item) error { t.Error("an item was read"); return nil }})
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("Walk() = %v", err)
	}
	// Without a declaration, an undefined entity is an error and not text.
	err = NewWXRBytes([]byte(`<rss><channel><item><title>&xxe;</title></item></channel></rss>`), DefaultLimits()).Walk(t.Context(), Visitor{})
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("an undefined entity: Walk() = %v", err)
	}
}

func TestWalkStopsOnAnError(t *testing.T) {
	boom := errors.New("boom")
	src := NewWXRBytes(fixture(t), DefaultLimits())
	walkFailsWith(t, boom, func() Source { return src })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := src.Walk(ctx, Visitor{}); !errors.Is(err, context.Canceled) {
		t.Errorf("Walk(canceled) = %v", err)
	}
	if err := NewWXR(func() (io.ReadCloser, error) { return nil, boom }, DefaultLimits()).Walk(t.Context(), Visitor{}); !errors.Is(err, boom) {
		t.Errorf("Walk(unreadable) = %v", err)
	}
}

func TestSiteFallsBackToTheChannelLink(t *testing.T) {
	src := NewWXRBytes([]byte(`<rss><channel><link>https://Other.Example.org:8443/blog</link><item/></channel></rss>`), DefaultLimits())
	if got := src.Site(); got != "other.example.org" {
		t.Errorf("Site() = %q", got)
	}
	if got := NewWXRBytes([]byte(`<rss><channel/></rss>`), DefaultLimits()).Site(); got != "" {
		t.Errorf("Site() = %q, want none", got)
	}
}

func TestTimesAreReadInTheLayoutsOfWordPress(t *testing.T) {
	want := time.Date(2024, 3, 4, 10, 0, 0, 0, time.UTC)
	for _, s := range []string{"2024-03-04 10:00:00", "Mon, 04 Mar 2024 10:00:00 +0000", "Mon, 04 Mar 2024 10:00:00 UTC"} {
		if got := firstTime("nonsense", "0000-00-00 00:00:00", s); !got.Equal(want) {
			t.Errorf("firstTime(%q) = %v", s, got)
		}
	}
	if got := firstTime("", "x"); !got.IsZero() {
		t.Errorf("firstTime(nothing) = %v", got)
	}
}

// FuzzWXR: whatever the bytes, reading ends, with an error or without, and never panics.
func FuzzWXR(f *testing.F) {
	f.Add(fixture(f))
	f.Add([]byte(`<rss><channel><item><title>a</title><wp:post_id xmlns:wp="x">1</wp:post_id></item></channel></rss>`))
	f.Add([]byte(`<!DOCTYPE x [<!ENTITY a "b">]><rss/>`))
	f.Add([]byte(`<rss><channel><wp:author xmlns:wp="w"><wp:author_login>x</wp:author_login></wp:author></channel></rss>`))
	f.Add([]byte("\xef\xbb\xbf<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><rss/>"))
	limits := Limits{MaxFile: 1 << 20, MaxItems: 50, MaxItemBytes: 1 << 16}
	f.Fuzz(func(t *testing.T, b []byte) {
		_ = NewWXRBytes(b, limits).Walk(t.Context(), Visitor{
			Author: func(Author) error { return nil },
			Term:   func(Term) error { return nil },
			Item:   func(it Item) error { _ = (&Converter{}).Convert(it.Content); return nil },
		})
		_ = NewWXRBytes(b, limits).Site()
	})
}

// walkFailsWith checks that a source stops with the error of any of the visitors that fails.
func walkFailsWith(t *testing.T, boom error, source func() Source) {
	t.Helper()
	for name, v := range map[string]Visitor{
		"author": {Author: func(Author) error { return boom }},
		"term":   {Term: func(Term) error { return boom }},
		"item":   {Item: func(Item) error { return boom }},
	} {
		if err := source().Walk(t.Context(), v); !errors.Is(err, boom) {
			t.Errorf("%s: Walk() = %v", name, err)
		}
	}
}
