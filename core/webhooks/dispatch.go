package webhooks

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/outbound"
)

// Sender sends a request; *outbound.Client does, and is the only one that should.
type Sender interface {
	Do(ctx context.Context, r outbound.Request) (outbound.Response, error)
}

// Attempts is how many times an event is sent before it is given up, over about a day.
const Attempts = 8

// Delay is how long to wait after the nth failed attempt: 30 seconds, then four times as long each time,
// up to six hours. A tenth of it is drawn at random so that the receivers of many events, coming back
// from an outage, are not all hit at the same second.
func Delay(attempt int, jitter float64) time.Duration {
	d := 30 * time.Second
	for i := 1; i < attempt && d < 6*time.Hour; i++ {
		d *= 4
	}
	d = min(d, 6*time.Hour)
	return d + time.Duration(float64(d)*0.1*jitter)
}

// Dispatcher sends the queued deliveries.
type Dispatcher struct {
	Store  Store
	Sealer Sealer
	Sender Sender
	Now    func() time.Time
	// Batch is how many deliveries one round takes, and Lease how long a round keeps them from the
	// other instances: a crash gives them back.
	Batch int
	Lease time.Duration
	// Retention is how long finished deliveries stay in the log: 30 days by default, or KeepForever.
	Retention time.Duration
}

const (
	defaultBatch = 16
	defaultLease = 2 * time.Minute
	// KeepForever is a Retention that forgets nothing.
	KeepForever time.Duration = -1

	defaultRetention = 30 * 24 * time.Hour
	parallel         = 8
)

func (d *Dispatcher) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// RunOnce sends what is due and returns how many deliveries it attempted.
func (d *Dispatcher) RunOnce(ctx context.Context) (int, error) {
	batch, lease := d.Batch, d.Lease
	if batch <= 0 {
		batch = defaultBatch
	}
	if lease <= 0 {
		lease = defaultLease
	}
	jobs, err := d.Store.Claim(ctx, d.now(), lease, batch)
	if err != nil {
		return 0, err
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallel)
	for _, job := range jobs {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			d.deliver(ctx, job)
		}()
	}
	wg.Wait()
	return len(jobs), nil
}

func (d *Dispatcher) deliver(ctx context.Context, job Job) {
	result := d.attempt(ctx, job)
	// The writer is the process: a stop in the middle still records what happened.
	if err := d.Store.Finish(context.WithoutCancel(ctx), job.ID, result); err != nil {
		slog.Error("webhook delivery not recorded", "delivery", job.ID, "error", err)
	}
}

// attempt sends one delivery and says how it ended.
func (d *Dispatcher) attempt(ctx context.Context, job Job) Result {
	start := d.now()
	status, why := d.send(ctx, job, start)
	r := Result{At: start, Status: status, Duration: d.now().Sub(start), Error: why, State: Delivered}
	switch {
	case why == "":
	case job.Attempts >= Attempts:
		r.State = Failed
	default:
		r.State, r.Next = Pending, start.Add(Delay(job.Attempts, rand.Float64())) //nolint:gosec // G404: jitter spreads retries, it protects nothing
	}
	return r
}

func (d *Dispatcher) send(ctx context.Context, job Job, at time.Time) (status int, why string) {
	secret, err := d.Sealer.Open(job.Sealed)
	if err != nil {
		return 0, err.Error()
	}
	res, err := d.Sender.Do(ctx, outbound.Request{Method: http.MethodPost, URL: job.URL, Body: job.Body, Header: http.Header{
		"Content-Type":  {"application/json"},
		"User-Agent":    {"Rubrel-Webhooks/1"},
		EventHeader:     {string(job.Event)},
		DeliveryHeader:  {job.ID},
		AttemptHeader:   {strconv.Itoa(job.Attempts)},
		SignatureHeader: {Sign(string(secret), at, job.Body)},
	}})
	switch {
	case err != nil:
		return 0, reason(err)
	case res.Status < 200 || res.Status > 299:
		return res.Status, "the receiver answered " + strconv.Itoa(res.Status)
	}
	return res.Status, ""
}

// reason says why a request failed in words that hold no URL, which may carry the receiver's secret.
func reason(err error) string {
	var failed *url.Error
	if errors.As(err, &failed) {
		err = failed.Err
	}
	switch {
	case errors.Is(err, outbound.ErrBlocked):
		return "the address is not allowed: it is internal"
	case errors.Is(err, outbound.ErrPolicy):
		return "the URL is not allowed"
	case errors.Is(err, context.DeadlineExceeded):
		return "the receiver did not answer in time"
	}
	text := err.Error()
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}

// Start sends the queue every interval, and forgets old deliveries, until the returned function is
// called, which waits for the round under way. Several instances can run it: each takes what the
// others have not.
func (d *Dispatcher) Start(ctx context.Context, interval time.Duration) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		lastPrune := time.Time{}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			if _, err := d.RunOnce(ctx); err != nil && ctx.Err() == nil {
				slog.Error("webhook deliveries", "error", err)
			}
			if now := d.now(); now.Sub(lastPrune) > time.Hour {
				lastPrune = now
				d.prune(ctx, now)
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (d *Dispatcher) prune(ctx context.Context, now time.Time) {
	retention := d.Retention
	if retention == KeepForever {
		return
	}
	if retention <= 0 {
		retention = defaultRetention
	}
	if _, err := d.Store.Prune(ctx, now.Add(-retention)); err != nil && ctx.Err() == nil {
		slog.Error("webhook log not pruned", "error", err)
	}
}
