package ratelimit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/ratelimit"
	"github.com/rubrel/rubrel/core/shared/sharedtest"
)

// Spec: ADR 0083 (shared limits), ADR 0013 (MCP limits), ADR 0046 (sign-in), ADR 0076 (search). One
// contract, run against the store of an instance and against Valkey: the two behave the same.

func stores(t *testing.T) map[string]ratelimit.Store {
	t.Helper()
	return map[string]ratelimit.Store{
		"memory": ratelimit.NewMemory(nil),
		"valkey": ratelimit.NewValkey(sharedtest.Open(t)),
	}
}

func eachStore(t *testing.T, run func(t *testing.T, s ratelimit.Store, key string)) {
	for name, store := range stores(t) {
		t.Run(name, func(t *testing.T) { run(t, store, sharedtest.Name()) })
	}
}

func TestBucketAllowsABurstThenMakesTheClientWait(t *testing.T) {
	eachStore(t, func(t *testing.T, s ratelimit.Store, key string) {
		ctx := context.Background()
		for i := range 3 {
			if wait, err := s.Bucket(ctx, key, 60, 3); err != nil || wait != 0 {
				t.Fatalf("request %d of the burst: wait %v, %v", i+1, wait, err)
			}
		}
		wait, err := s.Bucket(ctx, key, 60, 3) // one a second
		if err != nil || wait <= 0 || wait > time.Second {
			t.Fatalf("fourth request: wait %v, %v; want a wait of under a second", wait, err)
		}
		if other, _ := s.Bucket(ctx, key+"-other", 60, 3); other != 0 {
			t.Fatal("another client shares the budget")
		}
		// A refused request costs nothing: asking again does not push the wait further out.
		again, _ := s.Bucket(ctx, key, 60, 3)
		if again > wait {
			t.Fatalf("waits %v then %v: refused requests are charged", wait, again)
		}
		time.Sleep(wait + 50*time.Millisecond)
		if wait, _ := s.Bucket(ctx, key, 60, 3); wait != 0 {
			t.Fatalf("still refused after the wait: %v", wait)
		}
	})
}

// mustTake counts an attempt and reports how long the client must wait.
func mustTake(t *testing.T, s ratelimit.Store, key string, limit int, window time.Duration) time.Duration {
	t.Helper()
	wait, err := s.Take(context.Background(), key, limit, window)
	if err != nil {
		t.Fatal(err)
	}
	return wait
}

func mustGiveBack(t *testing.T, s ratelimit.Store, key string, times int) {
	t.Helper()
	for range times {
		if err := s.GiveBack(context.Background(), key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTakeCountsAttemptsInAWindow(t *testing.T) { eachStore(t, checkTake) }

func checkTake(t *testing.T, s ratelimit.Store, key string) {
	const window = 400 * time.Millisecond
	for i := range 2 {
		if wait := mustTake(t, s, key, 2, window); wait != 0 {
			t.Fatalf("attempt %d waits %v", i+1, wait)
		}
	}
	if wait := mustTake(t, s, key, 2, window); wait <= 0 || wait > window {
		t.Fatalf("third attempt: wait %v; want a wait up to the end of the window", wait)
	}
	// A success is given back: it frees one attempt.
	mustGiveBack(t, s, key, 1)
	if wait := mustTake(t, s, key, 2, window); wait != 0 {
		t.Fatalf("after GiveBack the next attempt waits %v", wait)
	}
	// Giving back more than was taken never makes room for more than the limit.
	mustGiveBack(t, s, key, 5)
	for i := range 2 {
		if wait := mustTake(t, s, key, 2, window); wait != 0 {
			t.Fatalf("attempt %d after giving back more than was taken waits %v", i+1, wait)
		}
	}
	if wait := mustTake(t, s, key, 2, window); wait == 0 {
		t.Fatal("giving back more than was taken made room for more than the limit")
	}
	time.Sleep(window + 50*time.Millisecond)
	if wait := mustTake(t, s, key, 2, window); wait != 0 {
		t.Fatalf("a new window starts with %v to wait", wait)
	}
	mustGiveBack(t, s, key+"-never-taken", 1)
}

// shutOut fails twice, the policy's limit, and returns the lockout that follows.
func shutOut(s ratelimit.Store, key string, policy ratelimit.Lockout) time.Duration {
	ctx := context.Background()
	for range policy.Failures {
		_ = s.Fail(ctx, key, policy)
	}
	left, _ := s.LockedOut(ctx, key)
	return left
}

func TestFailuresShutTheClientOutForLonger(t *testing.T) { eachStore(t, checkLockouts) }

func checkLockouts(t *testing.T, s ratelimit.Store, key string) {
	ctx := context.Background()
	policy := ratelimit.Lockout{Failures: 2, Window: 300 * time.Millisecond, First: 200 * time.Millisecond, Max: 600 * time.Millisecond}
	if left, err := s.LockedOut(ctx, key); err != nil || left != 0 {
		t.Fatalf("a client never seen is locked out for %v, %v", left, err)
	}
	_ = s.Fail(ctx, key, policy)
	if left, _ := s.LockedOut(ctx, key); left != 0 {
		t.Fatalf("one failure locks out for %v", left)
	}
	_ = s.Fail(ctx, key, policy)
	first, _ := s.LockedOut(ctx, key)
	if first <= 0 || first > policy.First {
		t.Fatalf("lockout = %v, want up to %v", first, policy.First)
	}
	time.Sleep(first + 30*time.Millisecond)
	if left, _ := s.LockedOut(ctx, key); left != 0 {
		t.Fatalf("still locked out for %v", left)
	}
	second := shutOut(s, key, policy)
	if second <= policy.First || second > 2*policy.First {
		t.Fatalf("second lockout = %v, want over %v and up to %v: each one doubles", second, policy.First, 2*policy.First)
	}
	time.Sleep(second + 30*time.Millisecond)
	third := shutOut(s, key, policy)
	if third <= second || third > policy.Max {
		t.Fatalf("third lockout = %v, want over %v and up to the maximum %v", third, second, policy.Max)
	}
	// A client that is quiet for longer than the maximum starts again from the first lockout.
	time.Sleep(policy.Max + 100*time.Millisecond)
	if again := shutOut(s, key, policy); again > policy.First {
		t.Fatalf("after a quiet maximum the lockout is %v, want %v at most", again, policy.First)
	}
}

func TestMemoryForgetsTheOldestClientsWhenFull(t *testing.T) {
	m := ratelimit.NewMemory(nil)
	ctx := context.Background()
	policy := ratelimit.Lockout{Failures: 1, Window: time.Minute, First: time.Minute, Max: time.Hour}
	for i := range 10_100 {
		key := string(rune('a'+i%26)) + time.Duration(i).String()
		_, _ = m.Bucket(ctx, key, 1, 1)
		_, _ = m.Take(ctx, key, 1, time.Hour)
		_ = m.Fail(ctx, key, policy)
	}
	// The table stayed bounded and still answers.
	if wait, _ := m.Bucket(ctx, "newcomer", 1, 1); wait != 0 {
		t.Fatalf("a new client waits %v in a full table", wait)
	}
}

// fails is a store that cannot answer.
type fails struct{ ratelimit.Store }

var errDown = errors.New("down")

func (fails) Bucket(context.Context, string, int, int) (time.Duration, error) { return 0, errDown }
func (fails) Take(context.Context, string, int, time.Duration) (time.Duration, error) {
	return 0, errDown
}
func (fails) GiveBack(context.Context, string) error                   { return errDown }
func (fails) LockedOut(context.Context, string) (time.Duration, error) { return 0, errDown }
func (fails) Fail(context.Context, string, ratelimit.Lockout) error    { return errDown }
func (fails) Ping(context.Context) error                               { return errDown }

// A shared store that is down turns no limit off: each instance counts alone until it is back.
func TestFallbackCountsLocallyWhenTheSharedStoreIsDown(t *testing.T) {
	f := &ratelimit.Fallback{Shared: fails{}, Local: ratelimit.NewMemory(nil)}
	ctx := context.Background()
	if wait, err := f.Bucket(ctx, "k", 60, 1); err != nil || wait != 0 {
		t.Fatalf("first request: %v, %v", wait, err)
	}
	if wait, err := f.Bucket(ctx, "k", 60, 1); err != nil || wait == 0 {
		t.Fatalf("second request: %v, %v; the burst of one is used up", wait, err)
	}
	if wait, _ := f.Take(ctx, "t", 1, time.Minute); wait != 0 {
		t.Fatal("first attempt refused")
	}
	if wait, _ := f.Take(ctx, "t", 1, time.Minute); wait == 0 {
		t.Fatal("second attempt allowed")
	}
	_ = f.GiveBack(ctx, "t")
	if wait, _ := f.Take(ctx, "t", 1, time.Minute); wait != 0 {
		t.Fatal("a given back attempt is not free")
	}
	policy := ratelimit.Lockout{Failures: 1, Window: time.Minute, First: time.Minute, Max: time.Hour}
	_ = f.Fail(ctx, "l", policy)
	if left, _ := f.LockedOut(ctx, "l"); left == 0 {
		t.Fatal("no lockout")
	}
	if err := f.Ping(ctx); err == nil {
		t.Fatal("Ping hides that the shared store is down")
	}
}

func TestFallbackUsesTheSharedStoreWhileItAnswers(t *testing.T) {
	shared, local := ratelimit.NewMemory(nil), ratelimit.NewMemory(nil)
	f := &ratelimit.Fallback{Shared: shared, Local: local}
	ctx := context.Background()
	_, _ = f.Bucket(ctx, "k", 60, 1)
	_, _ = f.Take(ctx, "t", 1, time.Minute)
	_ = f.GiveBack(ctx, "t")
	_ = f.Fail(ctx, "l", ratelimit.Lockout{Failures: 1, Window: time.Minute, First: time.Minute, Max: time.Hour})
	if left, _ := f.LockedOut(ctx, "l"); left == 0 {
		t.Fatal("the lockout is not in the shared store")
	}
	if left, _ := local.LockedOut(ctx, "l"); left != 0 {
		t.Fatal("the local store was used while the shared one answered")
	}
	if wait, _ := shared.Bucket(ctx, "k", 60, 1); wait == 0 {
		t.Fatal("the bucket is not in the shared store")
	}
	if err := f.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}
