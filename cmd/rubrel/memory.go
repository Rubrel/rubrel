package main

import "runtime/debug"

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
