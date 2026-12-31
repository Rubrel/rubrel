package outbound

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Count is how many requests of one purpose ended one way since the process started, for its metrics (ADR
// 0101). Neither the host nor the address is kept.
type Count struct {
	// Purpose is the name of the policy: webhooks, import, traces, key_directories, other.
	Purpose string
	// Outcome is ok, error_status (400 and more), failed (no answer) or refused (by the guard).
	Outcome string
	Number  int64
	// Took is the time to the answer's headers, all requests together.
	Took time.Duration
}

type tally struct{ number, took atomic.Int64 }

var tallies sync.Map // [2]string{purpose, outcome} -> *tally

func record(purpose, outcome string, took time.Duration) {
	t, _ := tallies.LoadOrStore([2]string{cmp.Or(purpose, "other"), outcome}, &tally{})
	t.(*tally).number.Add(1)
	t.(*tally).took.Add(int64(took))
}

// Counts returns the counts, in order.
func Counts() []Count {
	var out []Count
	tallies.Range(func(key, value any) bool {
		k, t := key.([2]string), value.(*tally)
		out = append(out, Count{Purpose: k[0], Outcome: k[1], Number: t.number.Load(), Took: time.Duration(t.took.Load())})
		return true
	})
	slices.SortFunc(out, func(a, b Count) int {
		return cmp.Or(cmp.Compare(a.Purpose, b.Purpose), cmp.Compare(a.Outcome, b.Outcome))
	})
	return out
}

// counted counts the requests that go through a transport; each redirect followed is one.
type counted struct {
	http.RoundTripper
	purpose string
}

func (c counted) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	res, err := c.RoundTripper.RoundTrip(req)
	record(c.purpose, outcome(res, err), time.Since(start))
	return res, err
}

func outcome(res *http.Response, err error) string {
	switch {
	case errors.Is(err, ErrBlocked), errors.Is(err, ErrPolicy):
		return "refused"
	case err != nil:
		return "failed"
	case res.StatusCode >= http.StatusBadRequest:
		return "error_status"
	}
	return "ok"
}
