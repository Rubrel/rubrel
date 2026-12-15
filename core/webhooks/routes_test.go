package webhooks

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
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
	handler, found := Routes(c.s).SignedIn[route]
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

const base = accountshttp.AdminPrefix + "webhooks"

func TestTheAdminRoutes(t *testing.T) {
	s, _ := newService(t)
	c := call{t: t, s: s, by: session(t, "webhooks.manage")}
	created, err := c.do("POST "+base, "", `{"name":"Rebuild","url":"https://hooks.example.org/x","events":["entry.published"]}`)
	secret, _ := created["secret"].(string)
	if err != nil || !strings.HasPrefix(secret, "rbl_whk_") || created["enabled"] != true || created["secret_prefix"] != secret[:12] || created["collections"] == nil {
		t.Fatalf("create = %v, %v", created, err)
	}
	id := created["id"].(string)

	list, err := c.do("GET "+base, "", "")
	raw, _ := json.Marshal(list)
	if err != nil || strings.Contains(string(raw), secret) || list["ready"] != true || len(list["events"].([]any)) != len(Events) || len(list["webhooks"].([]any)) != 1 {
		t.Fatalf("list = %s, %v", raw, err)
	}
	got, err := c.do("GET "+base+"/{id}", id, "")
	if err != nil || got["secret"] != nil || got["name"] != "Rebuild" {
		t.Fatalf("get = %v, %v", got, err)
	}
	updated, err := c.do("PUT "+base+"/{id}", id, `{"name":"Rebuild 2","url":"https://hooks.example.org/y","events":["entry.deleted"],"collections":["articles"],"enabled":false}`)
	if err != nil || updated["name"] != "Rebuild 2" || updated["enabled"] != false || updated["secret"] != nil {
		t.Fatalf("update = %v, %v", updated, err)
	}
	rotated, err := c.do("POST "+base+"/{id}/secret", id, "")
	if next, _ := rotated["secret"].(string); err != nil || next == secret || !strings.HasPrefix(next, "rbl_whk_") {
		t.Fatalf("rotate = %v, %v", rotated, err)
	}
	checkTheLog(t, c, id)
	if out, err := c.do("DELETE "+base+"/{id}", id, ""); err != nil || out != nil {
		t.Fatalf("delete = %v, %v", out, err)
	}
}

// checkTheLog sends a test and reads the log while the delivery waits, then once it has been delivered.
func checkTheLog(t *testing.T, c call, id string) {
	t.Helper()
	if out, err := c.do("POST "+base+"/{id}/test", id, ""); err != nil || out != nil {
		t.Fatalf("test = %v, %v", out, err)
	}
	first := func() map[string]any {
		log, err := c.do("GET "+base+"/{id}/deliveries", id, "")
		deliveries, _ := log["deliveries"].([]any)
		if err != nil || len(deliveries) != 1 {
			t.Fatalf("deliveries = %v, %v", log, err)
		}
		return deliveries[0].(map[string]any)
	}
	if d := first(); d["status"] != "pending" || d["next_attempt_at"] == nil || d["delivered_at"] != nil {
		t.Errorf("a waiting delivery = %v", d)
	}
	store := c.s.Store.(*memoryStore)
	store.deliveries[0].Status, store.deliveries[0].DeliveredAt, store.deliveries[0].AttemptedAt = Delivered, time.Now(), time.Now()
	if d := first(); d["delivered_at"] == nil || d["next_attempt_at"] != nil {
		t.Errorf("a delivered one = %v", d)
	}
	store.failWith = errors.New("down")
	if _, err := c.do("GET "+base, "", ""); err == nil {
		t.Error("the list did not report the store")
	}
	store.failWith = nil
	if _, err := c.do("PUT "+base+"/{id}", id, "nope"); err == nil {
		t.Error("an update that is not JSON")
	}
}

func TestTheAdminRoutesRefuseWhatIsWrong(t *testing.T) {
	s, _ := newService(t)
	c := call{t: t, s: s, by: session(t, "webhooks.manage")}
	created, _ := c.do("POST "+base, "", `{"name":"R","url":"https://hooks.example.org/x","events":["entry.published"]}`)
	id := created["id"].(string)
	for body, name := range map[string]string{`not json`: "not JSON", `{"nom":"x"}`: "an unknown field", `{"name":"x","url":"http://127.0.0.1/","events":["entry.published"]}`: "loopback"} {
		_, err := c.do("POST "+base, "", body)
		if err == nil {
			t.Errorf("%s: create succeeded", name)
		}
	}
	// The limit is read from the query: build the request by hand.
	handler := Routes(s).SignedIn["GET "+base+"/{id}/deliveries"]
	for _, query := range []string{"limit=0", "limit=201", "limit=ten"} {
		r := httptest.NewRequest(http.MethodGet, base+"/x/deliveries?"+query, nil)
		r.SetPathValue("id", id)
		if _, err := handler(r, c.by); err == nil || !strings.Contains(err.Error(), "limit") {
			t.Errorf("%s: %v", query, err)
		}
	}
	// A server with no key says why a secret cannot be made, as a problem.
	s.Sealer = nil
	for route, body := range map[string]string{"POST " + base: `{"name":"R","url":"https://hooks.example.org/x","events":["entry.published"]}`, "POST " + base + "/{id}/secret": ""} {
		_, err := c.do(route, id, body)
		var p *problem.Problem
		if !errors.As(err, &p) || p.Status != http.StatusConflict || !strings.Contains(p.Detail, KeyEnv) {
			t.Errorf("%s = %v", route, err)
		}
	}
	if out, _ := c.do("GET "+base, "", ""); out["ready"] != false {
		t.Errorf("list says ready = %v", out["ready"])
	}
}
