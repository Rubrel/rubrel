package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

type pictures struct{ err error }

func (p pictures) Image(context.Context, string) (*Image, error) {
	return &Image{Type: "image/jpeg", Data: []byte("abc")}, p.err
}

type running struct {
	*fixture
	*Runner
	jobs *jobsInMemory
	p    Provider
}

// noon is in the middle of a month.
var noon = time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)

// newRunning has a provider for every task, with a price.
func newRunning(t *testing.T) *running {
	t.Helper()
	f := newFixture(t)
	p := f.provider(claude)
	jobs := &jobsInMemory{memoryStore: f.store}
	r := &running{fixture: f, jobs: jobs, p: p, Runner: &Runner{
		Providers: f.Service, Jobs: jobs, Images: pictures{}, Now: func() time.Time { return noon },
	}}
	r.set(func(s *Settings) {
		s.Prices["some-model"] = Price{Input: 1, Output: 5}
		for _, task := range Tasks {
			s.Tasks[task.Name] = Profile{Provider: p.ID}
		}
	})
	r.says(`{"summary":"A page."}`)
	return r
}

func (r *running) set(change func(*Settings)) {
	r.Helper()
	s, version, err := r.Providers.settings(r.Context())
	r.must(err)
	change(&s)
	r.must(r.SaveSettings(r.Context(), r.by, s, version))
}

// says is what the model answers from now on.
func (r *running) says(answer string) {
	r.sender.answer = outbound.Response{Status: 200, Body: []byte(`{"model":"some-model-1","stop_reason":"end_turn",
		"usage":{"input_tokens":100,"output_tokens":10},"content":[{"type":"text","text":` + encoded(answer) + `}]}`)}
}

// summary asks for one and works until nothing is left.
func (r *running) summary() *Job {
	r.Helper()
	_, err := r.Ask(r.Context(), r.by.Principal, EntrySummary, "entries/pages/1", Material{Data: json.RawMessage(`{"text":"Hello"}`)}, nil)
	r.must(err)
	return r.worked()
}

func (r *running) worked() *Job {
	r.Helper()
	r.must(r.Work(r.Context()))
	return r.jobs.jobs[len(r.jobs.jobs)-1]
}

// Spec: F-IA-01, ADR 0098: a task is asked, answered, and accounted for.
func TestATaskIsRunAndAccountedFor(t *testing.T) {
	r := newRunning(t)
	before := len(r.store.lines)
	j := r.summary()
	if j.Status != Done || string(j.Result) != `{"summary":"A page."}` || j.By != "user-1" || j.Model != "some-model" {
		t.Fatalf("job = %+v", j)
	}
	if got := r.store.outcomes; len(got) != 1 || got[0] != (Outcome{Settled, "some-model-1", Usage{100, 10}, 150}) {
		t.Errorf("outcomes = %+v", got)
	}
	call := r.store.lines[before]
	if call.Action != "ai.call" || call.Target != "entries/pages/1" || call.Actor.ID != "user-1" || !strings.Contains(string(call.Detail), `"input_tokens":100`) ||
		strings.Contains(string(call.Detail), "Hello") || strings.Contains(string(call.Detail), "A page.") {
		t.Errorf("audit line %+v %s", call, call.Detail)
	}
	for _, c := range r.store.calls {
		if c.Usage.Input < len(r.sender.sent[0].Body) || c.Usage.Output != 2000 || c.Micros < 10_000 {
			t.Errorf("reserved %+v for a request of %d bytes", c, len(r.sender.sent[0].Body))
		}
	}
	// An image is sent with its task, and nothing else is.
	r.says(`{"alt":"A cat."}`)
	_, err := r.Ask(t.Context(), r.by.Principal, ImageAlt, "assets/1", Material{Data: json.RawMessage(`{}`), Image: "1"}, nil)
	r.must(err)
	if j := r.worked(); j.Status != Done || !strings.Contains(string(r.sender.sent[1].Body), `"YWJj"`) {
		t.Errorf("job = %+v", j)
	}
}

// What keeps a job from its answer is told in words, and says what became of the money.
func TestAJobThatFails(t *testing.T) {
	answer := func(status int, header http.Header) func(*running) {
		return func(r *running) {
			r.sender.answer = outbound.Response{Status: status, Header: header, Body: []byte(`{}`)}
		}
	}
	limit := func(change func(*Settings)) func(*running) { return func(r *running) { r.set(change) } }
	none, little := int64(0), 0.001
	for name, c := range map[string]struct {
		prepare func(*running)
		status  string
		reason  string
		calls   int
	}{
		"an answer of another form": {func(r *running) { r.says(`{"summary":"<b>"}`) }, Failed, "The model's answer does not have the form the task asks for.", 1},
		"a refused key":             {answer(401, nil), Failed, "The provider refused the API key (401).", 1},
		"an overloaded provider":    {answer(529, nil), "waiting until 12:00:15", "The provider is out of order or overloaded (529).", 1},
		"a provider that asks time": {answer(429, http.Header{"Retry-After": {"60"}}), "waiting until 12:01:00", "The provider asks to slow down (429).", 1},
		"no answer in time":         {func(r *running) { r.sender.err = context.DeadlineExceeded }, Failed, "The provider did not answer in time, or the connection was lost.", 1},
		"the site's limit":          {limit(func(s *Settings) { s.Limit.Tokens = &none }), Failed, "The monthly limit is reached.", 0},
		"the task's limit, in money": {limit(func(s *Settings) {
			s.Tasks[EntrySummary] = Profile{Provider: s.Tasks[EntrySummary].Provider, Limit: Limit{Amount: &little}}
		}), Failed, "The monthly limit is reached.", 0},
		"an amount without a price": {limit(func(s *Settings) { s.Limit.Amount, s.Prices = &little, nil }), Failed, "A monthly amount is set, but not the price of this model.", 0},
		"a task turned off":         {limit(func(s *Settings) { s.Tasks = nil }), Failed, "This AI task is turned off.", 0},
		"another provider": {func(r *running) {
			other := r.provider(Input{Name: "B", Kind: OpenAI, BaseURL: "https://b.example"})
			r.set(func(s *Settings) { s.Tasks[EntrySummary] = Profile{Provider: other.ID, Model: "m"} })
		}, Failed, "The task was given to another provider: ask again.", 0},
		"consent for something else": {func(r *running) {
			r.must(r.Consent(r.Context(), r.by, r.p.ID, Agreement{BaseURL: r.p.BaseURL, Classes: []Class{Media}}))
		}, Failed, "No consent covers sending this data to the AI provider.", 0},
		"no key": {func(r *running) { r.must(r.RemoveKey(r.Context(), r.by, r.p.ID)) }, Failed, "The AI provider has no API key.", 0},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRunning(t)
			_, err := r.Ask(t.Context(), r.by.Principal, EntrySummary, "entries/pages/1", Material{Data: json.RawMessage(`{}`)}, nil)
			r.must(err)
			c.prepare(r)
			if j := r.worked(); j.Status != c.status || j.Reason != c.reason || j.Result != nil {
				t.Errorf("job = %+v", j)
			}
			if len(r.sender.sent) != c.calls || len(r.store.outcomes) != c.calls || len(r.store.calls) != c.calls {
				t.Errorf("%d requests, %d settled, %d reserved", len(r.sender.sent), len(r.store.outcomes), len(r.store.calls))
			}
		})
	}
}

// Spec: F-IA-05, ADR 0099: once the consent is taken back, a queued job is not sent and the answer to a
// running one is dropped.
func TestRevokingStopsTheJobs(t *testing.T) {
	r := newRunning(t)
	_, err := r.Ask(t.Context(), r.by.Principal, EntrySummary, "entries/pages/1", Material{Data: json.RawMessage(`{}`)}, nil)
	r.must(err)
	jobs, err := r.Jobs.Claim(t.Context(), noon, lease, 1)
	r.must(err)
	r.must(r.Revoke(t.Context(), r.by, r.p.ID))
	r.must(r.Runner.do(t.Context(), jobs[0])) // the consent is gone
	r.must(r.Consent(t.Context(), r.by, r.p.ID, Agreement{BaseURL: r.p.BaseURL, Classes: Classes}))
	r.must(r.Runner.do(t.Context(), jobs[0])) // it is back, but this job was cancelled
	if j := r.jobs.jobs[0]; j.Status != Cancelled || j.Result != nil || len(r.sender.sent) != 0 {
		t.Errorf("job = %+v after %d requests", j, len(r.sender.sent))
	}
}

func TestAnUnsureCallKeepsItsReservation(t *testing.T) {
	r := newRunning(t)
	r.sender.err = context.DeadlineExceeded
	r.summary()
	if o := r.store.outcomes[0]; o.State != Unsure || o.Usage.Output != 2000 || o.Micros == 0 {
		t.Errorf("outcome = %+v", o)
	}
	r.sender.err, r.sender.answer = nil, outbound.Response{Status: 529}
	r.summary()
	if o := r.store.outcomes[1]; o != (Outcome{State: Settled}) {
		t.Errorf("an overloaded provider was paid %+v", o)
	}
	// The third time is the last.
	last := *r.jobs.jobs[1]
	last.Attempts, r.jobs.jobs[1].Status = maxAttempts, Running
	r.must(r.Runner.do(t.Context(), last))
	if j := r.jobs.jobs[1]; j.Status != Failed {
		t.Errorf("job = %+v", j)
	}
}

func TestWhatIsRefusedBeforeTheQueue(t *testing.T) {
	r := newRunning(t)
	ask := func(name string, data string) error {
		_, err := r.Ask(t.Context(), r.by.Principal, name, "x", Material{Data: json.RawMessage(data)}, nil)
		return err
	}
	offered := func(want string) {
		t.Helper()
		if got, err := r.Offered(t.Context()); err != nil || strings.Join(got, " ") != want {
			t.Errorf("offered %v, %v, want %s", got, err, want)
		}
	}
	offered("image.alt entry.summary entry.title entry.terms entry.translation entry.proofreading")
	r.want(ask("write.novel", ""), permission.ErrInvalid)
	r.want(ask(EntrySummary, strings.Repeat("x", maxMaterial+1)), ErrTooLong)
	r.want(ask(EntryTranslation, strings.Repeat("x", maxTexts+1)), ErrTooLong)
	r.must(r.Consent(t.Context(), r.by, r.p.ID, Agreement{BaseURL: r.p.BaseURL, Classes: []Class{Media}}))
	offered("image.alt")
	r.want(ask(EntrySummary, ""), ErrNoConsent)
	r.must(r.Update(t.Context(), r.by, r.p.ID, Input{Name: "Claude", Kind: Anthropic, BaseURL: claude.BaseURL}))
	offered("")
	r.want(ask(EntrySummary, ""), ErrNoModel)
	r.set(func(s *Settings) { s.Tasks = nil })
	offered("")
	r.want(ask(EntrySummary, ""), ErrTaskOff)
	r.set(func(s *Settings) { s.Tasks = map[string]Profile{EntrySummary: {Provider: r.p.ID}} })
	delete(r.store.providers, r.p.ID)
	r.want(ask(EntrySummary, ""), permission.ErrNotFound)
	r.store.failWith = errors.New("down")
	r.want(ask(EntrySummary, ""), r.store.failWith)
	_, err := r.Offered(t.Context())
	r.want(err, r.store.failWith)
	r.want(r.Work(t.Context()), r.store.failWith)
	if len(r.jobs.jobs) != 0 {
		t.Errorf("queued %v", r.jobs.jobs)
	}
}

func TestWhatTheServerCannotDo(t *testing.T) {
	r := newRunning(t)
	r.jobs.lost = errors.New("down")
	r.jobs.jobs = append(r.jobs.jobs,
		&Job{ID: "1", Task: EntrySummary, Provider: r.p.ID, Status: Running, Model: "some-model"},
		&Job{ID: "2", Task: "gone", Status: Running},
		&Job{ID: "3", Task: ImageAlt, Provider: r.p.ID, Status: Running, Material: Material{Image: "1"}})
	r.want(r.Runner.do(t.Context(), *r.jobs.jobs[0]), r.jobs.lost) // the call cannot be accounted for
	r.must(r.Runner.do(t.Context(), *r.jobs.jobs[1]))
	r.Images = pictures{errors.New("no such file")}
	r.must(r.Runner.do(t.Context(), *r.jobs.jobs[2]))
	for i, want := range []string{"Something went wrong on the server.", "This AI task is turned off.", "The image cannot be read."} {
		if j := r.jobs.jobs[i]; j.Status != Failed || j.Reason != want || j.Result != nil {
			t.Errorf("job = %+v", j)
		}
	}
	r.must(r.RemoveKey(t.Context(), r.by, r.p.ID))
	r.jobs.jobs[0].Status = Running
	r.want(r.Runner.do(t.Context(), *r.jobs.jobs[0]), r.jobs.lost) // the reservation cannot be released
	r.jobs.jobs[0].Status = Queued
	r.want(r.Work(t.Context()), r.jobs.lost)
	r.Now = nil
	r.must(r.Prune(t.Context()))
	if len(r.jobs.jobs) != 0 {
		t.Errorf("kept %v", r.jobs.jobs)
	}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	r.must(r.Work(stopped))
}

func TestSettingsThatAreRefused(t *testing.T) {
	r := newRunning(t)
	less, more := -1.0, int64(-1)
	hot := 3.0
	profile := func(p Profile) func(*Settings) {
		return func(s *Settings) { s.Tasks[EntrySummary] = p }
	}
	for name, change := range map[string]func(*Settings){
		"currency": func(s *Settings) { s.Currency = "euros" },
		"tokens":   func(s *Settings) { s.Limit.Tokens = &more },
		"amount":   func(s *Settings) { s.Limit.Amount = &less },
		"price":    func(s *Settings) { s.Prices["m"] = Price{Output: -1} },
		"prices": func(s *Settings) {
			for i := range maxPrices {
				s.Prices[strings.Repeat("m", i+1)] = Price{}
			}
		},
		"task":             func(s *Settings) { s.Tasks["write.novel"] = Profile{} },
		"model":            profile(Profile{Model: "a b"}),
		"length":           profile(Profile{MaxTokens: 1}),
		"temperature":      profile(Profile{Temperature: &hot}),
		"effort":           profile(Profile{Effort: "heroic"}),
		"unknown provider": profile(Profile{Provider: "nobody"}),
	} {
		s, version, err := r.Providers.settings(t.Context())
		r.must(err)
		change(&s)
		if err := r.SaveSettings(t.Context(), r.by, s, version); !errors.Is(err, permission.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	r.want(r.SaveSettings(t.Context(), r.by, defaults(), 0), permission.ErrConflict)
	s := defaults()
	s.Tasks[EntrySummary] = Profile{Provider: r.p.ID, MaxTokens: 500}
	r.store.failWith = errors.New("down")
	r.want(r.SaveSettings(t.Context(), r.by, s, 1), r.store.failWith)
	if task, _ := TaskNamed(EntrySummary); task.Completion(nil, nil, s.Tasks[EntrySummary]).MaxTokens != 500 {
		t.Error("the profile's length is not used")
	}
}

// useDo calls a route of UseRoutes the way the account handler does.
func (r *running) useDo(route, id, body string) (string, error) {
	r.Helper()
	method, path, _ := strings.Cut(route, " ")
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", id)
	out, err := UseRoutes(r.Runner).SignedIn[route](req, r.by)
	return encoded(out), err
}

func TestTheUseRoutes(t *testing.T) {
	r := newRunning(t)
	r.summary()
	const use, save, cancel = "GET /api/v1/admin/ai/use", "PUT /api/v1/admin/ai/settings", "DELETE /api/v1/admin/ai/jobs/{id}"
	out, err := r.useDo(use, "", "")
	for _, want := range []string{`"currency":"EUR","limit":{"tokens":1000000,"amount":null}`, `"version":1`, `"since":"2027-01-01T00:00:00Z"`,
		`{"name":"image.alt","classes":["media"],"max_tokens":2000}`, `"calls":1`, `"target":"entries/pages/1","provider":"Claude"`} {
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%s is not in %s, %v", want, out, err)
		}
	}
	if strings.Contains(out, "Hello") || strings.Contains(out, "A page.") {
		t.Errorf("content in %s", out)
	}
	_, err = r.useDo(save, "", `{"version":1,"settings":{"currency":"USD","limit":{"tokens":5,"amount":null},"prices":{},"tasks":{}}}`)
	r.must(err)
	if s, version, _ := r.Providers.settings(t.Context()); s.Currency != "USD" || version != 2 || *s.Limit.Tokens != 5 {
		t.Errorf("saved %+v", s)
	}
	if _, err = r.useDo(save, "", `{"surprise":1}`); err == nil {
		t.Error("an unknown field was taken")
	}
	_, err = r.useDo(cancel, r.jobs.jobs[0].ID, "")
	r.must(err)
	if r.jobs.jobs[0].Status != Cancelled {
		t.Error("the job was not cancelled")
	}
	r.jobs.lost = errors.New("down")
	_, err = r.useDo(use, "", "")
	r.want(err, r.jobs.lost)
	for _, broken := range []string{"the use", "the settings"} {
		r.store.failWith = errors.New(broken)
		_, err = r.useDo(use, "", "")
		r.want(err, r.store.failWith)
	}
	r.by = sessionOf(permission.Role{})
	_, err = r.useDo(use, "", "")
	r.want(err, permission.ErrForbidden)
}

func TestTold(t *testing.T) {
	var said *problem.Problem
	if err := Told(ErrBudget); !errors.As(err, &said) || said.Detail != "The monthly limit is reached." {
		t.Errorf("told %v", err)
	}
	if err := Told(permission.ErrNotFound); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("told %v", err)
	}
}

func TestABrokenTaskDoesNotStart(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a task without its files was loaded")
		}
	}()
	load(Task{Name: "nothing"})
}
