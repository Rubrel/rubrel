package pagecache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/shared"
	"github.com/rubrel/rubrel/core/shared/sharedtest"
)

// Spec: ADR 0012 (tags, soft and hard TTL, stampede, purge after commit), ADR 0083 (shared by instances).
// One contract, run against the cache of one instance and against Valkey.

const (
	soft = 300 * time.Millisecond
	hard = 1500 * time.Millisecond
)

// setter stores an item as a finished rebuild does.
type setter interface {
	Store
	set(t *testing.T, key string, item Item)
}

type memoryStore struct{ *Cache }

func (m memoryStore) set(_ *testing.T, key string, item Item) { m.Set(key, item) }

type valkeyStore struct{ *Valkey }

func (v valkeyStore) set(t *testing.T, key string, item Item) {
	t.Helper()
	v.setUnlessPurged(t.Context(), key, item, mustEpoch(t, v.Valkey))
}

func mustEpoch(t *testing.T, v *Valkey) int64 {
	t.Helper()
	n, err := v.readEpoch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func eachStore(t *testing.T, run func(t *testing.T, s setter)) {
	t.Run("memory", func(t *testing.T) {
		run(t, memoryStore{New(Config{SoftTTL: soft, HardTTL: hard})})
	})
	t.Run("valkey", func(t *testing.T) {
		conn := sharedtest.Open(t)
		prefix := "test:" + sharedtest.Name() + ":"
		run(t, valkeyStore{NewValkey(conn, ValkeyConfig{Config: Config{SoftTTL: soft, HardTTL: hard}, Prefix: prefix})})
	})
}

func TestStoresKeepEveryFieldOfAPage(t *testing.T) {
	eachStore(t, func(t *testing.T, s setter) {
		if _, st := s.Get("k"); st != Miss {
			t.Fatal("an empty cache has a page")
		}
		want := Item{Status: 301, ContentType: "text/plain; charset=utf-8", Location: "/new", Body: []byte("a body\x00with bytes"), Tags: []string{"entry:1", "collection:posts"}}
		s.set(t, "k", want)
		got, st := s.Get("k")
		if st != Fresh || got.Status != want.Status || got.ContentType != want.ContentType || got.Location != want.Location ||
			string(got.Body) != string(want.Body) || len(got.Tags) != 2 || got.Tags[0] != "entry:1" {
			t.Fatalf("got %v %+v, want %+v", st, got, want)
		}
		s.set(t, "empty", Item{})
		if _, st := s.Get("empty"); st != Fresh {
			t.Fatal("an empty page is lost")
		}
	})
}

func TestStoresServeStaleThenForget(t *testing.T) {
	eachStore(t, func(t *testing.T, s setter) {
		s.set(t, "k", item("a", "entry:1"))
		time.Sleep(soft + 100*time.Millisecond)
		if it, st := s.Get("k"); st != Stale || string(it.Body) != "a" {
			t.Fatalf("after the soft TTL: %v", st)
		}
		time.Sleep(hard - soft)
		if _, st := s.Get("k"); st != Miss {
			t.Fatalf("after the hard TTL: %v", st)
		}
	})
}

func TestStoresPurgeByTagWhateverTheAge(t *testing.T) {
	eachStore(t, func(t *testing.T, s setter) {
		s.set(t, "a", item("a", "entry:1", "collection:posts"))
		s.set(t, "b", item("b", "entry:2", "collection:posts"))
		s.set(t, "c", item("c", "entry:3"))
		time.Sleep(soft + 50*time.Millisecond) // stale items are purged too
		if n := s.Purge("entry:1", "entry:3"); n != 2 {
			t.Fatalf("purged %d, want 2", n)
		}
		for key, want := range map[string]State{"a": Miss, "b": Stale, "c": Miss} {
			if _, st := s.Get(key); st != want {
				t.Errorf("%s: %v, want %v", key, st, want)
			}
		}
		if n := s.Purge("collection:posts"); n != 1 {
			t.Fatalf("purged %d by the collection, want 1: the purged page was already out of it", n)
		}
		if n := s.Purge(); n != 0 {
			t.Fatalf("no tag purged %d", n)
		}
		if n := s.Purge("never-used"); n != 0 {
			t.Fatalf("an unused tag purged %d", n)
		}
	})
}

func TestStoresRebuildAPageOnceAtATime(t *testing.T) {
	eachStore(t, func(t *testing.T, s setter) {
		var calls atomic.Int32
		release := make(chan struct{})
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				it, err := s.Build(t.Context(), "k", func(context.Context) (Item, error) {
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
		if _, st := s.Get("k"); st != Fresh {
			t.Error("the page was not kept")
		}
	})
}

func TestStoresDoNotKeepFailedPurgedOrUncacheableRebuilds(t *testing.T) {
	eachStore(t, func(t *testing.T, s setter) {
		boom := errors.New("boom")
		if _, err := s.Build(t.Context(), "k", func(context.Context) (Item, error) { return Item{}, boom }); !errors.Is(err, boom) {
			t.Fatal(err)
		}
		if _, st := s.Get("k"); st != Miss {
			t.Error("a failure is kept")
		}
		// A purge that lands during the rebuild means the page may already be stale: serve it, never keep it.
		it, err := s.Build(t.Context(), "k", func(context.Context) (Item, error) {
			s.Purge("entry:1")
			return item("old", "entry:1"), nil
		})
		if err != nil || string(it.Body) != "old" {
			t.Fatal(it, err)
		}
		if _, st := s.Get("k"); st != Miss {
			t.Error("kept a page built before a purge")
		}
		s.set(t, "k", item("old", "entry:1"))
		it, err = s.Build(t.Context(), "k", func(context.Context) (Item, error) {
			return Item{Status: 404, Body: []byte("gone"), Uncacheable: true}, nil
		})
		if err != nil || it.Status != 404 {
			t.Fatal(it, err)
		}
		if _, st := s.Get("k"); st != Miss {
			t.Error("the old page is still there after an uncacheable rebuild")
		}
	})
}

func TestStoresWaitingBuildersGiveUpWhenTheirContextEnds(t *testing.T) {
	eachStore(t, func(t *testing.T, s setter) {
		started, release := make(chan struct{}), make(chan struct{})
		go func() {
			_, _ = s.Build(t.Context(), "k", func(context.Context) (Item, error) {
				close(started)
				<-release
				return item("x"), nil
			})
		}()
		<-started
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		if _, err := s.Build(ctx, "k", func(context.Context) (Item, error) { return Item{}, nil }); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%v", err)
		}
		close(release)
	})
}

// Two instances on one server: a page rendered by one is served by the other, and a purge on either
// removes it for both, a rebuild that was running on the other included.
func TestInstancesShareThePagesAndThePurges(t *testing.T) {
	conn := sharedtest.Open(t)
	cfg := ValkeyConfig{Config: Config{SoftTTL: soft, HardTTL: hard}, Prefix: "test:" + sharedtest.Name() + ":"}
	a, b := NewValkey(conn, cfg), NewValkey(conn, cfg)
	if _, err := a.Build(t.Context(), "k", func(context.Context) (Item, error) { return item("from a", "entry:1"), nil }); err != nil {
		t.Fatal(err)
	}
	if it, st := b.Get("k"); st != Fresh || string(it.Body) != "from a" {
		t.Fatalf("the other instance sees %v %v", st, it)
	}
	building, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		_, _ = b.Build(t.Context(), "slow", func(context.Context) (Item, error) {
			close(building)
			<-release
			return item("slow", "entry:1"), nil
		})
	}()
	<-building
	if n := a.Purge("entry:1"); n != 1 {
		t.Fatalf("purged %d, want 1", n)
	}
	close(release)
	<-done
	for _, key := range []string{"k", "slow"} {
		if _, st := b.Get(key); st != Miss {
			t.Errorf("%s survived a purge made by the other instance: %v", key, st)
		}
	}
	if s := a.Stats(); s.Purged != 1 || s.Rebuilds != 1 {
		t.Errorf("stats %+v", s)
	}
	if s := b.Stats(); s.Hits != 1 || s.Misses != 2 {
		t.Errorf("stats %+v", s)
	}
}

// A Valkey that does not answer costs the cache, never the page.
func TestAServerThatIsDownIsAMiss(t *testing.T) {
	conn, err := shared.Open(t.Context(), sharedtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	v := NewValkey(conn, ValkeyConfig{Prefix: "test:" + sharedtest.Name() + ":"})
	conn.Close()
	if _, st := v.Get("k"); st != Miss {
		t.Fatalf("Get = %v", st)
	}
	it, err := v.Build(t.Context(), "k", func(context.Context) (Item, error) { return item("rendered"), nil })
	if err != nil || string(it.Body) != "rendered" {
		t.Fatalf("Build = %v %v", it, err)
	}
	v.Remove(t.Context(), "k")
	if n := v.Purge("entry:1"); n != 0 {
		t.Fatalf("Purge = %d", n)
	}
}

func TestStoredPagesAreReadBack(t *testing.T) {
	for _, it := range []Item{
		{}, item("body", "a", "b"), {Status: 302, Location: "/x"}, {ContentType: "text/html", Body: make([]byte, 100_000)},
	} {
		got, err := decode(encode(it))
		if err != nil || got.Status != it.Status || got.Location != it.Location || len(got.Body) != len(it.Body) || len(got.Tags) != len(it.Tags) {
			t.Errorf("%+v became %+v, %v", it, got, err)
		}
	}
	whole := encode(item("body", "tag-one", "tag-two"))
	for n := range len(whole) - len("body") {
		if _, err := decode(whole[:n]); err == nil {
			t.Fatalf("a page cut at %d bytes is read", n)
		}
	}
	for _, bad := range [][]byte{nil, {0xff}, {1, 200}, {1, 0, 200, 1}, {1, 0, 0, 99}} {
		if _, err := decode(bad); err == nil {
			t.Errorf("%v is read", bad)
		}
	}
}
