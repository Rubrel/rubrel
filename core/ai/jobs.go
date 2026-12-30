package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/problem"
)

// The states of a job.
const (
	Queued    = "queued"
	Running   = "running"
	Done      = "done"
	Failed    = "failed"
	Cancelled = "cancelled"
)

// Job is one task on one thing, and its log. It holds the content only while it waits or runs.
type Job struct {
	ID       string
	Task     string
	Target   string
	Provider string // identifier, "" once the provider is gone
	// ProviderName and Model are those it was asked with.
	ProviderName string
	Model        string
	Status       string
	Material     Material
	// Base is what the target holds of what the task writes, in the form of the answer.
	Base   json.RawMessage
	Result json.RawMessage
	// Reason says why it failed or what it waits for, in words for people.
	Reason   string
	By       string
	Attempts int
	Created  time.Time
	Ended    *time.Time
}

// Call is one request to a provider, recorded before it leaves.
type Call struct {
	ID, JobID, Task, Target, ProviderName, Model, By string
	Usage                                            Usage
	Micros                                           int64
}

// Outcome is how a call ended. An unsure one keeps what was reserved: it may well be billed.
type Outcome struct {
	State  string
	Model  string
	Usage  Usage
	Micros int64
}

// The states of a call.
const (
	Settled = "settled"
	Unsure  = "unsure"
)

// The states of a suggestion.
const (
	Pending    = "pending"
	Approved   = "approved"
	Rejected   = "rejected"
	Superseded = "superseded"
	Stale      = "stale"
)

// Suggestion is what a model proposes for a target, for a person to approve or reject.
type Suggestion struct {
	ID, Task, Target, ProviderName, Model string
	// Before is what the target held when it was asked, After what is proposed, in the form of the answer.
	Before, After json.RawMessage
	Status        string
	By, DecidedBy string
	Created       time.Time
	Decided       *time.Time
}

// TaskUse is what a task used since a time.
type TaskUse struct {
	Task   string `json:"task"`
	Calls  int    `json:"calls"`
	Input  int64  `json:"input_tokens"`
	Output int64  `json:"output_tokens"`
	Micros int64  `json:"cost_micros"`
}

// JobStore keeps the jobs and the calls. Several workers, on several instances, may use it at once.
type JobStore interface {
	// Enqueue adds a job, or returns the one under way for the same task and target.
	Enqueue(ctx context.Context, j Job) (id string, err error)
	// Claim takes due jobs for the lease. A job whose lease ran out is failed and not taken again: the
	// request it made may have been answered, and billed.
	Claim(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]Job, error)
	// Reserve records a call with the most it can use, unless a limit would be passed (ErrBudget) or its
	// job is no longer running (ErrStopped). Reservations are made one at a time.
	Reserve(ctx context.Context, c Call, since time.Time, site, task Limit) error
	// Settle replaces what a call reserved with what it used, with its audit line.
	Settle(ctx context.Context, id string, o Outcome, e audit.Event) error
	// Release removes a call that did not leave.
	Release(ctx context.Context, id string) error
	// Retry puts a running job back in the queue. End ends it. Neither touches a job cancelled meanwhile.
	Retry(ctx context.Context, id string, at time.Time, reason string) error
	// A job that is done leaves a suggestion, in place of the one that waited for the same task and target.
	End(ctx context.Context, id, status string, result json.RawMessage, reason string) error
	// Cancel ends a job that waits or runs, permission.ErrConflict when it ended already.
	Cancel(ctx context.Context, id string, e audit.Event) error
	Jobs(ctx context.Context, limit int) ([]Job, error)
	Use(ctx context.Context, since time.Time) ([]TaskUse, error)
	// About returns the jobs of a target that wait, run or failed last, and its suggestions that wait or
	// were approved, newest first.
	About(ctx context.Context, target string) ([]Job, []Suggestion, error)
	Suggestion(ctx context.Context, id string) (Suggestion, error)
	// Decide ends a suggestion that waits, permission.ErrConflict when it does no more.
	Decide(ctx context.Context, id, status string, e audit.Event) error
	// Prune forgets the jobs that ended before a time, and the suggestions made before it that were not
	// approved, and those for something that is deleted. The calls stay, and what was approved.
	Prune(ctx context.Context, before time.Time) error
}

// Refusals to run a task. Nothing has left the server when one is returned.
var (
	ErrTaskOff = errors.New("this AI task is turned off")
	ErrBudget  = errors.New("the monthly limit is reached")
	ErrStopped = errors.New("the job was cancelled")
	ErrNoModel = errors.New("no model is chosen for this task")
	ErrTooLong = errors.New("the content is too long for this task")
)

// Images gives a picture of the library as it is sent: reduced, and without its metadata.
type Images interface {
	Image(ctx context.Context, id string) (*Image, error)
}

// Runner runs the tasks. It is safe for concurrent use.
type Runner struct {
	Providers *Service
	Jobs      JobStore
	Images    Images
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

const (
	maxMaterial = 100_000 // bytes
	maxAttempts = 3
	atOnce      = 4
	// lease is longer than an image and a call can take: a job is given up only when its worker died.
	lease        = 5 * time.Minute
	imageTimeout = 30 * time.Second
	kept         = 30 * 24 * time.Hour
	// PollInterval is how often each instance looks for work.
	PollInterval = 2 * time.Second
	// PruneInterval is how often old jobs are forgotten.
	PruneInterval = time.Hour
)

// month is the start of the calendar month limits are counted over.
func month(now time.Time) time.Time {
	now = now.UTC()
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// profileOf returns how a task is run, with its model settled, and the provider it goes to.
func (r *Runner) profileOf(ctx context.Context, task Task) (Settings, Profile, Provider, error) {
	settings, _, err := r.Providers.settings(ctx)
	if err != nil {
		return settings, Profile{}, Provider{}, err
	}
	profile := settings.Tasks[task.Name]
	if profile.Provider == "" {
		return settings, profile, Provider{}, ErrTaskOff
	}
	p, _, err := r.Providers.Store.Provider(ctx, profile.Provider)
	if err != nil {
		return settings, profile, p, err
	}
	if profile.Model == "" {
		profile.Model = p.Model
	}
	if profile.Model == "" {
		return settings, profile, p, ErrNoModel
	}
	return settings, profile, p, nil
}

// Offered names the tasks that are on and whose provider may be sent what they need.
func (r *Runner) Offered(ctx context.Context) ([]string, error) {
	names := []string{}
	for _, task := range Tasks {
		_, _, p, err := r.profileOf(ctx, task)
		switch {
		case err == nil && p.Consent.Covers(task.Classes...):
			names = append(names, task.Name)
		case err != nil && !errors.Is(err, ErrTaskOff) && !errors.Is(err, ErrNoModel):
			return nil, err
		}
	}
	return names, nil
}

// Ask queues a task for a person. The caller has checked that they may change the target, and the
// material holds only what they may read.
func (r *Runner) Ask(ctx context.Context, by *auth.Principal, name, target string, m Material, base json.RawMessage) (string, error) {
	task, ok := TaskNamed(name)
	if !ok {
		return "", invalid("%q is not a task", name)
	}
	_, profile, p, err := r.profileOf(ctx, task)
	switch {
	case err != nil:
		return "", err
	case !p.Consent.Covers(task.Classes...):
		return "", ErrNoConsent
	case len(m.Data) > maxMaterial:
		return "", ErrTooLong
	}
	return r.Jobs.Enqueue(ctx, Job{
		Task: name, Target: target, Provider: p.ID, ProviderName: p.Name, Model: profile.Model, Material: m, Base: base, By: by.UserID(),
	})
}

// Work runs the jobs that are due, a few at once, until none is left.
func (r *Runner) Work(ctx context.Context) error {
	for ctx.Err() == nil {
		jobs, err := r.Jobs.Claim(ctx, r.now(), lease, atOnce)
		if err != nil || len(jobs) == 0 {
			return err
		}
		failures := make([]error, len(jobs))
		var running sync.WaitGroup
		for i, job := range jobs {
			running.Go(func() { failures[i] = r.do(ctx, job) })
		}
		running.Wait()
		if err := errors.Join(failures...); err != nil {
			return err
		}
	}
	return nil
}

// Prune forgets the jobs that ended a month ago.
func (r *Runner) Prune(ctx context.Context) error { return r.Jobs.Prune(ctx, r.now().Add(-kept)) }

// do runs one job to its end, or puts it back in the queue. Only a failure to record it is an error.
func (r *Runner) do(ctx context.Context, j Job) error {
	result, err := r.answer(ctx, j)
	ctx = context.WithoutCancel(ctx) // the end is written also when the server is stopping
	var failed *CallError
	switch {
	case err == nil:
		return r.Jobs.End(ctx, j.ID, Done, result, "")
	case errors.Is(err, ErrStopped):
		return nil
	case errors.As(err, &failed) && failed.Retry && j.Attempts < maxAttempts:
		return r.Jobs.Retry(ctx, j.ID, r.now().Add(max(backoff(j.Attempts), failed.After)), sentence(err))
	}
	var internal error
	reason, ok := explain(err)
	if !ok {
		reason, internal = "Something went wrong on the server.", fmt.Errorf("AI job %s: %w", j.ID, err)
	}
	return errors.Join(internal, r.Jobs.End(ctx, j.ID, Failed, nil, reason))
}

func backoff(attempts int) time.Duration { return 15 * time.Second << (2 * (attempts - 1)) } // 15 s, 1 min

// answer asks the model and returns its answer, checked.
func (r *Runner) answer(ctx context.Context, j Job) (json.RawMessage, error) {
	task, ok := TaskNamed(j.Task)
	if !ok {
		return nil, ErrTaskOff
	}
	settings, profile, p, err := r.profileOf(ctx, task)
	if err != nil {
		return nil, err
	}
	if p.ID != j.Provider {
		return nil, errMoved
	}
	profile.Model = j.Model
	// Read before the image is fetched, so that nothing is prepared for a provider that may not have it;
	// Connect reads it again right before the request.
	if !p.Consent.Covers(task.Classes...) {
		return nil, ErrNoConsent
	}
	image, err := r.imageOf(ctx, j.Material.Image)
	if err != nil {
		return nil, err
	}
	question := task.Completion(j.Material.Data, image, profile)
	answer, err := r.call(ctx, j, task, settings, question)
	if err != nil {
		return nil, err
	}
	return answer.JSON, task.accept(answer.JSON)
}

func (r *Runner) imageOf(ctx context.Context, id string) (*Image, error) {
	if id == "" {
		return nil, nil //nolint:nilnil // most tasks have no image
	}
	ctx, cancel := context.WithTimeout(ctx, imageTimeout)
	defer cancel()
	image, err := r.Images.Image(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errImage, err)
	}
	return image, nil
}

var (
	errMoved  = errors.New("the task was given to another provider: ask again")
	errImage  = errors.New("the image cannot be read")
	errAnswer = errors.New("the model's answer does not have the form the task asks for")
)

func (t Task) accept(answer json.RawMessage) error {
	if t.Check(answer) != nil {
		return errAnswer
	}
	return nil
}

// call reserves, sends and settles one request.
func (r *Runner) call(ctx context.Context, j Job, task Task, settings Settings, question Completion) (Answer, error) {
	limits := settings.Tasks[task.Name].Limit
	worst := question.worst()
	micros, priced := settings.cost(question.Model, worst)
	if !priced && (settings.Limit.Amount != nil || limits.Amount != nil) {
		return Answer{}, ErrNoPrice
	}
	c := Call{
		ID: newID(), JobID: j.ID, Task: j.Task, Target: j.Target, ProviderName: j.ProviderName, Model: question.Model, By: j.By,
		Usage: worst, Micros: micros,
	}
	if err := r.Jobs.Reserve(ctx, c, month(r.now()), settings.Limit, limits); err != nil {
		return Answer{}, err
	}
	after := context.WithoutCancel(ctx)
	client, _, err := r.Providers.Connect(ctx, j.Provider, task.Classes...)
	if err != nil {
		if stuck := r.Jobs.Release(after, c.ID); stuck != nil {
			return Answer{}, stuck
		}
		return Answer{}, err
	}
	answer, err := client.Complete(ctx, question)
	o := Outcome{State: Settled, Model: answer.Model, Usage: answer.Usage}
	var failed *CallError
	if errors.As(err, &failed) && failed.Unsure && answer.Usage == (Usage{}) {
		o.State, o.Usage = Unsure, worst
	}
	o.Micros, _ = settings.cost(question.Model, o.Usage)
	if lost := r.Jobs.Settle(after, c.ID, o, spent(ctx, c, o, err)); lost != nil {
		return Answer{}, lost // what cannot be accounted for is not used, nor tried again
	}
	return answer, err
}

// spent is the audit line of a call: who asked, what for, what it used. Neither the content nor the
// answer is in it.
func spent(ctx context.Context, c Call, o Outcome, err error) audit.Event {
	detail := map[string]any{
		"ai": true, "task": c.Task, "provider": c.ProviderName, "model": c.Model, "outcome": "answered",
		"input_tokens": o.Usage.Input, "output_tokens": o.Usage.Output, "cost_micros": o.Micros, "job": c.JobID,
	}
	if err != nil {
		detail["outcome"], detail["reason"] = "failed", err.Error()
	}
	e := audit.New(ctx, audit.Actor{Kind: audit.User, ID: c.By}, "ai.call", c.Target)
	e.Detail, _ = json.Marshal(detail) // strings and numbers always encode
	return e
}

// known are the failures with words for people. Any other is the server's own, and goes to its log.
var known = []error{
	ErrNoConsent, ErrNoKey, ErrUnavailable, ErrUnreadable, ErrTaskOff, ErrBudget, ErrNoModel, ErrTooLong, ErrNoPrice,
	errMoved, errImage, errAnswer,
}

func explain(err error) (string, bool) {
	var failed *CallError
	if errors.As(err, &failed) {
		return sentence(failed), true
	}
	for _, k := range known {
		if errors.Is(err, k) {
			return sentence(k), true
		}
	}
	return "", false
}

// Told turns what keeps a task from running into a problem with its reason.
func Told(err error) error {
	if words, ok := explain(err); ok {
		return problem.New(problem.Conflict, words)
	}
	return err
}
