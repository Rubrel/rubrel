package help

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/permission"
)

const base = accountshttp.AdminPrefix + "help"

// do calls a route the way the account handler does: with a session, a body and the path's values.
func do(t *testing.T, s *Service, by auth.Session, route, query, body string, values map[string]string) (map[string]any, error) {
	t.Helper()
	handler, found := Routes(s).SignedIn[route]
	if !found {
		t.Fatalf("no route %q", route)
	}
	method, target, _ := strings.Cut(route, " ")
	r := httptest.NewRequest(method, target+query, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for k, v := range values {
		r.SetPathValue(k, v)
	}
	out, err := handler(r, by)
	if err != nil || out == nil {
		return nil, err
	}
	encoded, _ := json.Marshal(out)
	var view map[string]any
	_ = json.Unmarshal(encoded, &view)
	return view, nil
}

// F-AIDE-01: the admin reads the help in a language, and an unknown one is refused.
func TestTheCatalogRoute(t *testing.T) {
	s, _ := newService(t)
	editor := session(t)
	got, err := do(t, s, editor, "GET "+base, "", "", nil)
	entries, _ := got["entries"].(map[string]any)
	if err != nil || got["locale"] != "en" || entries[ScreenKey("entries")] == nil || got["seen"] == nil {
		t.Fatalf("catalog = %v, %v", got, err)
	}
	if got, err = do(t, s, editor, "GET "+base, "?locale=fr", "", nil); err != nil || got["locale"] != "fr" {
		t.Fatalf("catalog(fr) = %v, %v", got, err)
	}
	if _, err := do(t, s, editor, "GET "+base, "?locale=??", "", nil); !errors.Is(err, permission.ErrInvalid) {
		t.Errorf("catalog(??) = %v", err)
	}
}

// F-AIDE-02: the site administrator writes, lists and resets; an editor does not.
func TestTheOverrideRoutes(t *testing.T) {
	s, _ := newService(t)
	admin, editor := session(t, "help.manage"), session(t)
	key := map[string]string{"key": ScreenKey("entries")}
	if _, err := do(t, s, editor, "PUT "+base+"/entries/{key}", "", `{"panel":"x"}`, key); !errors.Is(err, permission.ErrForbidden) {
		t.Errorf("an editor overrides: %v", err)
	}
	if _, err := do(t, s, admin, "PUT "+base+"/entries/{key}", "", `{"panel":"x","colour":"red"}`, key); err == nil {
		t.Error("an unknown field was accepted")
	}
	if _, err := do(t, s, admin, "PUT "+base+"/entries/{key}", "?locale=fr", `{"panel":"Les entrees."}`, key); err != nil {
		t.Fatal(err)
	}
	list, err := do(t, s, admin, "GET "+base+"/entries", "?locale=fr", "", nil)
	if rows, _ := list["entries"].([]any); err != nil || len(rows) < 10 {
		t.Fatalf("rows = %v, %v", list, err)
	}
	if _, err := do(t, s, admin, "DELETE "+base+"/entries/{key}", "?locale=fr", "", key); err != nil {
		t.Fatal(err)
	}
	if _, err := do(t, s, admin, "DELETE "+base+"/entries/{key}", "?locale=fr", "", key); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("a second reset = %v", err)
	}
	// Nothing declared and no schema: the list is empty, and still a list.
	empty := &Service{Registry: NewRegistry(), Store: newMemoryStore()}
	if got, err := do(t, empty, admin, "GET "+base+"/entries", "", "", nil); err != nil || got["entries"] == nil || len(got["entries"].([]any)) != 0 {
		t.Errorf("no rows = %v, %v", got, err)
	}
}

// F-AIDE-01: anyone signed in finishes a tour, and has it again.
func TestTheTourRoutes(t *testing.T) {
	s, _ := newService(t)
	editor := session(t)
	tour := map[string]string{"tour": "first-article"}
	if _, err := do(t, s, editor, "PUT "+base+"/tours/{tour}", "", "", tour); err != nil {
		t.Fatal(err)
	}
	if got, _ := do(t, s, editor, "GET "+base, "", "", nil); len(got["seen"].([]any)) != 1 {
		t.Errorf("seen = %v", got["seen"])
	}
	if _, err := do(t, s, editor, "DELETE "+base+"/tours/{tour}", "", "", tour); err != nil {
		t.Fatal(err)
	}
	if _, err := do(t, s, editor, "PUT "+base+"/tours/{tour}", "", "", map[string]string{"tour": "nothing"}); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("an unknown tour = %v", err)
	}
}
