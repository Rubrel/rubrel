package pagecache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Spec: ADR-0012 (tags, soft and hard TTL, stampede, purge after commit).

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func item(body string, tags ...string) Item {
	return Item{Status: 200, ContentType: "text/html", Body: []byte(body), Tags: tags}
}

func TestSoftAndHardTTL(t *testing.T) {
	clk := &clock{time.Unix(0, 0)}
	c := New(Config{SoftTTL: time.Minute, HardTTL: time.Hour, Now: clk.Now})
	if _, st := c.Get("k"); st != Miss {
		t.Fatal("empty")
	}
	c.Set("k", item("a", "entry:1"))
	if it, st := c.Get("k"); st != Fresh || string(it.Body) != "a" {
		t.Errorf("fresh: %v", st)
	}
	clk.now = clk.now.Add(2 * time.Minute)
	if _, st := c.Get("k"); st != Stale {
		t.Errorf("stale: %v", st)
	}
	clk.now = clk.now.Add(time.Hour)
	if _, st := c.Get("k"); st != Miss || c.Stats().Items != 0 {
		t.Errorf("hard TTL: %v %+v", st, c.Stats())
	}
	if s := c.Stats(); s.Hits != 1 || s.StaleHits != 1 || s.Misses != 2 {
		t.Errorf("stats %+v", s)
	}
}

func TestPurgeRemovesByTagWhateverTheAge(t *testing.T) {
	c := New(Config{})
	c.Set("a", item("1", "entry:1", "collection:blog"))
	c.Set("b", item("2", "entry:2", "collection:blog"))
	c.Set("c", item("3", "entry:3"))
	if n := c.Purge("entry:1"); n != 1 {
		t.Errorf("one tag: %d", n)
	}
	if _, st := c.Get("a"); st != Miss {
		t.Error("a purged")
	}
	if n := c.Purge("collection:blog", "entry:3", "nothing"); n != 2 {
		t.Errorf("several tags: %d", n)
	}
	if s := c.Stats(); s.Items != 0 || s.Bytes != 0 || s.Purged != 3 {
		t.Errorf("%+v", s)
	}
}

func TestTheLeastRecentlyUsedLeaveFirstAndHugeItemsAreNotStored(t *testing.T) {
	c := New(Config{MaxBytes: 1000}) // room for two of these items
	c.Set("a", item(string(make([]byte, 100))))
	c.Set("b", item(string(make([]byte, 100))))
	c.Get("a") // a is now more recent than b
	c.Set("c", item(string(make([]byte, 100))))
	if _, st := c.Get("b"); st != Miss {
		t.Error("b was the least recently used")
	}
	if _, st := c.Get("a"); st == Miss {
		t.Error("a stays")
	}
	c.Set("huge", item(string(make([]byte, 1000))))
	if _, st := c.Get("huge"); st != Miss {
		t.Error("an item larger than the cache is not stored")
	}
	c.Set("a", item("replaced", "t"))
	if it, _ := c.Get("a"); string(it.Body) != "replaced" {
		t.Error("replace")
	}
}

func TestTheBudgetCountsTagsAndKeysNotOnlyBodies(t *testing.T) {
	c := New(Config{})
	c.Set("key", item("body"))
	bare := c.Stats().Bytes
	c.Set("key", item("body", "entry:1", "collection:blog"))
	if got, want := c.Stats().Bytes-bare, int64(len("entry:1")+len("collection:blog")+2*stringHeader); got != want {
		t.Errorf("tags weigh %d, want %d", got, want)
	}
	if bare <= int64(len("key")+len("body")) {
		t.Errorf("an item weighs more than its strings: %d", bare)
	}
}

func TestOneRequestRebuildsAPage(t *testing.T) {
	c := New(Config{})
	var calls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			it, err := c.Build(t.Context(), "k", func(context.Context) (Item, error) {
				calls.Add(1)
				<-release
				return item("built", "entry:1"), nil
			})
			if err != nil || string(it.Body) != "built" {
				t.Errorf("%v %v", it, err)
			}
		}()
	}
	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Errorf("%d rebuilds", calls.Load())
	}
	if _, st := c.Get("k"); st != Fresh {
		t.Error("stored")
	}
}

func TestAWaiterGivesUpWhenItsContextEnds(t *testing.T) {
	c := New(Config{})
	started, release := make(chan struct{}), make(chan struct{})
	go func() {
		_, _ = c.Build(t.Context(), "k", func(context.Context) (Item, error) {
			close(started)
			<-release
			return item("x"), nil
		})
	}()
	<-started
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Build(ctx, "k", func(context.Context) (Item, error) { return Item{}, nil }); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v", err)
	}
	close(release)
}

func TestFailedAndPurgedRebuildsAreNotStored(t *testing.T) {
	c := New(Config{})
	boom := errors.New("boom")
	if _, err := c.Build(t.Context(), "k", func(context.Context) (Item, error) { return Item{}, boom }); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if _, st := c.Get("k"); st != Miss || c.Stats().RebuildFailures != 1 {
		t.Error("a failure is not stored")
	}
	// A purge that lands during the rebuild means the page may already be stale: serve it, do not keep it.
	it, err := c.Build(t.Context(), "k", func(context.Context) (Item, error) {
		c.Purge("entry:1")
		return item("old", "entry:1"), nil
	})
	if err != nil || string(it.Body) != "old" {
		t.Fatal(it, err)
	}
	if _, st := c.Get("k"); st != Miss {
		t.Error("stored a page built before a purge")
	}
}

func TestAnUncacheableRebuildDropsTheStoredPage(t *testing.T) {
	c := New(Config{})
	c.Set("k", item("old", "entry:1"))
	it, err := c.Build(t.Context(), "k", func(context.Context) (Item, error) {
		return Item{Status: 404, Body: []byte("gone"), Uncacheable: true}, nil
	})
	if err != nil || it.Status != 404 {
		t.Fatal(it, err)
	}
	if _, st := c.Get("k"); st != Miss {
		t.Error("the old page is gone")
	}
	c.Remove("absent")
}
