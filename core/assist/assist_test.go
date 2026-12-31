package assist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/render/markdown"
	"github.com/rubrel/rubrel/core/validation"
)

// site stands for the services this package is built on.
type site struct {
	entry       content.Entry
	asset       media.Asset
	offered     []string
	asked       []ai.Material
	bases       []string
	suggestions []ai.Suggestion
	lines       []audit.Event
	broken      map[string]error
	shared      []string
	fields      []content.TermField
	terms       map[string][]content.Term
}

func (s *site) Entry(_ context.Context, collection, id string) (content.Entry, error) {
	if collection != s.entry.Collection || id != s.entry.ID {
		return content.Entry{}, content.ErrNotFound
	}
	return s.entry, s.broken["entry"]
}

func (s *site) UpdateEntryIf(_ context.Context, e content.Entry, expect content.Expect) (content.Entry, error) {
	if s.broken["save"] != nil {
		return e, s.broken["save"]
	}
	if expect.Revision != s.entry.Revision || e.Suggestion == "" {
		return e, content.ErrConflict
	}
	s.entry.Data = e.Data
	s.entry.Revision++
	return s.entry, nil
}

func (s *site) Locales(context.Context) (content.Locales, error) {
	return content.Locales{Default: "fr"}, s.broken["locales"]
}

func (s *site) TermFields(context.Context, content.Entry) ([]content.TermField, error) {
	return slices.Clone(s.fields), s.broken["fields"]
}

func (s *site) Terms(_ context.Context, classification, locale string) ([]content.Term, error) {
	if classification == "secret" {
		return nil, content.ErrForbidden
	}
	if locale != "de" {
		return nil, nil
	}
	return s.terms[classification], s.broken["terms"]
}

func (s *site) SharedFields(context.Context, content.Entry) ([]string, error) {
	return s.shared, s.broken["shared"]
}

func (s *site) Asset(_ context.Context, id string) (media.Asset, error) {
	if id != s.asset.ID {
		return media.Asset{}, media.ErrNotFound
	}
	return s.asset, nil
}

func (s *site) Describe(_ context.Context, _ string, d media.Description) (media.Asset, error) {
	s.asset.Alt = *d.Alt
	return s.asset, s.broken["save"]
}

func (s *site) Offered(context.Context) ([]string, error) { return s.offered, s.broken["offered"] }

func (s *site) Ask(_ context.Context, _ *auth.Principal, task, target string, m ai.Material, base json.RawMessage) (string, error) {
	s.asked, s.bases = append(s.asked, m), append(s.bases, task+" "+target+" "+string(base))
	return "job", s.broken["ask"]
}

func (s *site) About(context.Context, string) ([]ai.Job, []ai.Suggestion, error) {
	return []ai.Job{{Task: ai.EntrySummary, Status: ai.Failed, Reason: "The monthly limit is reached."}}, s.suggestions, s.broken["about"]
}

func (s *site) at(id string) *ai.Suggestion {
	for i := range s.suggestions {
		if s.suggestions[i].ID == id {
			return &s.suggestions[i]
		}
	}
	return nil
}

func (s *site) Suggestion(_ context.Context, id string) (ai.Suggestion, error) {
	if g := s.at(id); g != nil {
		return *g, nil
	}
	return ai.Suggestion{}, permission.ErrNotFound
}

func (s *site) Decide(_ context.Context, id, status string, e audit.Event) error {
	s.at(id).Status = status
	s.lines = append(s.lines, e)
	return s.broken["decide"]
}

type fixture struct {
	*testing.T
	*Service
	*site
}

const (
	page  = "entries/pages/1"
	photo = "assets/7"
)

func newFixture(t *testing.T) *fixture {
	t.Helper()
	s := &site{
		entry:   content.Entry{ID: "1", Collection: "pages", Locale: "de", Revision: 3, AuthorID: "ada", Data: json.RawMessage(`{"title":"Hallo","body":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Text"}]}]},"seo":{"title":"T","description":"Alt"}}`)},
		asset:   media.Asset{ID: "7", Filename: "cat.jpg", Width: 10, Height: 10, Alt: "Old", UploadedBy: "ada"},
		offered: []string{ai.ImageAlt, ai.EntrySummary, ai.EntryTitle, ai.EntryTerms, ai.EntryTranslation, ai.EntryProofreading}, broken: map[string]error{},
	}
	s.suggestions = []ai.Suggestion{
		{ID: "s1", Task: ai.EntrySummary, Target: page, Model: "m", Status: ai.Pending, By: "ada", Created: time.Unix(1, 0),
			Before: json.RawMessage(`{"summary":"Alt"}`), After: json.RawMessage(`{"summary":"Neu"}`)},
		{ID: "s2", Task: ai.ImageAlt, Target: photo, Status: ai.Pending, By: "ada", Before: json.RawMessage(`{"alt": "Old"}`), After: json.RawMessage(`{"alt":"A cat"}`)},
	}
	registry, err := blocks.Core()
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t, &Service{Tasks: s, Suggestions: s, Entries: s, Library: s, Markdown: markdown.Writer{Blocks: registry}}, s}
}

func grant(name string, scope permission.Scope) permission.Grant {
	p, err := capability.ParsePermission(name)
	if err != nil {
		panic(err)
	}
	return permission.Grant{Permission: p, Scope: scope}
}

func person(id string, scope permission.Scope, fields ...permission.FieldRule) context.Context {
	role := permission.Role{Handle: "editor", Grants: []permission.Grant{grant("entries:pages.update", scope), grant("assets.update", scope)}, FieldRules: fields}
	return auth.WithPrincipal(context.Background(), auth.UserPrincipal(id, permission.Compile(role)))
}

func (f *fixture) want(err, wanted error) {
	f.Helper()
	if !errors.Is(err, wanted) {
		f.Errorf("got %v, want %v", err, wanted)
	}
}

// Spec: F-IA-02, ADR 0099: a suggestion is asked for, seen next to what it replaces, and applied as a
// revision AI wrote.
func TestASuggestionIsAskedForAndApproved(t *testing.T) {
	f := newFixture(t)
	ada := person("ada", permission.All)
	f.want(f.Service.Ask(ada, page, ai.EntrySummary), nil)
	f.want(f.Service.Ask(ada, photo, ai.ImageAlt), nil)
	if len(f.asked) != 2 || string(f.asked[0].Data) != `{"language":"de","text":"Text","title":"Hallo"}` ||
		string(f.asked[1].Data) != `{"file":"cat.jpg","language":"fr"}` || f.asked[1].Image != "7" ||
		strings.Join(f.bases, "; ") != `entry.summary entries/pages/1 {"summary":"Alt"}; image.alt assets/7 {"alt":"Old"}` {
		t.Errorf("asked %s with %v", f.asked, f.bases)
	}
	o, err := f.Service.About(ada, page)
	if err != nil || strings.Join(o.Tasks, " ") != "entry.summary entry.title entry.proofreading" || len(o.Suggestions) != 2 || len(o.Jobs) != 1 {
		t.Errorf("overview = %+v, %v", o, err)
	}
	f.want(f.Approve(ada, "s1"), nil)
	marks := content.AIMarksOf(f.entry.Data)
	if got := content.SEOOf(f.entry.Data); got.Description != "Neu" || got.Title != "T" || len(marks) != 1 || marks[0].On != "seo.description" ||
		marks[0].Model != "m" || marks[0].Suggestion != "s1" || f.entry.Revision != 4 {
		t.Errorf("entry = %s", f.entry.Data)
	}
	if o, _ = f.Service.About(ada, page); len(o.Applied) != 1 || len(o.Suggestions) != 1 {
		t.Errorf("overview = %+v", o)
	}
	f.want(f.Approve(ada, "s1"), permission.ErrConflict)
	f.want(f.Approve(ada, "s2"), nil)
	if f.asset.Alt != "A cat" || len(f.lines) != 2 || f.lines[1].Action != "ai.suggestions.approved" || f.lines[1].Actor.ID != "ada" ||
		strings.Contains(string(f.lines[1].Detail), "cat") {
		t.Errorf("alt %q, lines %+v", f.asset.Alt, f.lines)
	}
}

func TestASuggestionThatIsNotApplied(t *testing.T) {
	f := newFixture(t)
	ada := person("ada", permission.All)
	f.want(f.Reject(ada, "s2"), nil)
	if f.asset.Alt != "Old" || f.suggestions[1].Status != ai.Rejected {
		t.Errorf("rejected: %+v", f.suggestions[1])
	}
	f.broken["save"] = content.ErrConflict
	f.want(f.Approve(ada, "s1"), content.ErrConflict)
	if f.suggestions[0].Status != ai.Pending {
		t.Error("a suggestion that could not be saved is decided")
	}
	f.entry.Data = json.RawMessage(`{"seo":{"description":"Someone else's"}}`)
	f.want(f.Approve(ada, "s1"), ErrStale)
	if f.suggestions[0].Status != ai.Stale {
		t.Error("it is still offered")
	}
	f.want(f.Approve(ada, "nope"), permission.ErrNotFound)
	f.want(f.Reject(ada, "nope"), permission.ErrNotFound)
}

// Spec: ADR 0013, ADR 0099: nobody asks, sees or approves beyond what they may do themselves.
func TestWhoMayAsk(t *testing.T) {
	f := newFixture(t)
	hidden := permission.FieldRule{Collection: "pages", Field: "secret", Access: permission.Hidden}
	for name, c := range map[string]struct {
		ctx  context.Context
		want error
	}{
		"nobody":                 {context.Background(), permission.ErrForbidden},
		"another author's entry": {person("bob", permission.Own), permission.ErrForbidden},
		"their own":              {person("ada", permission.Own), nil},
		"a locked field of SEO":  {person("bob", permission.All, permission.FieldRule{Collection: "pages", Field: "seo", Access: permission.ReadOnly}), permission.ErrInvalid},
		"a hidden field, asking": {person("bob", permission.All, hidden), nil},
	} {
		if err := f.Service.Ask(c.ctx, page, ai.EntrySummary); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// What Ada asked for may tell of the field Bob may not read.
	bob := person("bob", permission.All, hidden)
	if o, err := f.Service.About(bob, page); err != nil || len(o.Suggestions) != 0 {
		t.Errorf("Bob sees %+v, %v", o.Suggestions, err)
	}
	f.want(f.Approve(bob, "s1"), permission.ErrNotFound)
	f.want(f.Approve(person("ada", permission.All, permission.FieldRule{Collection: "pages", Field: "seo", Access: permission.ReadOnly}), "s1"), permission.ErrForbidden)
	f.want(f.Approve(person("bob", permission.Own), "s2"), permission.ErrForbidden)

	ada := person("ada", permission.All)
	for _, target := range []string{"", "assets", "users/1", "entries/pages", "a/b/c/d"} {
		f.want(f.Service.Ask(ada, target, ai.EntrySummary), permission.ErrNotFound)
	}
	f.want(f.Service.Ask(ada, "assets/8", ai.ImageAlt), media.ErrNotFound)
	f.want(f.Service.Ask(ada, "entries/pages/8", ai.EntrySummary), content.ErrNotFound)
	f.want(f.Service.Ask(ada, page, ai.ImageAlt), permission.ErrInvalid)
	f.asset.Width = 0
	f.want(f.Service.Ask(ada, photo, ai.ImageAlt), permission.ErrInvalid)
	f.Library = nil
	f.want(f.Service.Ask(ada, photo, ai.ImageAlt), permission.ErrNotFound)
}

func TestWhenAServiceIsDown(t *testing.T) {
	down := errors.New("down")
	ada := person("ada", permission.All)
	ask := func(target, task string) func(*fixture) error {
		return func(f *fixture) error { return f.Service.Ask(ada, target, task) }
	}
	about := func(f *fixture) error { _, err := f.Service.About(ada, page); return err }
	for part, do := range map[string]func(*fixture) error{
		"entry": about, "offered": about, "about": about, "shared": about, "fields": about, "locales": ask(photo, ai.ImageAlt),
		"ask": ask(photo, ai.ImageAlt), "save": func(f *fixture) error { return f.Approve(ada, "s2") },
		"decide": func(f *fixture) error { return f.Reject(ada, "s2") },
	} {
		f := newFixture(t)
		f.broken[part] = down
		if err := do(f); !errors.Is(err, down) {
			t.Errorf("%s: %v", part, err)
		}
	}
	f := newFixture(t)
	f.entry.Data = json.RawMessage(`{"title":"A","body":{"type":"doc","content":[{"type":"paragraph","content":3},{"type":"paragraph","content":[{"type":"text","text":3},{"type":"text"}]}]}}`)
	if o, err := f.Service.About(ada, page); err != nil || len(o.Tasks) != 3 {
		t.Errorf("odd nodes: %v, %v", o.Tasks, err)
	}
	f.entry.Data = json.RawMessage(`{"title":"Only a title","seo":{"description":"Alt"}}`)
	f.want(f.Service.Ask(ada, page, ai.EntrySummary), permission.ErrInvalid)
	for i := range f.suggestions {
		f.suggestions[i].After = json.RawMessage(`[]`)
		if f.Approve(ada, f.suggestions[i].ID) == nil {
			t.Error("an answer of another form was applied")
		}
	}
	f.entry.Data = json.RawMessage(`[]`)
	if f.Approve(ada, "s1") == nil {
		t.Error("data that is no object was changed")
	}
}

func (f *fixture) do(route, query, id, body string) (string, error) {
	f.Helper()
	method, path, _ := strings.Cut(route, " ")
	req := httptest.NewRequestWithContext(person("ada", permission.All), method, path+query, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", id)
	out, err := Routes(f.Service).SignedIn[route](req, auth.Session{})
	raw, _ := json.Marshal(out)
	return string(raw), err
}

func TestTheRoutes(t *testing.T) {
	f := newFixture(t)
	const assist, one = "/api/v1/admin/ai/assist", "/api/v1/admin/ai/suggestions/{id}"
	out, err := f.do("GET "+assist, "?target="+page, "", "")
	for _, want := range []string{`"tasks":["entry.summary","entry.title","entry.proofreading"]`, `"reason":"The monthly limit is reached."`, `"before":{"summary":"Alt"},"after":{"summary":"Neu"}`, `"applied":[]`} {
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%s is not in %s, %v", want, out, err)
		}
	}
	if out, err = f.do("POST "+assist, "", "", `{"target":"assets/7","task":"image.alt"}`); err != nil || out != "null" {
		t.Errorf("ask = %s, %v", out, err)
	}
	if _, err = f.do("POST "+assist, "", "", `{"surprise":1}`); err == nil {
		t.Error("an unknown field was taken")
	}
	if _, err = f.do("POST "+one+"/approval", "", "s1", ""); err != nil {
		t.Error(err)
	}
	if _, err = f.do("DELETE "+one, "", "s2", ""); err != nil {
		t.Error(err)
	}
	_, err = f.do("GET "+assist, "?target=assets/9", "", "")
	f.want(err, permission.ErrNotFound)
	for given, code := range map[error]string{
		ErrStale: problem.Conflict, content.ErrConflict: problem.Conflict, media.ErrInvalid: problem.ValidationFailed, ai.ErrBudget: problem.Conflict,
	} {
		var said *problem.Problem
		if !errors.As(told(given), &said) || said.Code != code {
			t.Errorf("%v is told as %v", given, told(given))
		}
	}
	f.want(told(media.ErrForbidden), permission.ErrForbidden)
	// What the model of the collection refuses is told field by field.
	refused := fmt.Errorf("%w: %w", content.ErrInvalid, &validation.Error{Fields: []validation.FieldError{{Path: "/title", Code: "maxLength", Message: "too long"}}})
	var said *problem.Problem
	if !errors.As(told(refused), &said) || said.Status != http.StatusUnprocessableEntity || len(said.Errors) != 1 || said.Errors[0].Pointer != "/data/title" {
		t.Errorf("a refused text is told as %+v", said)
	}
}
