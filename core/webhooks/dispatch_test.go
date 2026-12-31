package webhooks

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/outbound"
)

// sender records requests and answers from a function.
type sender struct {
	mu       sync.Mutex
	requests []outbound.Request
	answer   func(n int) (outbound.Response, error)
}

func (s *sender) Do(_ context.Context, r outbound.Request) (outbound.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r)
	return s.answer(len(s.requests))
}

func ok(int) (outbound.Response, error) { return outbound.Response{Status: 204}, nil }

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

// queued returns a dispatcher on a store holding one webhook with one pending event.
func queued(t *testing.T, send *sender) (*Dispatcher, *memoryStore, *clock, string) {
	t.Helper()
	s, store := newService(t)
	w, secret, err := s.Create(t.Context(), session(t, "webhooks.manage"), valid())
	if err != nil {
		t.Fatal(err)
	}
	s.Notify(Notice{Event: EntryPublished, Collection: "articles", ID: "e1"})
	c := &clock{now: time.Now().UTC().Truncate(time.Second)}
	return &Dispatcher{Store: store, Sealer: s.Sealer, Sender: send, Now: c.Now}, store, c, secret.Reveal() + "|" + w.ID
}

// ADR 0077: a request is signed with the secret, at its own time, and says which event and which
// delivery it is, so that a receiver can verify it and ignore a repeat.
func TestADeliveryIsSignedAndRecorded(t *testing.T) {
	send := &sender{answer: ok}
	d, store, c, secretAndID := queued(t, send)
	secret, _, _ := strings.Cut(secretAndID, "|")
	n, err := d.RunOnce(t.Context())
	if err != nil || n != 1 || len(send.requests) != 1 {
		t.Fatalf("RunOnce() = %d, %v; %d requests", n, err, len(send.requests))
	}
	r := send.requests[0]
	if r.Method != "POST" || r.URL != valid().URL || r.Header.Get("Content-Type") != "application/json" || r.Header.Get(EventHeader) != "entry.published" ||
		r.Header.Get(DeliveryHeader) != "delivery-1" || r.Header.Get(AttemptHeader) != "1" || !strings.HasPrefix(r.Header.Get("User-Agent"), "Rubrel-") {
		t.Errorf("request %+v", r)
	}
	if err := Verify(secret, r.Header.Get(SignatureHeader), r.Body, c.now, Tolerance); err != nil {
		t.Errorf("the receiver cannot verify it: %v", err)
	}
	got := store.deliveries[0]
	if got.Status != Delivered || got.ResponseStatus != 204 || got.Error != "" || got.AttemptedAt.IsZero() {
		t.Errorf("recorded %+v", got.Delivery)
	}
	if n, _ := d.RunOnce(t.Context()); n != 0 {
		t.Errorf("a delivered event was sent again")
	}
}

func TestAFailureIsRetriedWithAGrowingDelayThenGivenUp(t *testing.T) {
	send := &sender{answer: func(int) (outbound.Response, error) { return outbound.Response{Status: 503}, nil }}
	d, store, c, secretAndID := queued(t, send)
	secret, _, _ := strings.Cut(secretAndID, "|")
	d.Lease = time.Second
	var waits []time.Duration
	for attempt := 1; attempt <= Attempts; attempt++ {
		waits = append(waits, failOnce(t, d, store, c, send, secret, attempt))
	}
	if got := store.deliveries[0]; got.Status != Failed || got.Attempts != Attempts {
		t.Fatalf("after %d attempts: %+v", Attempts, got.Delivery)
	}
	for i := 1; i < len(waits)-1; i++ {
		if waits[i] <= waits[i-1] && waits[i] < 5*time.Hour {
			t.Errorf("delays %v do not grow", waits)
		}
	}
	// Each attempt is signed again at its own time: the body is the same, the signature is new.
	for i := 1; i < len(send.requests); i++ {
		a, b := send.requests[i-1], send.requests[i]
		if string(a.Body) != string(b.Body) || a.Header.Get(SignatureHeader) == b.Header.Get(SignatureHeader) {
			t.Errorf("attempt %d: the body must be the same and the signature new", i+1)
		}
	}
	if n, _ := d.RunOnce(t.Context()); n != 0 {
		t.Error("a delivery given up was sent again")
	}
}

// failOnce runs one attempt that fails and checks what was sent and recorded; it returns the delay
// before the next one, 0 once the delivery is given up.
func failOnce(t *testing.T, d *Dispatcher, store *memoryStore, c *clock, send *sender, secret string, attempt int) time.Duration {
	t.Helper()
	if n, err := d.RunOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("attempt %d: RunOnce() = %d, %v", attempt, n, err)
	}
	sent, got := send.requests[attempt-1], store.deliveries[0]
	if err := Verify(secret, sent.Header.Get(SignatureHeader), sent.Body, c.now, time.Second); err != nil {
		t.Errorf("attempt %d does not verify: %v", attempt, err)
	}
	if sent.Header.Get(DeliveryHeader) != "delivery-1" || sent.Header.Get(AttemptHeader) != fmt.Sprint(attempt) {
		t.Errorf("attempt %d headers %v", attempt, sent.Header)
	}
	if got.Attempts != attempt || got.ResponseStatus != 503 || !strings.Contains(got.Error, "503") {
		t.Fatalf("attempt %d recorded %+v", attempt, got.Delivery)
	}
	if got.Status != Pending {
		return 0
	}
	wait := got.NextAttemptAt.Sub(c.now)
	if n, _ := d.RunOnce(t.Context()); n != 0 {
		t.Fatalf("attempt %d came again before its delay", attempt)
	}
	c.now = got.NextAttemptAt
	return wait
}

func TestDelay(t *testing.T) {
	want := []time.Duration{30 * time.Second, 2 * time.Minute, 8 * time.Minute, 32 * time.Minute, 128 * time.Minute, 6 * time.Hour, 6 * time.Hour}
	for i, w := range want {
		if got := Delay(i+1, 0); got != w {
			t.Errorf("Delay(%d) = %v, want %v", i+1, got, w)
		}
	}
	if got := Delay(1, 1); got != 33*time.Second {
		t.Errorf("Delay(1, 1) = %v: a tenth is added at most", got)
	}
}

// What the log says of a failure holds no URL (it may carry the receiver's secret) and no answer.
func TestFailuresAreWordedWithoutTheURL(t *testing.T) {
	secretURL := "https://hooks.example.org/build/" + string(randomText(t))
	cases := map[string]struct {
		err  error
		want string
	}{
		"blocked":  {&url.Error{Op: "Post", URL: secretURL, Err: fmt.Errorf("%w: 10.0.0.1 (x)", outbound.ErrBlocked)}, "internal"},
		"policy":   {fmt.Errorf("%w: the port", outbound.ErrPolicy), "not allowed"},
		"deadline": {&url.Error{Op: "Post", URL: secretURL, Err: context.DeadlineExceeded}, "in time"},
		"refused":  {&url.Error{Op: "Post", URL: secretURL, Err: errors.New("connection refused")}, "connection refused"},
		"long":     {errors.New(strings.Repeat("x", 500)), strings.Repeat("x", 200)},
	}
	for name, c := range cases {
		got := reason(c.err)
		if !strings.Contains(got, c.want) || strings.Contains(got, secretURL) || len(got) > 200 {
			t.Errorf("%s: reason = %q", name, got)
		}
	}
}

func TestADeliveryThatCannotBeSent(t *testing.T) {
	blocked := &sender{answer: func(int) (outbound.Response, error) { return outbound.Response{}, outbound.ErrBlocked }}
	d, store, _, _ := queued(t, blocked)
	if _, err := d.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := store.deliveries[0]; got.Status != Pending || !strings.Contains(got.Error, "internal") || got.ResponseStatus != 0 {
		t.Errorf("recorded %+v", got.Delivery)
	}

	// A key that changed: the secret cannot be opened, which is said, and nothing is sent.
	send := &sender{answer: ok}
	d, store, _, _ = queued(t, send)
	other, _ := NewSealer(string(randomText(t)))
	d.Sealer = other
	if _, err := d.RunOnce(t.Context()); err != nil || len(send.requests) != 0 || !strings.Contains(store.deliveries[0].Error, "cannot be read") {
		t.Errorf("%v, %d requests, %+v", err, len(send.requests), store.deliveries[0].Delivery)
	}

	d.Store.(*memoryStore).failWith = errors.New("down")
	if _, err := d.RunOnce(t.Context()); err == nil {
		t.Error("a store that fails to claim was not reported")
	}
	d.Store.(*memoryStore).failWith = nil
	d.Store.(*memoryStore).finishErr = errors.New("down")
	store.deliveries[0].NextAttemptAt = time.Time{}
	if _, err := d.RunOnce(t.Context()); err != nil {
		t.Errorf("a result that cannot be recorded is logged, not raised: %v", err)
	}
}

func TestTheDispatcherRunsUntilStoppedAndForgetsOldDeliveries(t *testing.T) {
	send := &sender{answer: ok}
	d, store, c, _ := queued(t, send)
	old := &Job{Delivery: Delivery{ID: "old", Status: Delivered, AttemptedAt: c.now.Add(-60 * 24 * time.Hour)}}
	store.deliveries = append(store.deliveries, old)
	d.Now = nil // the real clock
	stop := d.Start(t.Context(), time.Millisecond)
	deadline := time.Now().Add(5 * time.Second)
	for {
		store.mu.Lock()
		done := store.deliveries[0].Status == Delivered && len(store.deliveries) == 1
		store.mu.Unlock()
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the queue was not sent, or the old delivery kept")
		}
		time.Sleep(time.Millisecond)
	}
	stop()
	// Errors of a round and of the pruning are logged, and the loop goes on.
	store.failWith = errors.New("down")
	stop = d.Start(t.Context(), time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	stop()
}

// Spec: ADR 0101: an operator may keep every delivery.
func TestDeliveriesMayBeKeptForever(t *testing.T) {
	d, store, c, _ := queued(t, &sender{answer: ok})
	store.deliveries = []*Job{{Delivery: Delivery{ID: "old", Status: Delivered, AttemptedAt: c.now.AddDate(-20, 0, 0)}}}
	d.Retention = KeepForever
	d.prune(t.Context(), c.now)
	if len(store.deliveries) != 1 {
		t.Error("the delivery was forgotten")
	}
	d.Retention = time.Hour
	d.prune(t.Context(), c.now)
	if len(store.deliveries) != 0 {
		t.Error("the delivery was kept past its retention")
	}
}
