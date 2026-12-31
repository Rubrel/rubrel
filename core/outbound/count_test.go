package outbound

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Spec: ADR 0101: outgoing requests are counted by purpose and by how they ended.
func TestRequestsAreCountedByOutcome(t *testing.T) {
	before := map[[2]string]int64{}
	for _, c := range Counts() {
		before[[2]string{c.Purpose, c.Outcome}] = c.Number
	}
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bad":
			w.WriteHeader(http.StatusBadGateway)
		case "/cut":
			panic(http.ErrAbortHandler)
		}
	}))
	defer receiver.Close()
	c := allowLoopback(t, Policy{Purpose: "count_test"}, receiver)
	for _, path := range []string{"/", "/", "/bad", "/cut"} {
		_, _ = c.Do(t.Context(), Request{URL: receiver.URL + path})
	}
	_, _ = c.Do(t.Context(), Request{URL: "ftp://example.com"})
	// Refused when it connects, by a client that names no purpose.
	_, _ = New(Policy{}).HTTPClient().Get("http://localhost/")

	got := map[[2]string]int64{}
	for _, c := range Counts() {
		got[[2]string{c.Purpose, c.Outcome}] = c.Number - before[[2]string{c.Purpose, c.Outcome}]
	}
	for key, want := range map[[2]string]int64{{"count_test", "ok"}: 2, {"count_test", "error_status"}: 1,
		{"count_test", "failed"}: 1, {"count_test", "refused"}: 1, {"other", "refused"}: 1} {
		if got[key] != want {
			t.Errorf("%v: %d requests, want %d", key, got[key], want)
		}
	}
}
