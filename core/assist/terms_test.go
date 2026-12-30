package assist

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-IA-02, ADR-0099: the terms of the site are proposed, and those approved join the ones the entry has.
func TestTermsAreAddedToAnEntry(t *testing.T) {
	ada := person("ada", permission.All)
	classified := func(t *testing.T) *fixture {
		f := newFixture(t)
		f.entry.Data = json.RawMessage(`{"title":"A","tags":["t1"],"body":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Text"}]}]}}`)
		f.fields = []content.TermField{
			{Key: "tags", Multiple: true, To: []string{"tags", "secret"}, Terms: []string{"t1"}},
			{Key: "section", To: []string{"sections"}},
			{Key: "full", To: []string{"tags"}, Terms: []string{"t9"}},
		}
		f.terms = map[string][]content.Term{"tags": {{ID: "t1", Name: "One"}, {ID: "t2", Name: "Two"}}, "sections": {{ID: "s1", Name: "News"}, {ID: "s2", Name: "Sport"}}}
		return f
	}
	f := classified(t)
	f.want(f.Service.Ask(ada, page, ai.EntryTerms), nil)
	if data := string(f.asked[0].Data); !strings.Contains(data, `"groups":[{"only_one":false,"terms":[{"id":"t2","name":"Two"}]},{"only_one":true,"terms":[{"id":"s1","name":"News"},{"id":"s2","name":"Sport"}]}]`) ||
		f.bases[0] != `entry.terms entries/pages/1 {"terms":["t1","t9"]}` {
		t.Errorf("asked %s for %v", data, f.bases)
	}
	approve := func(f *fixture, terms string) error {
		f.suggestions = []ai.Suggestion{{ID: "s", Task: ai.EntryTerms, Target: page, Status: ai.Pending, By: "ada",
			Before: json.RawMessage(`{"terms":["t1","t9"]}`), After: json.RawMessage(`{"terms":` + terms + `}`)}}
		return f.Approve(ada, "s")
	}
	f.want(approve(f, `[{"id":"t2","name":"Two"},{"id":"s1","name":"News"}]`), nil)
	if got := string(f.entry.Data); !strings.Contains(got, `"tags":["t1","t2"]`) || !strings.Contains(got, `"section":"s1"`) || len(content.AIMarksOf(f.entry.Data)) != 0 {
		t.Errorf("entry = %s", got)
	}
	// Two terms for a place that takes one, and one that is gone.
	f.want(approve(classified(t), `[{"id":"s1","name":"News"},{"id":"s2","name":"Sport"}]`), permission.ErrInvalid)
	f.want(approve(classified(t), `[{"id":"gone","name":"Gone"}]`), permission.ErrInvalid)

	f = classified(t)
	down := errors.New("down")
	f.broken["terms"] = down
	f.want(f.Service.Ask(ada, page, ai.EntryTerms), down)
	f.want(approve(f, `[{"id":"t2","name":"Two"}]`), down)
	f = classified(t)
	f.terms = nil
	f.want(f.Service.Ask(ada, page, ai.EntryTerms), permission.ErrInvalid)
	locked := permission.FieldRule{Collection: "pages", Field: "tags", Access: permission.ReadOnly}
	f.fields = f.fields[:1]
	f.want(f.Service.Ask(person("ada", permission.All, locked), page, ai.EntryTerms), permission.ErrInvalid)
}
