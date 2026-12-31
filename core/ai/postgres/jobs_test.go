package postgres

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/permission"
)

func (f fixture) ask(target, provider string) string {
	f.Helper()
	id, err := f.Enqueue(f.Context(), ai.Job{
		Task: ai.EntrySummary, Target: target, Provider: provider, ProviderName: "Claude", Model: "m", By: "u1",
		Material: ai.Material{Data: json.RawMessage(`{"text":"Hello"}`)},
	})
	f.must(err)
	return id
}

func (f fixture) claim(now time.Time, limit int) []ai.Job {
	f.Helper()
	jobs, err := f.Claim(f.Context(), now, time.Minute, limit)
	f.must(err)
	return jobs
}

func (f fixture) job(id string) ai.Job {
	f.Helper()
	all, err := f.Jobs(f.Context(), 50)
	f.must(err)
	for _, j := range all {
		if j.ID == id {
			return j
		}
	}
	f.Fatalf("no job %s", id)
	return ai.Job{}
}

func call(id, job string, tokens int) ai.Call {
	return ai.Call{ID: id, JobID: job, Task: ai.EntrySummary, Target: "t", ProviderName: "Claude", Model: "m", Usage: ai.Usage{Input: tokens}, Micros: int64(tokens)}
}

// claimedTogether has four workers claim at once, and counts the jobs they took.
func (f fixture) claimedTogether(now time.Time) int {
	f.Helper()
	taken := map[string]bool{}
	var mu sync.Mutex
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for _, j := range f.claim(now, 1) {
				mu.Lock()
				if taken[j.ID] || string(j.Material.Data) != `{"text": "Hello"}` || j.Attempts != 1 || j.Provider != first || j.Status != ai.Running {
					f.Errorf("claimed %+v", j)
				}
				taken[j.ID] = true
				mu.Unlock()
			}
		})
	}
	workers.Wait()
	return len(taken)
}

// Spec: F-IA-01, ADR 0098: a job is taken once, runs, waits for another try and ends.
func TestTheLifeOfAJob(t *testing.T) {
	f := newFixture(t)
	ctx, now := t.Context(), time.Now().Add(time.Second)
	f.configured(first, "Claude")
	one := f.ask("a", first)
	if again := f.ask("a", first); again != one {
		t.Errorf("the same request made two jobs")
	}
	f.ask("b", first)

	if n := f.claimedTogether(now); n != 2 {
		t.Fatalf("%d jobs taken", n)
	}

	later := now.Add(time.Hour)
	f.must(f.Retry(ctx, one, later, "Wait."))
	if j := f.job(one); j.Status != ai.Queued || j.Reason != "Wait." || j.Material.Data != nil {
		t.Errorf("waiting job = %+v", j)
	}
	if early := f.claim(now, 5); len(early) != 0 {
		t.Errorf("taken before its time: %+v", early)
	}
	// By then the other job's lease ran out: its worker died, and it is not sent again.
	if due := f.claim(later, 5); len(due) != 1 || due[0].ID != one || due[0].Attempts != 2 {
		t.Errorf("due = %+v", due)
	}
	if n := f.count(`SELECT count(*) FROM ai_jobs WHERE status = 'failed' AND reason LIKE 'The server stopped%' AND material = '{}'`); n != 1 {
		t.Errorf("%d jobs given up", n)
	}
	f.ends(one, later)
}

// ends checks that a running job ends once, is emptied of its content, and is forgotten after a while.
func (f fixture) ends(one string, later time.Time) {
	f.Helper()
	ctx := f.Context()
	f.must(f.End(ctx, one, ai.Done, json.RawMessage(`{"summary":"x"}`), ""))
	f.must(f.End(ctx, one, ai.Failed, nil, "too late"))
	if j := f.job(one); j.Status != ai.Done || j.Ended == nil || j.Reason != "" {
		f.Errorf("ended job = %+v", j)
	}
	if n := f.count(`SELECT count(*) FROM ai_jobs WHERE id = $1 AND result = '{"summary":"x"}' AND material = '{}'`, one); n != 1 {
		f.Error("the result is not kept, or the content is")
	}
	f.want(f.Cancel(ctx, one, line("cancel")), permission.ErrConflict)
	f.must(f.Prune(ctx, time.Now().Add(-time.Hour)))
	f.job(one)
	f.must(f.Prune(ctx, later.Add(time.Hour)))
	if n := f.count(`SELECT count(*) FROM ai_jobs`); n != 0 {
		f.Errorf("%d jobs left", n)
	}
}

// Spec: F-IA-04, ADR 0098: workers that reserve together never pass the limit together.
func TestTheLimitHoldsUnderConcurrency(t *testing.T) {
	f := newFixture(t)
	ctx, since := t.Context(), time.Now().Add(-time.Hour)
	f.configured(first, "Claude")
	job := f.ask("a", first)
	f.want(f.Reserve(ctx, call(first, job, 1), since, ai.Limit{}, ai.Limit{}), ai.ErrStopped) // it does not run yet
	f.claim(time.Now().Add(time.Second), 1)

	limit := int64(500)
	var mu sync.Mutex
	var workers sync.WaitGroup
	passed := []string{}
	for i := range 10 {
		id := strings.Replace(first, "0001", "010"+string(rune('0'+i)), 1)
		workers.Go(func() {
			err := f.Reserve(ctx, call(id, job, 100), since, ai.Limit{Tokens: &limit}, ai.Limit{})
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				passed = append(passed, id)
			} else if !errors.Is(err, ai.ErrBudget) {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	if len(passed) != 5 {
		t.Fatalf("%d calls passed", len(passed))
	}
	// What was not used is given back, and a call that did not leave costs nothing.
	f.must(f.Settle(ctx, passed[0], ai.Outcome{State: ai.Settled, Model: "m-1", Usage: ai.Usage{Input: 10, Output: 5}, Micros: 15}, line("ai.call")))
	f.must(f.Release(ctx, passed[1]))
	f.want(f.Settle(ctx, passed[1], ai.Outcome{State: ai.Settled}, line("ai.call")), permission.ErrNotFound)
	use, err := f.Use(ctx, since)
	if want := (ai.TaskUse{Task: ai.EntrySummary, Calls: 4, Input: 310, Output: 5, Micros: 315}); err != nil || len(use) != 1 || use[0] != want {
		t.Errorf("use = %+v, %v", use, err)
	}
	// The task's own limit, in money, counts this task only; another month starts from nothing.
	little := 0.0004
	other := call(second, job, 100)
	f.want(f.Reserve(ctx, other, since, ai.Limit{}, ai.Limit{Amount: &little}), ai.ErrBudget)
	f.must(f.Reserve(ctx, other, time.Now().Add(time.Hour), ai.Limit{}, ai.Limit{Amount: &little}))
}

// Spec: F-IA-05, ADR 0099: whatever ends a consent cancels the provider's jobs, and no other's.
func TestTheEndOfAConsentCancelsTheJobs(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	p := f.configured(first, "Claude")
	f.configured(second, "Other")
	kept := f.ask("other", second)
	moved := p
	moved.BaseURL = "https://elsewhere.example"
	for name, end := range map[string]func() error{
		"revoked": func() error { return f.Revoke(ctx, first, "u1", line("revoke")) },
		"moved": func() error {
			return errors.Join(f.Update(ctx, moved, "u1", line("update")), f.Update(ctx, p, "u1", line("update")))
		},
		"deleted": func() error { return f.Delete(ctx, first, "u1", line("delete")) },
	} {
		if _, _, err := f.Provider(ctx, first); errors.Is(err, permission.ErrNotFound) {
			f.configured(first, "Claude")
		} else {
			f.must(f.Consent(ctx, p, []ai.Class{ai.Text}, "u1", line("consent")))
		}
		id := f.ask(name, first)
		f.must(end())
		if j := f.job(id); j.Status != ai.Cancelled || j.Reason == "" {
			t.Errorf("%s: %+v", name, j)
		}
	}
	// Renaming it, or consenting anew, cancels nothing.
	renamed := sample(second, "Renamed")
	f.must(f.Update(ctx, renamed, "u1", line("update")))
	f.must(f.Consent(ctx, renamed, []ai.Class{ai.Text}, "u1", line("consent")))
	if j := f.job(kept); j.Status != ai.Queued {
		t.Errorf("the other provider's job is %s", j.Status)
	}
	f.must(f.Cancel(ctx, kept, line("cancel")))
	f.want(f.Cancel(ctx, "no-id", line("cancel")), permission.ErrNotFound)
}

func TestSettingsHaveVersions(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	if raw, version, err := f.Settings(ctx); raw != nil || version != 0 || err != nil {
		t.Errorf("a new site has %s, %d, %v", raw, version, err)
	}
	f.must(f.SaveSettings(ctx, json.RawMessage(`{"currency":"EUR"}`), 0, line("save")))
	f.want(f.SaveSettings(ctx, json.RawMessage(`{}`), 0, line("save")), permission.ErrConflict)
	f.must(f.SaveSettings(ctx, json.RawMessage(`{"currency":"USD"}`), 1, line("save")))
	f.want(f.SaveSettings(ctx, json.RawMessage(`{}`), 1, line("save")), permission.ErrConflict)
	if raw, version, err := f.Settings(ctx); string(raw) != `{"currency": "USD"}` || version != 2 || err != nil {
		t.Errorf("settings = %s, %d, %v", raw, version, err)
	}
}

func TestJobsWithoutADatabase(t *testing.T) {
	f := newFixture(t)
	f.db.Close()
	_, claimed := f.Claim(t.Context(), time.Now(), time.Minute, 1)
	if _, _, err := f.Settings(t.Context()); err == nil || claimed == nil {
		t.Error("a closed database answered")
	}
}

// Spec: F-IA-02, ADR 0099: a job that is done leaves one suggestion, which is decided once.
func TestSuggestions(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.configured(first, "Claude")
	done := func(answer string) ai.Suggestion {
		t.Helper()
		id, err := f.Enqueue(ctx, ai.Job{Task: ai.EntrySummary, Target: "a", Provider: first, ProviderName: "Claude", Model: "m", By: "u1", Base: json.RawMessage(`{"summary":"old"}`)})
		f.must(err)
		f.claim(time.Now().Add(time.Second), 1)
		f.must(f.End(ctx, id, ai.Done, json.RawMessage(answer), ""))
		jobs, all, err := f.About(ctx, "a")
		if err != nil || len(all) == 0 || len(jobs) != 0 || string(all[0].After) != answer || string(all[0].Before) != `{"summary": "old"}` ||
			all[0].Status != ai.Pending || all[0].By != "u1" || all[0].Model != "m" {
			t.Fatalf("suggestions = %+v, jobs %+v, %v", all, jobs, err)
		}
		return all[0]
	}
	one := done(`{"summary": "one"}`)
	two := done(`{"summary": "two"}`)
	if got, err := f.Suggestion(ctx, one.ID); err != nil || got.Status != ai.Superseded {
		t.Errorf("the first is %s, %v", got.Status, err)
	}
	f.want(f.Decide(ctx, one.ID, ai.Approved, line("approve")), permission.ErrConflict)
	f.must(f.Decide(ctx, two.ID, ai.Approved, line("approve")))
	if got, err := f.Suggestion(ctx, two.ID); err != nil || got.Status != ai.Approved || got.DecidedBy != "u1" || got.Decided == nil {
		t.Errorf("the second is %+v, %v", got, err)
	}
	_, err := f.Suggestion(ctx, "no-id")
	f.want(err, permission.ErrNotFound)

	// A job that failed says why; one that was cancelled leaves nothing.
	failed := f.ask("a", first)
	f.claim(time.Now().Add(time.Second), 1)
	f.must(f.End(ctx, failed, ai.Failed, nil, "Why."))
	if jobs, all, err := f.About(ctx, "a"); err != nil || len(jobs) != 1 || jobs[0].Reason != "Why." || len(all) != 1 {
		t.Errorf("about = %+v, %+v, %v", jobs, all, err)
	}
	f.must(f.Prune(ctx, time.Now().Add(time.Hour)))
	if n := f.count(`SELECT count(*) FROM ai_suggestions`); n != 1 {
		t.Errorf("%d suggestions left, not the approved one", n)
	}
	for _, target := range []string{"entries/pages/00000000-0000-0000-0000-000000000000", "assets/00000000-0000-0000-0000-000000000000"} {
		if _, err := f.db.Exec(ctx, `INSERT INTO ai_suggestions (task, target, provider_name, model, before, after, requested_by, status)
			VALUES ('t', $1, 'p', 'm', '{}', '{}', 'u1', 'approved')`, target); err != nil {
			t.Fatal(err)
		}
	}
	f.must(f.Prune(ctx, time.Now().Add(-time.Hour)))
	if n := f.count(`SELECT count(*) FROM ai_suggestions`); n != 1 {
		t.Errorf("%d suggestions left, with those of what was deleted", n)
	}
	f.db.Close()
	if _, _, err := f.About(ctx, "a"); err == nil {
		t.Error("a closed database answered")
	}
}

// Spec: ADR 0101: a request answered after the person who asked was erased is not logged under their name.
func TestACallSettledAfterAnErasureNamesThePseudonym(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.configured(first, "Claude")
	job := f.ask("a", first)
	f.claim(time.Now().Add(time.Second), 1)
	f.must(f.Reserve(ctx, call(first, job, 1), time.Now().Add(-time.Hour), ai.Limit{}, ai.Limit{}))
	_, err := f.db.Exec(ctx, `UPDATE ai_jobs SET requested_by = 'erased-x'`)
	f.must(err)
	f.must(f.Settle(ctx, first, ai.Outcome{State: ai.Settled}, line("ai.call")))
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'ai.call' AND actor_id = 'erased-x'`); n != 1 {
		t.Errorf("%d lines name the pseudonym, want 1", n)
	}
	// Without its job, the line keeps who the call says.
	_, err = f.db.Exec(ctx, `DELETE FROM ai_jobs`)
	f.must(err)
	f.must(f.Settle(ctx, first, ai.Outcome{State: ai.Settled}, line("ai.call")))
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'ai.call' AND actor_id = 'u1'`); n != 1 {
		t.Errorf("%d lines name who asked, want 1", n)
	}
}
