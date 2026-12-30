package main

import (
	"math"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"testing"
)

// Spec: Vision-and-functional.md, non-functional requirements, Footprint (idle memory < 150 MB); ADR-0058.
func TestTheDefaultMemoryLimitYieldsToTheOperators(t *testing.T) {
	before := debug.SetMemoryLimit(math.MaxInt64)
	defer debug.SetMemoryLimit(before)

	limitMemory(env(map[string]string{"GOMEMLIMIT": "off"}))
	if got := debug.SetMemoryLimit(-1); got != math.MaxInt64 {
		t.Errorf("GOMEMLIMIT set: the limit changed to %d", got)
	}
	limitMemory(env(nil))
	if got := debug.SetMemoryLimit(-1); got != defaultMemoryLimit {
		t.Errorf("GOMEMLIMIT unset: limit %d, want %d", got, defaultMemoryLimit)
	}
}

// Spec: ADR 0101: the page cache leaves the collector room under a lower GOMEMLIMIT, and keeps its default otherwise.
func TestThePageCacheFollowsTheMemoryLimit(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(before)
	for limit, want := range map[int64]int64{
		math.MaxInt64: 48 << 20, defaultMemoryLimit: 48 << 20, 64 << 20: 24 << 20, 1 << 20: 8 << 20,
	} {
		debug.SetMemoryLimit(limit)
		if got := pageCacheBytes(); got != want {
			t.Errorf("limit %d: page cache of %d, want %d", limit, got, want)
		}
	}
}

// Spec: ADR 0101: memory goes back to the system once the server is quiet, and only when it is worth it.
func TestAQuietServerGivesMemoryBack(t *testing.T) {
	if freeMemory() > 1<<40 {
		t.Error("the free memory of the runtime is not a size")
	}
	var free uint64 = worthReleasing
	released := 0
	m := newIdleMemory()
	m.free, m.release = func() uint64 { return free }, func() { released++ }
	served := 0
	h := m.count(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { served++ }))
	minute := func(requests int) int {
		t.Helper()
		released = 0
		for range requests {
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		}
		if err := m.tick().Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		return released
	}
	if n := minute(quietRequests + 1); n != 0 || served != quietRequests+1 {
		t.Errorf("busy: released %d times, %d requests served", n, served)
	}
	if n := minute(quietRequests); n != 1 {
		t.Errorf("quiet: released %d times", n)
	}
	free = worthReleasing - 1
	if n := minute(0); n != 0 {
		t.Errorf("little to give back: released %d times", n)
	}
}
