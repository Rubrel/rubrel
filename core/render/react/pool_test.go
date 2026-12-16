package react

import (
	"sync"
	"testing"
	"time"
)

// Spec: ADR-0039. Renders take processes from the pool while others give them back: giving one back
// must never wait for a process that a render has just taken, or the pool stops for good.
func TestGivingAProcessBackNeverBlocksWhileOthersTakeOne(t *testing.T) {
	const processes, renders = 4, 20_000
	e := &Engine{idle: make(chan *process, processes*4)}
	for range processes {
		e.release(&process{done: make(chan struct{})})
	}
	var workers sync.WaitGroup
	for range processes {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range renders {
				e.release(<-e.idle)
			}
		}()
	}
	finished := make(chan struct{})
	go func() {
		workers.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(30 * time.Second):
		t.Fatal("the pool is deadlocked")
	}
}
