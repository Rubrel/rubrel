package main

import (
	"math"
	"runtime/debug"
	"testing"
)

// Spec: ADR-0058 (the server's default memory limit).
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
