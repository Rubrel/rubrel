package main

import (
	"context"
	"net/http"
	"runtime/debug"
	"runtime/metrics"
	"sync/atomic"
	"time"

	"github.com/rubrel/rubrel/core/foundation"
)

// defaultMemoryLimit is the soft limit on what the Go runtime holds (ADR 0058). Without one, the heap
// grows to twice what is live whatever the machine has, and a full page cache takes the binary past
// the 150 MB of the specification.
const defaultMemoryLimit = 128 << 20

// limitMemory sets the default limit, unless GOMEMLIMIT is set: the runtime has then already read the
// operator's own value, `off` included. The limit is soft: past it the collector runs more often, and
// no allocation fails.
func limitMemory(getenv func(string) string) {
	if getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(defaultMemoryLimit)
	}
}

// The page cache of the process takes at most three eighths of the memory limit, which is its default of 48 MiB
// at the default limit: with a lower GOMEMLIMIT, a full cache would leave the collector no room to work in.
const (
	defaultPageCache = 48 << 20
	leastPageCache   = 8 << 20
)

// pageCacheBytes is the budget of the page cache under the limit in force.
func pageCacheBytes() int64 {
	limit := debug.SetMemoryLimit(-1) // a negative limit changes nothing and returns the current one
	return min(defaultPageCache, max(leastPageCache, limit/8*3))
}

// Once the server is quiet, the memory the runtime freed but kept for later goes back to the system (ADR 0101):
// after a burst of API requests it would otherwise stay resident for good, up to the limit.
const (
	quietEvery = time.Minute
	// quietRequests is how many requests in quietEvery still make a quiet server: monitors and crawlers
	// never leave one alone.
	quietRequests = 60
	// worthReleasing spares a collection that would give back little.
	worthReleasing = 16 << 20
)

// idleMemory gives memory back when few requests come.
type idleMemory struct {
	requests atomic.Int64
	// free is the memory the runtime holds and does not use; release gives it back.
	free    func() uint64
	release func()
}

func newIdleMemory() *idleMemory { return &idleMemory{free: freeMemory, release: debug.FreeOSMemory} }

// count counts the requests of h.
func (m *idleMemory) count(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.requests.Add(1)
		h.ServeHTTP(w, r)
	})
}

func (m *idleMemory) tick() foundation.Tick {
	return foundation.Tick{Name: "idle-memory", Every: quietEvery, Run: func(context.Context) error {
		if m.requests.Swap(0) <= quietRequests && m.free() >= worthReleasing {
			m.release()
		}
		return nil
	}}
}

// freeMemory reads one counter of the runtime, which stops nothing.
func freeMemory() uint64 {
	sample := []metrics.Sample{{Name: "/memory/classes/heap/free:bytes"}}
	metrics.Read(sample)
	return sample[0].Value.Uint64()
}
