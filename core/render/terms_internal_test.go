package render

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-CONT-06, ADR-0082: the term page fails closed and degrades to an entry page.

type termSource struct {
	*fakeContent
	fields []content.ReferenceField
	err    error
}

func (s termSource) ReferenceFields(context.Context, string) ([]content.ReferenceField, error) {
	return s.fields, s.err
}

func termsContent(fields ...content.ReferenceField) termSource {
	return termSource{fakeContent: &fakeContent{
		collections: []content.Collection{{Handle: "topics", Name: "Topics", URLPattern: "/topics/{slug}", Classification: true}},
		entries: []content.Entry{{ID: "t1", Collection: "topics", Slug: "news", Locale: "en", Status: content.Published,
			Data: json.RawMessage(`{"title": "News"}`)}},
	}, fields: fields}
}

func TestATermPageNeedsASourceOfFields(t *testing.T) {
	manifest := demoManifest(t)
	// A content reader that cannot tell which fields attach terms shows the term as any entry.
	b := &Builder{Content: termsContent().fakeContent, Manifest: manifest}
	built, err := b.Build(t.Context(), Request{Path: "/topics/news", Mode: Public})
	if err != nil || built.View.Entry == nil || built.View.List != nil {
		t.Fatalf("Build() = %+v, %v", built.View, err)
	}
	// A classification nothing points to has an empty list, not a missing one.
	b = &Builder{Content: termsContent(), Manifest: manifest}
	if built, err = b.Build(t.Context(), Request{Path: "/topics/news", Mode: Public}); err != nil || built.View.List == nil || len(built.View.List.Items) != 0 {
		t.Fatalf("Build() = %+v, %v", built.View.List, err)
	}
	broken := errors.New("database down")
	c := termsContent()
	c.err = broken
	b = &Builder{Content: c, Manifest: manifest}
	if _, err = b.Build(t.Context(), Request{Path: "/topics/news", Mode: Public}); !errors.Is(err, broken) {
		t.Errorf("Build() with no fields = %v, want the failure", err)
	}
	// A failure reading the entries is not hidden either.
	entries := termsContent(content.ReferenceField{Collection: "topics", Key: "parent"})
	entries.collections[0].URLPattern = "/topics/{slug}"
	b = &Builder{Content: failingEntries{entries}, Manifest: manifest}
	if _, err = b.Build(t.Context(), Request{Path: "/topics/news", Mode: Public}); err == nil {
		t.Error("Build() with a failing tree read = nil")
	}
	// Nor is a failure reading the entries that carry the term.
	tagged := termsContent(content.ReferenceField{Collection: "posts", Key: "topic"})
	tagged.collections = append(tagged.collections, content.Collection{Handle: "posts", Name: "Posts", URLPattern: "/blog/{slug}"})
	b = &Builder{Content: failingListing{tagged}, Manifest: manifest}
	if _, err = b.Build(t.Context(), Request{Path: "/topics/news", Mode: Public}); err == nil {
		t.Error("Build() with a failing read of the tagged entries = nil")
	}
}

// failingEntries reads the term itself and fails on everything else.
type failingEntries struct{ termSource }

func (f failingEntries) Entries(ctx context.Context, collection string, p content.QueryParams) (content.Page, error) {
	if p.Fields != "" {
		return content.Page{}, errors.New("database down")
	}
	return f.termSource.Entries(ctx, collection, p)
}

// failingListing reads the term itself and fails on the entries that carry it.
type failingListing struct{ termSource }

func (f failingListing) Entries(ctx context.Context, collection string, p content.QueryParams) (content.Page, error) {
	if collection == "posts" {
		return content.Page{}, errors.New("database down")
	}
	return f.termSource.Entries(ctx, collection, p)
}

func TestTheFilterOfATermAndItsFamily(t *testing.T) {
	one := termFilter(content.ReferenceField{Key: "topic"}, []string{"a", "b"})
	if raw, _ := json.Marshal(one); string(raw) != `{"topic":{"in":["a","b"]}}` {
		t.Errorf("single = %s", raw)
	}
	many := termFilter(content.ReferenceField{Key: "tags", Multiple: true}, []string{"a", "b"})
	if raw, _ := json.Marshal(many); string(raw) != `{"or":[{"tags":{"contains":"a"}},{"tags":{"contains":"b"}}]}` {
		t.Errorf("multiple = %s", raw)
	}
}
