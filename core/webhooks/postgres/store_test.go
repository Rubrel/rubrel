package postgres

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"errors"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/webhooks"
)

func testStore(t *testing.T) (*Store, *database.Pool) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return New(db), db
}

func line(action string) audit.Event {
	return audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "u1"}, Action: action, Address: netip.MustParseAddr("192.0.2.7"), Detail: json.RawMessage(`{}`)}
}

func sample(name string) webhooks.Webhook {
	w := webhooks.Webhook{Name: name, URL: "https://example.org/" + name, Events: []webhooks.Event{webhooks.EntryPublished, webhooks.MediaDeleted}, Enabled: true}
	w.SecretPrefix = "rbl_whk_abcd" //nolint:gosec // G101: a display prefix, not a credential
	return w
}

func count(t *testing.T, db *database.Pool, query string, args ...any) (n int) {
	t.Helper()
	if err := db.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// ADR 0077: webhooks are stored sealed, each change with its audit line in one transaction.
func TestWebhooksRoundTrip(t *testing.T) {
	s, db := testStore(t)
	ctx := t.Context()
	w, err := s.Create(ctx, sample("build"), []byte("sealed-bytes"), line("webhooks.create"))
	if err != nil || w.ID == "" || w.CreatedAt.IsZero() {
		t.Fatalf("Create() = %+v, %v", w, err)
	}
	if _, err := s.Create(ctx, sample("alpha"), []byte("x"), line("webhooks.create")); err != nil {
		t.Fatal(err)
	}
	all, err := s.Webhooks(ctx)
	if err != nil || len(all) != 2 || all[0].Name != "alpha" || all[1].ID != w.ID || !slices.Equal(all[1].Events, w.Events) {
		t.Fatalf("Webhooks() = %+v, %v", all, err)
	}
	w.Name, w.Collections, w.Enabled = "build 2", []string{"articles"}, false
	updated, err := s.Update(ctx, w, line("webhooks.update"))
	if err != nil || updated.Name != "build 2" || updated.Enabled || !slices.Equal(updated.Collections, []string{"articles"}) || !updated.UpdatedAt.After(w.CreatedAt) {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}
	if err := s.Rotate(ctx, w.ID, "rbl_whk_zzzz", []byte("new-sealed"), line("webhooks.rotate")); err != nil {
		t.Fatal(err)
	}
	var sealed []byte
	if err := db.QueryRow(ctx, `SELECT secret FROM webhooks WHERE id = $1`, w.ID).Scan(&sealed); err != nil || string(sealed) != "new-sealed" {
		t.Fatalf("stored secret %q, %v", sealed, err)
	}
	if got, err := s.Webhook(ctx, w.ID); err != nil || got.SecretPrefix != "rbl_whk_zzzz" {
		t.Fatalf("Webhook() = %+v, %v", got, err)
	}
	if err := s.Delete(ctx, w.ID, line("webhooks.delete")); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, line("webhooks.refused")); err != nil {
		t.Fatal(err)
	}
	checkLines(t, db)
}

// Each change wrote its line, and the migration gave the site administrator the permission.
func checkLines(t *testing.T, db *database.Pool) {
	t.Helper()
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action LIKE 'webhooks.%'`); n != 6 {
		t.Errorf("%d audit lines, want 6 (two creations, update, rotation, deletion, refusal)", n)
	}
	if n := count(t, db, `SELECT count(*) FROM permissions p JOIN roles r ON r.id = p.role_id WHERE p.permission = 'webhooks.manage' AND r.handle = 'site_admin'`); n != 1 {
		t.Error("the site administrator does not hold webhooks.manage")
	}
}

// A webhook that does not exist is not found, whatever is asked, and a failed change leaves no line.
func TestWhatDoesNotExistIsNotFound(t *testing.T) {
	s, db := testStore(t)
	ctx := t.Context()
	for _, missing := range []string{"00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		gone := webhooks.Webhook{ID: missing, Name: "x", URL: "u", Events: []webhooks.Event{webhooks.Ping}}
		_, getting := s.Webhook(ctx, missing)
		_, updating := s.Update(ctx, gone, line("webhooks.update"))
		rotating := s.Rotate(ctx, missing, "p", nil, line("webhooks.rotate"))
		deleting := s.Delete(ctx, missing, line("webhooks.delete"))
		for name, err := range map[string]error{"get": getting, "update": updating, "rotate": rotating, "delete": deleting} {
			if !errors.Is(err, permission.ErrNotFound) {
				t.Errorf("%s(%s) = %v", name, missing, err)
			}
		}
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action LIKE 'webhooks.%'`); n != 0 {
		t.Errorf("%d lines for changes that failed", n)
	}
}

// queue is a store with three webhooks: one for every collection, one for articles, one that is off.
type queue struct {
	s                  *Store
	db                 *database.Pool
	all, articles, off webhooks.Webhook
}

func newQueue(t *testing.T) queue {
	t.Helper()
	s, db := testStore(t)
	mk := func(name string, enabled bool, collections []string, events ...webhooks.Event) webhooks.Webhook {
		w := sample(name)
		w.Events, w.Collections, w.Enabled = events, collections, enabled
		w, err := s.Create(t.Context(), w, []byte("sealed-"+name), line("webhooks.create"))
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	return queue{s: s, db: db,
		all:      mk("all", true, nil, webhooks.EntryPublished),
		articles: mk("articles", true, []string{"articles"}, webhooks.EntryPublished, webhooks.MediaUpdated),
		off:      mk("off", false, nil, webhooks.EntryPublished)}
}

func body(event webhooks.Event) []byte {
	return []byte(`{"event":"` + string(event) + `","data":{"id":"e1"}}`)
}

func TestEnqueueReachesWhoAsked(t *testing.T) {
	q := newQueue(t)
	ctx := t.Context()
	cases := []struct {
		name string
		q    webhooks.Enqueue
		want int
	}{
		{"articles", webhooks.Enqueue{Event: webhooks.EntryPublished, Collection: "articles"}, 2},
		{"pages", webhooks.Enqueue{Event: webhooks.EntryPublished, Collection: "pages"}, 1},
		// The media library has no collection: a webhook limited to collections still hears of media.
		{"media", webhooks.Enqueue{Event: webhooks.MediaUpdated}, 1},
		{"nobody asked", webhooks.Enqueue{Event: webhooks.EntryDeleted}, 0},
		{"a ping to a webhook that is off", webhooks.Enqueue{Event: webhooks.Ping, WebhookID: q.off.ID}, 1},
	}
	for _, c := range cases {
		c.q.Payload = body(c.q.Event)
		if n, err := q.s.Enqueue(ctx, c.q); err != nil || n != c.want {
			t.Errorf("%s: Enqueue() = %d, %v; want %d", c.name, n, err, c.want)
		}
	}
}

// Several workers at once take different rows and none twice; a worker that died gives its rows back.
func TestClaimTakesEachDeliveryOnce(t *testing.T) {
	q := newQueue(t)
	ctx := t.Context()
	for _, e := range []webhooks.Enqueue{{Event: webhooks.EntryPublished, Collection: "articles"}, {Event: webhooks.MediaUpdated}, {Event: webhooks.Ping, WebhookID: q.off.ID}} {
		e.Payload = body(e.Event)
		if _, err := q.s.Enqueue(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	// A second ahead: the database stamped the rows with its own clock, to the microsecond.
	now := time.Now().UTC().Add(time.Second).Truncate(time.Millisecond)
	var mu sync.Mutex
	taken := map[string]int{}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, j := range drain(t, q.s, now) {
				mu.Lock()
				taken[j.ID]++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	// Four were queued; the event of the webhook that is off waits, its ping does not.
	if len(taken) != 4 {
		t.Fatalf("%d deliveries taken, want 4: %v", len(taken), taken)
	}
	if slices.Max(slices.Collect(maps.Values(taken))) != 1 {
		t.Errorf("a delivery was taken twice: %v", taken)
	}
	if jobs, _ := q.s.Claim(ctx, now, time.Minute, 10); len(jobs) != 0 {
		t.Errorf("held deliveries were taken again: %d", len(jobs))
	}
	again, err := q.s.Claim(ctx, now.Add(2*time.Minute), time.Minute, 10)
	if err != nil || len(again) != 4 {
		t.Fatalf("after the lease: %d jobs, %v", len(again), err)
	}
	checkJob(t, again[0], 2)
}

// drain claims two at a time until nothing is left to claim: a worker that skips what another holds
// comes back for it, as the dispatcher does on its next tick.
func drain(t *testing.T, s *Store, now time.Time) []webhooks.Job {
	t.Helper()
	var all []webhooks.Job
	for {
		jobs, err := s.Claim(t.Context(), now, time.Minute, 2)
		if err != nil {
			t.Error(err)
		}
		if len(jobs) == 0 {
			return all
		}
		for _, j := range jobs {
			checkJob(t, j, 1)
		}
		all = append(all, jobs...)
	}
}

func checkJob(t *testing.T, j webhooks.Job, attempts int) {
	t.Helper()
	var doc struct{ ID string }
	if err := json.Unmarshal(j.Body, &doc); err != nil || doc.ID != j.ID {
		t.Errorf("the delivery ID is not in the body: %s", j.Body)
	}
	if j.Attempts != attempts || j.URL == "" || !strings.HasPrefix(string(j.Sealed), "sealed-") {
		t.Errorf("job %+v", j)
	}
}

func checkTheLog(t *testing.T, q queue, jobs []webhooks.Job, at time.Time) {
	t.Helper()
	log, err := q.s.Deliveries(t.Context(), q.all.ID, 50)
	if err != nil || len(log) != 3 {
		t.Fatalf("Deliveries() = %v, %v", log, err)
	}
	byID := map[string]webhooks.Delivery{}
	for _, d := range log {
		byID[d.ID] = d
	}
	if d := byID[jobs[0].ID]; d.Status != webhooks.Delivered || d.ResponseStatus != 204 || d.Duration != 120*time.Millisecond || d.DeliveredAt.IsZero() || d.AttemptedAt.IsZero() {
		t.Errorf("delivered = %+v", d)
	}
	if d := byID[jobs[1].ID]; d.Status != webhooks.Pending || d.ResponseStatus != 502 || d.Error == "" || !d.NextAttemptAt.Equal(at.Add(time.Hour)) || !d.DeliveredAt.IsZero() {
		t.Errorf("retrying = %+v", d)
	}
	if d := byID[jobs[2].ID]; d.Status != webhooks.Failed || d.ResponseStatus != 0 || d.Error != "no connection" {
		t.Errorf("failed = %+v", d)
	}
}

func TestFinishPruneAndForget(t *testing.T) {
	q := newQueue(t)
	ctx := t.Context()
	for range 3 {
		if _, err := q.s.Enqueue(ctx, webhooks.Enqueue{Event: webhooks.EntryPublished, Collection: "pages", Payload: body(webhooks.EntryPublished)}); err != nil {
			t.Fatal(err)
		}
	}
	at := time.Now().UTC().Add(time.Second).Truncate(time.Millisecond)
	jobs, err := q.s.Claim(ctx, at, time.Minute, 10)
	if err != nil || len(jobs) != 3 {
		t.Fatalf("Claim() = %d, %v", len(jobs), err)
	}
	results := []webhooks.Result{
		{At: at, Status: 204, Duration: 120 * time.Millisecond, State: webhooks.Delivered},
		{At: at, Status: 502, Duration: time.Second, Error: "the receiver answered 502", State: webhooks.Pending, Next: at.Add(time.Hour)},
		{At: at, Error: "no connection", State: webhooks.Failed},
	}
	for i, r := range results {
		if err := q.s.Finish(ctx, jobs[i].ID, r); err != nil {
			t.Fatal(err)
		}
	}
	checkTheLog(t, q, jobs, at)
	if again, _ := q.s.Claim(ctx, at.Add(10*time.Minute), time.Minute, 10); len(again) != 0 {
		t.Error("a delivery that ended, or waits for its delay, was taken")
	}
	// Only what is over is forgotten, and only when it is old.
	if n, err := q.s.Prune(ctx, time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Errorf("Prune(an hour ago) = %d, %v", n, err)
	}
	if n, err := q.s.Prune(ctx, time.Now().Add(time.Hour)); err != nil || n != 2 {
		t.Errorf("Prune(the future) = %d, %v: want the delivered and the failed, not the pending", n, err)
	}
	if err := q.s.Delete(ctx, q.all.ID, line("webhooks.delete")); err != nil {
		t.Fatal(err)
	}
	if n := count(t, q.db, `SELECT count(*) FROM webhook_deliveries WHERE webhook_id = $1`, q.all.ID); n != 0 {
		t.Errorf("%d deliveries of a deleted webhook", n)
	}
}

// markDue makes what is waiting due now: the database may keep its own clock, a few milliseconds off this one.
func markDue(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.db.Exec(t.Context(), `UPDATE webhook_deliveries SET next_attempt_at = now() - interval '1 second' WHERE status = 'pending'`); err != nil {
		t.Fatal(err)
	}
}

// receiver is a webhook receiver that fails its first request and verifies every one.
type receiver struct {
	t      *testing.T
	mu     sync.Mutex
	secret string
	seen   []string
	fail   bool
}

func (r *receiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := webhooks.Verify(r.secret, req.Header.Get(webhooks.SignatureHeader), body, time.Now(), webhooks.Tolerance); err != nil {
		r.t.Errorf("the receiver cannot verify the request: %v", err)
	}
	r.seen = append(r.seen, req.Header.Get(webhooks.DeliveryHeader)+" "+req.Header.Get(webhooks.AttemptHeader)+" "+string(body))
	if r.fail {
		r.fail = false
		http.Error(w, "try later", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (r *receiver) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.seen)
}

// A receiver gets exactly what ADR 0077 promises, over the real guarded client: a signed request that
// verifies, a retry after a failure with the same body, a new secret after a rotation.
func TestDeliveryEndToEnd(t *testing.T) {
	s, _ := testStore(t)
	ctx := t.Context()
	sealer, err := webhooks.NewSealer(rand.Text() + rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	rcv := &receiver{t: t, fail: true}
	server := httptest.NewServer(rcv)
	defer server.Close()
	u, _ := url.Parse(server.URL)
	port, _ := strconv.Atoi(u.Port())
	allowed := outbound.New(outbound.Webhooks(outbound.Policy{Ports: []int{port}, Networks: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}))
	service := &webhooks.Service{Store: s, Sealer: sealer, URLs: allowed, Sessions: fresh{}}
	admin := adminSession(t)
	w, made, err := service.Create(ctx, admin, webhooks.Input{Name: "receiver", URL: server.URL + "/hook", Events: []webhooks.Event{webhooks.EntryPublished}, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	rcv.secret = made.Reveal()
	service.Notify(webhooks.Notice{Event: webhooks.EntryPublished, Collection: "articles", ID: "e1", Slug: "hello", Locale: "en"})
	d := &webhooks.Dispatcher{Store: s, Sealer: sealer, Sender: allowed}

	due := func() { markDue(t, s) }
	run := func(want int) []webhooks.Delivery {
		t.Helper()
		due()
		if n, err := d.RunOnce(ctx); err != nil || n != want {
			t.Fatalf("RunOnce() = %d, %v; want %d", n, err, want)
		}
		log, _ := s.Deliveries(ctx, w.ID, 10)
		return log
	}
	if log := run(1); log[0].ResponseStatus != 503 || log[0].Attempts != 1 {
		t.Fatalf("after a 503: %+v", log)
	}
	// Bring the retry forward rather than wait for its delay.
	due()
	log := run(1)
	if log[0].Status != webhooks.Delivered || log[0].ResponseStatus != 204 || log[0].Attempts != 2 {
		t.Fatalf("after the retry: %+v", log)
	}
	checkRetry(t, rcv, log[0].ID)

	// A secret that was rotated signs with the new one.
	next, err := service.Rotate(ctx, admin, w.ID)
	if err != nil || next.Reveal() == rcv.secret {
		t.Fatal(err)
	}
	rcv.secret = next.Reveal()
	service.Notify(webhooks.Notice{Event: webhooks.EntryPublished, ID: "e2"})
	run(1)

	// The same receiver, under the strict policy, is never connected to.
	strict := &webhooks.Dispatcher{Store: s, Sealer: sealer, Sender: outbound.New(outbound.Webhooks(outbound.Policy{Ports: []int{port}}))}
	service.Notify(webhooks.Notice{Event: webhooks.EntryPublished, ID: "e3"})
	before := rcv.count()
	due()
	if n, err := strict.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("RunOnce() strict = %d, %v", n, err)
	}
	log, _ = s.Deliveries(ctx, w.ID, 10)
	if rcv.count() != before {
		t.Error("an internal receiver was reached")
	}
	checkUnreached(t, log[0], server.URL)
}

// checkUnreached: a delivery to an internal address waits to be retried, and its reason holds no URL.
func checkUnreached(t *testing.T, d webhooks.Delivery, receiverURL string) {
	t.Helper()
	if d.Status != webhooks.Pending || !strings.Contains(d.Error, "internal") || strings.Contains(d.Error, receiverURL) {
		t.Errorf("the failure is not said without the URL: %+v", d)
	}
}

// checkRetry: the two attempts say which delivery they are, and carry the same body.
func checkRetry(t *testing.T, r *receiver, id string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.seen) != 2 || !strings.HasPrefix(r.seen[0], id+" 1 ") || !strings.HasPrefix(r.seen[1], id+" 2 ") {
		t.Fatalf("the receiver saw %q", r.seen)
	}
	first, second := r.seen[0][len(id)+3:], r.seen[1][len(id)+3:]
	if first != second || !strings.Contains(second, `"event": "entry.published"`) || !strings.Contains(second, `"slug": "hello"`) {
		t.Errorf("the attempts carried %q and %q", first, second)
	}
}

type fresh struct{}

func (fresh) Fresh(auth.Session) bool { return true }

func adminSession(t *testing.T) auth.Session {
	t.Helper()
	p, _ := capability.ParsePermission("webhooks.manage")
	role := permission.Role{Handle: "admin", Grants: []permission.Grant{{Permission: p, Scope: permission.All}}}
	return auth.Session{Principal: auth.UserPrincipal("u1", permission.Compile(role))}
}

// Spec: ADR 0101: the queue tells how much waits, and for how long the oldest has been due.
func TestBacklog(t *testing.T) {
	q := newQueue(t)
	ctx := t.Context()
	expect := func(waiting int, least, most time.Duration) {
		t.Helper()
		if n, late, err := q.s.Backlog(ctx); err != nil || n != waiting || late < least || late > most {
			t.Errorf("Backlog() = %d, %v, %v; want %d, from %v to %v late", n, late, err, waiting, least, most)
		}
	}
	expect(0, 0, 0)
	if _, err := q.s.Enqueue(ctx, webhooks.Enqueue{Event: webhooks.EntryPublished, Collection: "pages", Payload: body(webhooks.EntryPublished)}); err != nil {
		t.Fatal(err)
	}
	for shift, late := range map[string]time.Duration{"-10 minutes": 10 * time.Minute, "10 minutes": 0} {
		if _, err := q.db.Exec(ctx, `UPDATE webhook_deliveries SET next_attempt_at = now() + $1::interval`, shift); err != nil {
			t.Fatal(err)
		}
		expect(1, late, late+late/10)
	}
}
