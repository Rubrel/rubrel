package render_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// Spec: F-RECH-03, ADR-0093, ADR-0012: a page shows the published entries related to its own, and is
// renewed when one of them changes.

// relatedSite is a termSite whose posts show related entries.
func relatedSite(t *testing.T) *termSite {
	t.Helper()
	s := newTermSite(t)
	posts, err := s.service.Collection(t.Context(), "posts")
	if err == nil {
		posts.Related = true
		_, err = s.service.UpdateCollection(t.Context(), posts)
	}
	if err != nil {
		t.Fatal(err)
	}
	s.site.Engine = render.EngineFunc(func(_ context.Context, v render.View) (render.Page, error) {
		var items []string
		for _, i := range v.Related {
			items = append(items, i.Title+"="+i.URL)
		}
		return render.Page{Body: []byte("<p>[" + strings.Join(items, " ") + "]</p>")}, nil
	})
	s.site.Markdown = &markdown.Writer{}
	return s
}

// draft creates an entry without publishing it.
func (s *termSite) draft(t *testing.T, handle, slug, data string) content.Entry {
	t.Helper()
	e, err := s.service.CreateEntry(t.Context(), content.Entry{Collection: handle, Slug: slug, Data: json.RawMessage(data)})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func (s *termSite) shows(t *testing.T, what, want string) {
	t.Helper()
	if got := pageBody(s.site, "/blog/start"); !strings.Contains(got, "["+want+"]") {
		t.Errorf("%s: %s, want [%s]", what, got, want)
	}
}

func TestAPageFollowsItsRelatedEntries(t *testing.T) {
	s := relatedSite(t)
	ctx := t.Context()
	must := func(_ content.Entry, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pin := s.draft(t, "topics", "pin", `{"title": "Pin"}`)
	note := s.create("notes", "note", `{"title": "Note"}`) // no page: never shown
	s.create("posts", "start", fmt.Sprintf(`{"title": "Start", "topic": %q, "_related": {"pinned": [%q, %q]}}`, s.sport, note, pin.ID))
	s.shows(t, "alone", "")
	close1 := s.create("posts", "close", fmt.Sprintf(`{"title": "Close", "topic": %q, "seo": {"description": "Why"}}`, s.sport))
	s.shows(t, "a new entry shares the term", "Close=/blog/close")
	must(s.service.Publish(ctx, "topics", pin.ID, content.Transition{}))
	s.shows(t, "a pin goes online", "Pin=/topics/pin Close=/blog/close")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/blog/start", nil)
	req.Header.Set("Accept", "text/markdown")
	s.site.ServeHTTP(rec, req)
	if got := rec.Body.String(); !strings.HasSuffix(got, "\n## Related\n\n- [Pin](/topics/pin)\n- [Close](/blog/close): Why\n") {
		t.Errorf("Markdown = %q", got)
	}

	must(s.service.Unpublish(ctx, "topics", pin.ID, content.Transition{}))
	s.shows(t, "a pin goes offline", "Close=/blog/close")
	if err := s.service.DeleteEntry(ctx, "topics", s.sport, content.Confirmed()); err != nil {
		t.Fatal(err)
	}
	s.shows(t, "the term is deleted", "")
	must(s.service.UpdateEntry(ctx, content.Entry{Collection: "posts", ID: close1, Data: json.RawMessage(`{"title": "Closer"}`)}))
	posts, err := s.service.Collection(ctx, "posts")
	if err != nil {
		t.Fatal(err)
	}
	posts.Related = false
	if _, err := s.service.UpdateCollection(ctx, posts); err != nil {
		t.Fatal(err)
	}
	s.shows(t, "turned off", "")
}

func TestAPageShowsAFewRelatedEntries(t *testing.T) {
	s := relatedSite(t)
	for i := range 8 {
		s.create("posts", fmt.Sprintf("p%d", i), fmt.Sprintf(`{"title": "P", "topic": %q}`, s.sport))
	}
	s.create("posts", "start", fmt.Sprintf(`{"title": "Start", "topic": %q}`, s.sport))
	if got := pageBody(s.site, "/blog/start"); strings.Count(got, "P=/blog/") != 6 {
		t.Errorf("page = %s, want six related entries", got)
	}
}

// The preview of a draft applies its choices to what is online: other drafts stay out of it.
func TestThePreviewShowsPublishedRelatedEntries(t *testing.T) {
	s := relatedSite(t)
	online := s.create("posts", "online", `{"title": "Online"}`)
	offline := s.draft(t, "posts", "offline", `{"title": "Offline"}`)
	start := s.draft(t, "posts", "start", fmt.Sprintf(`{"title": "Start", "_related": {"pinned": [%q, %q]}}`, offline.ID, online))
	built, err := s.site.Builder.ForEntry(t.Context(), start, "")
	if err != nil || len(built.View.Related) != 1 || built.View.Related[0].URL != "/blog/online" {
		t.Errorf("ForEntry() = %+v, %v", built.View.Related, err)
	}
}

// brokenRelated is a Content whose related entries, or whose collections once they are known, fail.
type brokenRelated struct {
	*content.Service
	list  content.RelatedList
	err   error
	after int
}

func (b *brokenRelated) PublishedRelated(context.Context, content.Entry, int) (content.RelatedList, error) {
	return b.list, b.err
}

func (b *brokenRelated) Collections(ctx context.Context) ([]content.Collection, error) {
	if b.after--; b.after < 0 {
		return nil, errors.New("down")
	}
	return b.Service.Collections(ctx)
}

func TestRelatedEntriesThatFailFailThePage(t *testing.T) {
	s := relatedSite(t)
	start := s.draft(t, "posts", "start", `{"title": "Start"}`)
	one := content.RelatedList{Entries: []content.RelatedEntry{{Entry: start}}}
	for name, reader := range map[string]*brokenRelated{
		"ranking":     {Service: s.service, err: errors.New("down"), after: 9},
		"collections": {Service: s.service, list: one, after: 1},
	} {
		s.site.Builder.Content = reader
		if _, err := s.site.Builder.ForEntry(t.Context(), start, ""); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
