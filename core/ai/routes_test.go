package ai

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

const base = "/api/v1/admin/ai/providers"

// do calls a route the way the account handler does.
func (f *fixture) do(route, id, body string) (string, error) {
	f.Helper()
	serve, found := Routes(f.Service).SignedIn[route]
	if !found {
		f.Fatalf("no route %q", route)
	}
	method, _, _ := strings.Cut(route, " ")
	r := httptest.NewRequest(method, base, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.SetPathValue("id", id)
	out, err := serve(r, f.by)
	return encoded(out), err
}

func TestTheAdminRoutes(t *testing.T) {
	f := newFixture(t)
	if out, err := f.do("GET "+base, "", ""); err != nil || !strings.Contains(out, `"providers":[]`) || !strings.Contains(out, `"can_store_keys":true`) ||
		!strings.Contains(out, `"model":"claude-haiku-5-5"`) || !strings.Contains(out, `"classes":["text","media"]`) {
		t.Fatalf("empty list = %s, %v", out, err)
	}
	const input = `{"name":"Claude","kind":"anthropic","base_url":"https://api.anthropic.com/","model":"m"}`
	_, err := f.do("POST "+base, "", input)
	f.must(err)
	var id string
	for id = range f.store.providers {
	}
	for _, step := range []struct{ route, body, shows string }{
		{"PUT " + base + "/{id}", input, `"key":"none"`},
		{"PUT " + base + "/{id}/key", `{"key":"` + fakeKey + `"}`, `"key":"stored","key_hint":"wxyz","consent":null`},
		{"PUT " + base + "/{id}/consent", `{"base_url":"https://api.anthropic.com","classes":["text"]}`, `"consent":{"classes":["text"],"given_by":"Ada"`},
		{"DELETE " + base + "/{id}/consent", "", `"consent":null`},
		{"DELETE " + base + "/{id}/key", "", `"key":"none"`},
	} {
		if out, err := f.do(step.route, id, step.body); err != nil || out != "null" {
			t.Fatalf("%s = %s, %v", step.route, out, err)
		}
		if out, _ := f.do("GET "+base, "", ""); !strings.Contains(out, step.shows) || strings.Contains(out, fakeKey) {
			t.Errorf("after %s: %s", step.route, out)
		}
	}
	checkInUse(f, id)
}

// checkInUse goes on with a provider that has no stored key: the operator's, a test, and its removal.
func checkInUse(f *fixture, id string) {
	f.Helper()
	f.EnvKeys = EnvKeys{envTarget{Anthropic, claude.BaseURL}: Key{fakeKey}}
	if out, _ := f.do("GET "+base, "", ""); !strings.Contains(out, `"key":"environment"`) || strings.Contains(out, fakeKey) {
		f.Errorf("with the operator's key: %s", out)
	}
	f.must(f.Consent(f.Context(), f.by, id, Agreement{BaseURL: claude.BaseURL, Classes: Classes}))
	if out, err := f.do("POST "+base+"/{id}/test", id, ""); err != nil || out != `{"models":["a","b"]}` {
		f.Errorf("test = %s, %v", out, err)
	}
	if _, err := f.do("DELETE "+base+"/{id}", id, ""); err != nil || len(f.store.providers) != 0 {
		f.Errorf("delete = %v", err)
	}
	for _, line := range f.store.lines {
		if strings.Contains(string(line.Detail), fakeKey) || !strings.Contains(string(line.Detail), `"ai":true`) {
			f.Errorf("audit line %s", line.Detail)
		}
	}
}

func TestTheRoutesSayWhatIsWrong(t *testing.T) {
	f := newFixture(t)
	p := f.provider(claude)
	for _, route := range []string{"POST " + base, "PUT " + base + "/{id}", "PUT " + base + "/{id}/key", "PUT " + base + "/{id}/consent"} {
		if _, err := f.do(route, p.ID, `{"surprise":1}`); err == nil {
			t.Errorf("%s took an unknown field", route)
		}
	}
	conflict := func(route, body, words string) {
		t.Helper()
		_, err := f.do(route, p.ID, body)
		var said *problem.Problem
		if !errors.As(err, &said) || said.Status != http.StatusConflict || said.Detail != words {
			t.Errorf("%s = %v", route, err)
		}
	}
	const test = "POST " + base + "/{id}/test"
	f.sender.answer.Status = http.StatusUnauthorized
	conflict(test, "", "The provider refused the API key (401).")
	f.must(f.Revoke(t.Context(), f.by, p.ID))
	conflict(test, "", "No consent covers sending this data to the AI provider.")
	f.Sealer = nil
	conflict("PUT "+base+"/{id}/key", `{"key":"x"}`, "API keys cannot be stored: the server has no RUBREL_SECRET_KEY.")
	f.store.failWith = errors.New("down")
	for _, route := range []string{"GET " + base, test} {
		if _, err := f.do(route, p.ID, ""); !errors.Is(err, f.store.failWith) {
			t.Errorf("%s hid the failure: %v", route, err)
		}
	}
	if _, err := f.do(test, "nope", ""); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("an unknown provider = %v", err)
	}
}
