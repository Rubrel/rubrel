package metrics

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Spec: ADR 0101: metrics are written in the text format of Prometheus.
func TestTheTextFormat(t *testing.T) {
	var r Registry
	asked := r.Counter("asked_total", "Requests.", "route", "code")
	took := r.Histogram("took_seconds", "Durations.", []float64{0.1, 1}, "route")
	plain := r.Counter("plain_total", "No label.")
	r.Collect(func(_ context.Context, s *Sink) {
		s.Gauge("items", "Items.", 3, "kind", `a"b\c`+"\n")
		s.Gauge("items", "Items.", 4.5, "kind", "z")
		s.Counter("seen_total", "Seen.", 7)
	})
	asked.Add(1, "/b", "2xx")
	asked.Add(2, "/a", "5xx")
	asked.Add(1, "/b", "2xx")
	plain.Add(1)
	for _, v := range []float64{0.05, 0.1, 0.5, 3} { // a bound belongs to its bucket
		took.Observe(v, "/a")
	}
	var b strings.Builder
	if err := r.Write(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	want := `# HELP asked_total Requests.
# TYPE asked_total counter
asked_total{route="/a",code="5xx"} 2
asked_total{route="/b",code="2xx"} 2
# HELP took_seconds Durations.
# TYPE took_seconds histogram
took_seconds_bucket{route="/a",le="0.1"} 2
took_seconds_bucket{route="/a",le="1"} 3
took_seconds_bucket{route="/a",le="+Inf"} 4
took_seconds_sum{route="/a"} 3.65
took_seconds_count{route="/a"} 4
# HELP plain_total No label.
# TYPE plain_total counter
plain_total 1
# HELP items Items.
# TYPE items gauge
items{kind="a\"b\\c\n"} 3
items{kind="z"} 4.5
# HELP seen_total Seen.
# TYPE seen_total counter
seen_total 7
`
	if b.String() != want {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

func TestCountingIsSafeForConcurrentUse(t *testing.T) {
	var r Registry
	c, h := r.Counter("c_total", "C.", "x"), r.Histogram("h", "H.", []float64{1}, "x")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 500 {
				c.Add(1, "a")
				h.Observe(1, "a")
				_ = r.Write(t.Context(), &strings.Builder{})
			}
		})
	}
	wg.Wait()
	var b strings.Builder
	_ = r.Write(t.Context(), &b)
	if !strings.Contains(b.String(), `c_total{x="a"} 4000`) || !strings.Contains(b.String(), `h_count{x="a"} 4000`) {
		t.Error(b.String())
	}
}

// closed is a connection the reader left.
type closed struct{ http.ResponseWriter }

func (closed) Write([]byte) (int, error) { return 0, errors.New("closed") }

// Spec: ADR 0101: with a token, nobody reads the metrics without it.
func TestTheHandlerAsksForTheToken(t *testing.T) {
	var r Registry
	r.Counter("c_total", "C.").Add(1)
	token := strings.Repeat("t", 32)
	ask := func(h http.Handler, method, path, authorization string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", authorization)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	guarded := r.Handler(token)
	for _, authorization := range []string{"", "Bearer ", "Bearer x", token, "Basic " + token, "Bearer " + token + "x"} {
		if rec := ask(guarded, http.MethodGet, Path, authorization); rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "c_total") {
			t.Errorf("%q: %d %s", authorization, rec.Code, rec.Body)
		}
	}
	rec := ask(guarded, http.MethodGet, Path, "Bearer "+token)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "c_total 1") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain; version=0.0.4") {
		t.Errorf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	open := r.Handler("")
	if rec := ask(open, http.MethodGet, Path, ""); rec.Code != http.StatusOK {
		t.Errorf("without a token configured: %d", rec.Code)
	}
	if rec := ask(open, http.MethodPost, Path, ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
	if rec := ask(open, http.MethodGet, "/", ""); rec.Code != http.StatusNotFound {
		t.Errorf("another path: %d", rec.Code)
	}
	open.ServeHTTP(closed{httptest.NewRecorder()}, httptest.NewRequest(http.MethodGet, Path, nil))
}
