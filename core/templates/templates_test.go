package templates

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

type memory struct {
	saved []Template
	start string
	lines []string
	lost  error
}

func (m *memory) Templates(_ context.Context, collection string) ([]Template, error) {
	if collection != "articles" {
		return nil, permission.ErrNotFound
	}
	return m.saved, nil
}

func (m *memory) Save(_ context.Context, _, _ string, t Template, e audit.Event) (Template, error) {
	for _, s := range m.saved {
		if strings.EqualFold(s.Name, t.Name) {
			return Template{}, permission.ErrConflict
		}
	}
	t.ID = "saved-" + t.Name
	m.saved = append(m.saved, t)
	m.lines = append(m.lines, e.Action)
	return t, nil
}

func (m *memory) Delete(_ context.Context, id string, e audit.Event) error {
	for i, s := range m.saved {
		if s.ID == id {
			m.saved = append(m.saved[:i], m.saved[i+1:]...)
			m.lines = append(m.lines, e.Action)
			return nil
		}
	}
	return permission.ErrNotFound
}

func (m *memory) Start(context.Context, string) (string, error) { return m.start, m.lost }

func (m *memory) SetStart(_ context.Context, _, template string, e audit.Event) error {
	m.start = template
	m.lines = append(m.lines, e.Action)
	return nil
}

func (m *memory) Record(_ context.Context, e audit.Event) error {
	m.lines = append(m.lines, e.Action+":refused")
	return m.lost
}

func session(t *testing.T, grants ...string) auth.Session {
	t.Helper()
	var all []permission.Grant
	for _, g := range grants {
		p, err := capability.ParsePermission(g)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, permission.Grant{Permission: p, Scope: permission.All})
	}
	return auth.Session{Principal: auth.UserPrincipal("user-1", permission.Compile(permission.Role{Handle: "test", Grants: all}))}
}

func newService() (*Service, *memory) {
	m := &memory{}
	return &Service{Store: m, Entry: func(_ context.Context, collection, id string) (json.RawMessage, error) {
		if id != "entry-1" {
			return nil, permission.ErrNotFound
		}
		return json.RawMessage(`{"title":"Hello","body":{"type":"doc","content":[]}}`), nil
	}}, m
}

// F-EDIT-02: three templates ship, and each is a block document of known blocks with ids.
func TestTheShippedTemplates(t *testing.T) {
	all, err := Shipped()
	if err != nil || len(all) != 3 || all[0].Name != "Article" || all[1].Name != "FAQ" || all[2].Name != "Landing page" {
		t.Fatalf("Shipped() = %+v, %v", all, err)
	}
	for _, tpl := range all {
		var data map[string]json.RawMessage
		if err := json.Unmarshal(tpl.Data, &data); err != nil || data[Document] == nil || !tpl.Shipped || tpl.ID == "" {
			t.Errorf("%s: data %s, %v", tpl.Name, tpl.Data, err)
		}
		if !strings.Contains(string(data[Document]), `"id":`) {
			t.Errorf("%s: its blocks have no identifier", tpl.Name)
		}
	}
	// The landing page locks a band, so that the lock can be tried on a real template.
	if !strings.Contains(string(all[2].Data), `"locked": true`) {
		t.Error("the landing page locks nothing")
	}
}

func TestAPersonWhoMayCreateEntriesListsTheTemplatesOfTheCollection(t *testing.T) {
	s, m := newService()
	m.saved = []Template{{ID: "x", Name: "Mine"}}
	author := session(t, "entries:articles.create")
	all, err := s.List(t.Context(), author, "articles")
	if err != nil || len(all) != 4 || all[3].Name != "Mine" {
		t.Fatalf("List = %+v, %v", all, err)
	}
	if _, err := s.List(t.Context(), session(t, "entries:articles.read"), "articles"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("List without create = %v; want not found", err)
	}
	if _, err := s.List(t.Context(), session(t, "entries:pages.create"), "pages"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("List of an unknown collection = %v", err)
	}
	var lone Service
	lone.Store = &memory{}
	if _, err := lone.List(t.Context(), session(t, "entries:nothing.create"), "nothing"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("unknown collection: %v", err)
	}
}

// ADR 0080: saving and deleting a template need templates.manage; a refusal is in the log.
func TestSavingATemplateNeedsThePermissionAndIsLogged(t *testing.T) {
	s, m := newService()
	ctx := t.Context()
	editor := session(t, "entries:articles.update", "entries:articles.create")
	if _, err := s.SaveEntry(ctx, editor, "articles", "entry-1", "Mine", ""); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("an editor saved a template: %v", err)
	}
	if err := s.Delete(ctx, editor, "x"); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("an editor deleted a template: %v", err)
	}
	if strings.Join(m.lines, ",") != "templates.save:refused,templates.delete:refused" {
		t.Fatalf("log = %v", m.lines)
	}
	admin := session(t, "templates.manage")
	saved, err := s.SaveEntry(ctx, admin, "articles", "entry-1", "  Mine  ", "My start")
	if err != nil || saved.Name != "Mine" || !strings.Contains(string(saved.Data), `"Hello"`) {
		t.Fatalf("SaveEntry = %+v, %v", saved, err)
	}
	if _, err := s.SaveEntry(ctx, admin, "articles", "entry-1", "mine", ""); !errors.Is(err, permission.ErrConflict) {
		t.Errorf("a second template of the same name = %v", err)
	}
	if err := s.Delete(ctx, admin, saved.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, admin, saved.ID); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("deleting twice = %v", err)
	}
	if got := m.lines[len(m.lines)-2:]; got[0] != "templates.save" || got[1] != "templates.delete" {
		t.Errorf("log = %v", m.lines)
	}
}

// F-EDIT-02, ADR 0080: a collection may start its new entries from a template; choosing it takes the permission.
func TestACollectionStartsFromATemplate(t *testing.T) {
	s, m := newService()
	ctx := t.Context()
	m.saved = []Template{{ID: "x", Name: "Mine"}}
	admin := session(t, "templates.manage")
	usable, _ := s.List(ctx, session(t, "entries:articles.create"), "articles")
	for _, id := range []string{"faq", "x", ""} {
		if err := s.SetStart(ctx, admin, "articles", id); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Start(ctx, "articles", usable); err != nil || got != id {
			t.Errorf("Start() = %q, %v; want %q", got, err, id)
		}
	}
	if err := s.SetStart(ctx, admin, "articles", "nope"); !errors.Is(err, permission.ErrInvalid) {
		t.Errorf("an unknown template = %v", err)
	}
	if err := s.SetStart(ctx, admin, "pages", "faq"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("an unknown collection = %v", err)
	}
	if err := s.SetStart(ctx, session(t, "entries:articles.create"), "articles", "x"); !errors.Is(err, permission.ErrForbidden) || m.start != "" {
		t.Errorf("an author chose the template: %v", err)
	}
	if got := strings.Join(m.lines, ","); got != "templates.start,templates.start,templates.start,templates.start:refused" {
		t.Errorf("log = %s", got)
	}
	// A template deleted since is no start.
	m.start = "gone"
	if got, err := s.Start(ctx, "articles", usable); got != "" || err != nil {
		t.Errorf("Start() of a deleted template = %q, %v", got, err)
	}
	m.lost = errors.New("database down")
	if _, err := Routes(s).SignedIn["GET /api/v1/admin/collections/{collection}/templates"](listRequest(), session(t, "entries:articles.create")); !errors.Is(err, m.lost) {
		t.Errorf("the list with a store that fails = %v", err)
	}
}

func listRequest() *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.SetPathValue("collection", "articles")
	return r
}

func TestWhatIsWrongWithATemplate(t *testing.T) {
	s, m := newService()
	admin := session(t, "templates.manage")
	for name, args := range map[string][3]string{
		"no name":          {"entry-1", " ", ""},
		"a long name":      {"entry-1", strings.Repeat("n", 81), ""},
		"a long note":      {"entry-1", "ok", strings.Repeat("d", 301)},
		"an unknown entry": {"nope", "ok", ""},
	} {
		if _, err := s.SaveEntry(t.Context(), admin, "articles", args[0], args[1], args[2]); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(m.saved) != 0 {
		t.Errorf("%d templates were saved", len(m.saved))
	}
	m.lost = errors.New("log down")
	if _, err := s.SaveEntry(t.Context(), session(t), "articles", "entry-1", "ok", ""); !errors.Is(err, permission.ErrForbidden) || !errors.Is(err, m.lost) {
		t.Errorf("a refusal that cannot be logged = %v", err)
	}
}

// call sends a request to one of the routes, as the articles collection, and reads the answer.
func call(t *testing.T, s *Service, by auth.Session, route, body string) (map[string]any, error) {
	t.Helper()
	handler := Routes(s).SignedIn[route]
	if handler == nil {
		t.Fatalf("no route %q", route)
	}
	method, target, _ := strings.Cut(route, " ")
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.SetPathValue("collection", "articles")
	out, err := handler(r, by)
	if err != nil || out == nil {
		return nil, err
	}
	raw, _ := json.Marshal(out)
	var view map[string]any
	_ = json.Unmarshal(raw, &view)
	return view, nil
}

func TestTheRoutes(t *testing.T) {
	s, _ := newService()
	admin := session(t, "templates.manage", "entries:articles.create")
	do := func(by auth.Session, route, body string) (map[string]any, error) { return call(t, s, by, route, body) }
	const list, one = "/api/v1/admin/collections/{collection}/templates", "/api/v1/admin/templates/{id}"
	saved, err := do(admin, "POST "+list, `{"entry":"entry-1","name":"Mine"}`)
	if err != nil || saved["name"] != "Mine" || saved["shipped"] != false {
		t.Fatalf("save = %v, %v", saved, err)
	}
	got, err := do(admin, "GET "+list, "")
	if err != nil || got["can_manage"] != true || len(got["templates"].([]any)) != 4 {
		t.Fatalf("list = %v, %v", got, err)
	}
	author := session(t, "entries:articles.create")
	if got, _ = do(author, "GET "+list, ""); got["can_manage"] != false {
		t.Errorf("an author can manage templates: %v", got)
	}
	if _, err := do(admin, "POST "+list, `{"entry":"entry-1","other":1}`); err == nil {
		t.Error("an unknown field was accepted")
	}
	if _, err := do(session(t, "entries:articles.create"), "GET "+list, ""); err != nil {
		t.Errorf("list: %v", err)
	}
	if _, err := do(session(t), "GET "+list, ""); err == nil {
		t.Error("a person with no permission listed templates")
	}
	r := httptest.NewRequest("DELETE", "/", nil)
	r.SetPathValue("id", "saved-Mine")
	if out, err := Routes(s).SignedIn["DELETE "+one](r, admin); err != nil || out != nil {
		t.Errorf("delete = %v, %v", out, err)
	}
}

func TestTheRouteOfTheStart(t *testing.T) {
	s, _ := newService()
	admin := session(t, "templates.manage", "entries:articles.create")
	const list = "/api/v1/admin/collections/{collection}/templates"
	if _, err := call(t, s, admin, "PUT "+list+"/start", `{"template":"faq"}`); err != nil {
		t.Fatal(err)
	}
	if got, err := call(t, s, admin, "GET "+list, ""); err != nil || got["start"] != "faq" {
		t.Errorf("list = %v, %v", got, err)
	}
	if _, err := call(t, s, admin, "PUT "+list+"/start", `{"other":1}`); err == nil {
		t.Error("an unknown field was accepted")
	}
}

func TestAShippedFileThatIsNotATemplateIsAnError(t *testing.T) {
	if _, err := readShipped(fstest.MapFS{"shipped/x.json": {Data: []byte("{")}}); err == nil {
		t.Error("a file that is not JSON was read")
	}
	if _, err := readShipped(fstest.MapFS{"shipped/x.json": {Mode: fs.ModeDir}}); err == nil {
		t.Error("a file that cannot be read was read")
	}
}

func TestAStoreThatFailsFailsTheList(t *testing.T) {
	s := &Service{Store: &memory{}}
	if _, err := s.List(t.Context(), session(t, "entries:pages.create"), "pages"); err == nil {
		t.Error("the list of a collection the store does not know succeeded")
	}
}
