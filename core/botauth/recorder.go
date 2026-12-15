package botauth

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Sink stores counts of requests, adding to what an hour already holds.
type Sink interface {
	AddTraffic(ctx context.Context, counts []Count) error
}

// maxKinds bounds what the recorder holds between two writes: verified agents are strangers' choice.
const maxKinds = 2_000

type tally struct {
	bucket                         time.Time
	agent, class, decision, reason string
}

// Recorder counts requests in memory and writes the counts every few seconds, so that no request waits
// for the database. What it keeps is counts by hour, agent, class, decision and reason: no address, no
// User-Agent, no path (ADR 0085).
type Recorder struct {
	Sink Sink
	mu   sync.Mutex
	held map[tally]int64
}

// Add counts one request.
func (r *Recorder) Add(now time.Time, agent, class, decision, reason string) {
	k := tally{now.UTC().Truncate(time.Hour), agent, class, decision, reason}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.held == nil {
		r.held = map[tally]int64{}
	}
	if _, known := r.held[k]; !known && len(r.held) >= maxKinds {
		k.agent = "other"
	}
	r.held[k]++
}

// flushTime bounds a write of counts.
const flushTime = 10 * time.Second

// Flush writes what is counted. Counts that cannot be written are lost, and said so: the log is
// statistics, and a database that is down has other things to tell. The write does not stop with the
// context it is asked in: the counts were taken out of memory, and a shutdown is when they matter.
func (r *Recorder) Flush(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTime)
	defer cancel()
	r.mu.Lock()
	held := r.held
	r.held = nil
	r.mu.Unlock()
	if len(held) == 0 {
		return
	}
	counts := make([]Count, 0, len(held))
	for k, n := range held {
		counts = append(counts, Count{Bucket: k.bucket, Agent: k.agent, Class: k.class, Decision: k.decision, Reason: k.reason, Requests: n})
	}
	if err := r.Sink.AddTraffic(ctx, counts); err != nil {
		slog.ErrorContext(ctx, "agent traffic counts lost", "error", err, "kinds", len(counts))
	}
}
