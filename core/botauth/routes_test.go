package botauth

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

type call struct {
	t  *testing.T
	s  *Service
	by auth.Session
}

// do calls a route the way the account handler does: with a session, a body and the path's values.
func (c call) do(route, id, body string) (map[string]any, error) {
	c.t.Helper()
	pattern, _, _ := strings.Cut(route, "?")
	handler, found := Routes(c.s).SignedIn[pattern]
	if !found {
		c.t.Fatalf("no route %q", route)
	}
	method, target, _ := strings.Cut(route, " ")
	r := httptest.NewRequest(method, strings.NewReplacer("{id}", id).Replace(target), strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.SetPathValue("id", id)
	out, err := handler(r, c.by)
	if err != nil || out == nil {
		return nil, err
	}
	encoded, _ := json.Marshal(out)
	var view map[string]any
	_ = json.Unmarshal(encoded, &view)
	return view, nil
}

const base = accountshttp.AdminPrefix + "agent-traffic"

func TestTheAdminRoutes(t *testing.T) {
	s, _ := newService(t)
	s.Checking = true
	c := call{t: t, s: s, by: session(t, "settings.manage")}
	created, err := c.do("POST "+base+"/agents", "", `{"name":"Model","token":"GPTBot","origin":"https://bot.example","policy":"limit","rate":30}`)
	id, _ := created["id"].(string)
	if err != nil || id == "" || created["rate"] != float64(30) || created["origin"] != "https://bot.example" {
		t.Fatalf("create = %v, %v", created, err)
	}
	if _, err := c.do("POST "+base+"/agents", "", `{"name":"Model","token":"GPTBot","policy":"block"}`); !errors.Is(err, permission.ErrConflict) {
		t.Errorf("a second rule for the token: %v", err)
	}
	s.Traffic.Add(s.now(), "https://bot.example", Verified, Served, "")
	s.Traffic.Flush(t.Context())
	list, err := c.do("GET "+base+"?days=30", "", "")
	if err != nil || list["checking"] != true || list["days"] != float64(30) || len(list["agents"].([]any)) != 1 || len(list["traffic"].([]any)) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if list["settings"].(map[string]any)["retention_days"] != float64(30) {
		t.Errorf("settings = %v", list["settings"])
	}
	if def, err := c.do("GET "+base, "", ""); err != nil || def["days"] != float64(7) {
		t.Errorf("default days = %v, %v", def["days"], err)
	}
	checkTheRoutesRefuse(t, c)
	checkTheRoutesChange(t, c, id)
	checkTheRoutesForbid(t, s)
}

func checkTheRoutesRefuse(t *testing.T, c call) {
	t.Helper()
	for _, bad := range []string{"0", "400", "x"} {
		if _, err := c.do("GET "+base+"?days="+bad, "", ""); !isProblem(err, problem.InvalidQuery) {
			t.Errorf("days=%s: %v", bad, err)
		}
	}
}

func checkTheRoutesChange(t *testing.T, c call, id string) {
	t.Helper()
	updated, err := c.do("PUT "+base+"/agents/{id}", id, `{"name":"Model","token":"GPTBot","policy":"block"}`)
	if err != nil || updated["policy"] != "block" || updated["rate"] != float64(0) {
		t.Fatalf("update = %v, %v", updated, err)
	}
	saved, err := c.do("PUT "+base+"/settings", "", `{"default_policy":"limit","default_rate":10,"retention_days":14}`)
	if err != nil || saved["retention_days"] != float64(14) || saved["default_policy"] != "limit" {
		t.Fatalf("settings = %v, %v", saved, err)
	}
	if out, err := c.do("DELETE "+base+"/agents/{id}", id, ""); err != nil || out != nil {
		t.Fatalf("delete = %v, %v", out, err)
	}
	// Bodies that are not what is expected.
	for _, route := range []string{"POST " + base + "/agents", "PUT " + base + "/agents/{id}", "PUT " + base + "/settings"} {
		if _, err := c.do(route, "x", `{"unknown":1}`); !isProblem(err, problem.MalformedRequest) {
			t.Errorf("%s with an unknown field: %v", route, err)
		}
	}
}

func checkTheRoutesForbid(t *testing.T, s *Service) {
	t.Helper()
	nobody := call{t: t, s: s, by: session(t, "audit.read")}
	if _, err := nobody.do("GET "+base, "", ""); !errors.Is(err, permission.ErrForbidden) {
		t.Errorf("a person without the permission: %v", err)
	}
	if _, err := nobody.do("PUT "+base+"/settings", "", `{"default_policy":"allow","default_rate":1,"retention_days":1}`); !errors.Is(err, permission.ErrForbidden) {
		t.Errorf("settings without the permission: %v", err)
	}
}

func isProblem(err error, code string) bool {
	var p *problem.Problem
	return errors.As(err, &p) && p.Code == code
}
