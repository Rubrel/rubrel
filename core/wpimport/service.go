package wpimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/permission"
)

// Run states.
const (
	Running     = "running"
	Done        = "done"
	Failed      = "failed"
	Interrupted = "interrupted"
)

// Run is one import, or one dry run: what was asked, how far it went and what came of it.
type Run struct {
	ID string `json:"id"`
	// Kind is "wxr" or "rest".
	Kind       string     `json:"kind"`
	Site       string     `json:"site"`
	DryRun     bool       `json:"dry_run"`
	Status     string     `json:"status"`
	Options    Options    `json:"options"`
	Report     *Report    `json:"report"`
	Error      string     `json:"error"`
	StartedBy  string     `json:"started_by"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// Options say how to import. The zero value imports every type into the collection of its name.
type Options struct {
	// Types maps a post type to a collection handle; "" leaves the type out. A type not listed goes to
	// the collection of its name (or its plural) when there is one.
	Types map[string]string `json:"types,omitempty"`
	// Taxonomies does the same for taxonomies; terms become entries of a classification collection.
	Taxonomies map[string]string `json:"taxonomies,omitempty"`
	// CreateCollections makes the collections that are missing, for a person who may change the schema.
	CreateCollections bool `json:"create_collections,omitempty"`
	// Media is "referenced" (the default: the files the content uses), "all" or "none".
	Media string `json:"media,omitempty"`
	// Locale is the language of the imported entries; empty is the site's default.
	Locale string `json:"locale,omitempty"`
	// SkipRedirects leaves out the redirects from the old addresses.
	SkipRedirects bool `json:"skip_redirects,omitempty"`
}

// Request starts a run.
type Request struct {
	// Kind is "wxr" (an uploaded file, File) or "rest" (a site, URL).
	Kind   string `json:"kind"`
	File   string `json:"file,omitempty"`
	URL    string `json:"url,omitempty"`
	DryRun bool   `json:"dry_run"`
	Options
}

// Mapping is what a source item became.
type Mapping struct {
	Kind, SourceID, TargetID, Collection, Fingerprint string
}

// Store keeps runs and the map from sources to what they became. A run's start and end are written with
// their audit line in one transaction.
type Store interface {
	// CreateRun stores a running run and its audit line, which targets the new run.
	CreateRun(ctx context.Context, r Run, e audit.Event) (Run, error)
	// Progress stores the report so far.
	Progress(ctx context.Context, id string, report *Report) error
	// Finish ends a run with its audit line.
	Finish(ctx context.Context, id, status, failure string, report *Report, e audit.Event) error
	Run(ctx context.Context, id string) (Run, error)
	Runs(ctx context.Context, limit int) ([]Run, error)
	// Interrupt marks the runs a stopped server left running.
	Interrupt(ctx context.Context) error
	Mapped(ctx context.Context, site, kind, sourceID string) (Mapping, bool, error)
	Map(ctx context.Context, site, runID string, m Mapping) error
	// Record appends a line of the audit log: a refusal.
	Record(ctx context.Context, e audit.Event) error
}

// Entries is what the import needs of the content service, which checks the caller's permissions.
type Entries interface {
	Collection(ctx context.Context, handle string) (content.Collection, error)
	Definition(ctx context.Context, collection string) (content.Definition, error)
	CompileModel(ctx context.Context, m model.Model) (json.RawMessage, error)
	CreateCollection(ctx context.Context, c content.Collection, schema json.RawMessage) (content.Collection, error)
	CreateEntry(ctx context.Context, e content.Entry) (content.Entry, error)
	UpdateEntry(ctx context.Context, e content.Entry) (content.Entry, error)
	Entry(ctx context.Context, collection, id string) (content.Entry, error)
}

// Library is what the import needs of the media service: every file goes through Ingest, which sniffs
// its type, decodes images and applies the limits.
type Library interface {
	Ingest(ctx context.Context, u media.Upload) (media.Asset, error)
	Describe(ctx context.Context, id string, d media.Description) (media.Asset, error)
	Asset(ctx context.Context, id string) (media.Asset, error)
}

// ErrRedirectRefused is a redirect the site cannot hold: a path it answers itself, or one that would chain.
var ErrRedirectRefused = errors.New("wpimport: redirect refused")

// Redirects adds the redirects from the old addresses.
type Redirects interface {
	AddRedirect(ctx context.Context, from, to string) error
}

// Freshness tells whether a session proved the identity of its user recently; *auth.Sessions does.
type Freshness interface {
	Fresh(auth.Session) bool
}

// Service starts and follows imports. It runs one at a time.
type Service struct {
	Store     Store
	Entries   Entries
	Library   Library
	Redirects Redirects
	// Fetch is the guarded client of core/outbound: the only way anything is read from another site.
	Fetch    Fetcher
	Uploads  *Uploads
	Sessions Freshness
	Limits   Limits
	// PathOf gives the address of an entry under a URL pattern.
	PathOf func(pattern, slug, locale string) (string, bool)

	mu      sync.Mutex
	running bool
	stop    context.CancelFunc
	wg      sync.WaitGroup
}

var manage = capability.Permission{Resource: "imports", Action: capability.Manage}

// Open marks the runs an earlier server left going as interrupted, and keeps the files of a day.
func (s *Service) Open(ctx context.Context) error {
	if s.Uploads != nil {
		s.Uploads.Sweep(24 * time.Hour)
	}
	return s.Store.Interrupt(ctx)
}

// Close stops the run going, which ends as interrupted, and waits for it.
func (s *Service) Close() {
	s.mu.Lock()
	if s.stop != nil {
		s.stop()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// Wait returns when no run is going: for tests, and for a caller that stops the server.
func (s *Service) Wait() { s.wg.Wait() }

// check lets a person with the permission through. A request that makes this server read another site
// asks for a recent proof of identity, as a webhook does.
func (s *Service) check(ctx context.Context, by auth.Session, action string, sensitive bool) error {
	scope, ok := by.Principal.Scope(manage)
	var err error
	switch {
	case !ok || scope != permission.All:
		err = fmt.Errorf("%s required: %w", manage, permission.ErrForbidden)
	case sensitive && !s.Sessions.Fresh(by):
		err = accounts.ErrReauth
	default:
		return nil
	}
	reason := "permission"
	if errors.Is(err, accounts.ErrReauth) {
		reason = "reauthentication"
	}
	e := audit.New(ctx, by.Principal.AuditActor(), action, "")
	e.Detail, _ = json.Marshal(map[string]string{"outcome": "refused", "reason": reason}) // strings always encode
	if lost := s.Store.Record(context.WithoutCancel(ctx), e); lost != nil {
		return errors.Join(err, lost)
	}
	return err
}

// Upload keeps an export file for a run to read.
func (s *Service) Upload(ctx context.Context, by auth.Session, r io.Reader) (id string, size int64, err error) {
	if err := s.check(ctx, by, "imports.upload", false); err != nil {
		return "", 0, err
	}
	s.Uploads.Sweep(24 * time.Hour)
	return s.Uploads.Save(r)
}

// Runs lists the latest runs.
func (s *Service) Runs(ctx context.Context, by auth.Session) ([]Run, error) {
	if err := s.check(ctx, by, "imports.list", false); err != nil {
		return nil, err
	}
	runs, err := s.Store.Runs(ctx, 20)
	for i := range runs {
		// A report can be long: the screen asks for one run to read its lines.
		if runs[i].Report != nil {
			runs[i].Report.Lines = []Line{}
		}
	}
	return runs, err
}

// Get returns a run with its report.
func (s *Service) Get(ctx context.Context, by auth.Session, id string) (Run, error) {
	if err := s.check(ctx, by, "imports.get", false); err != nil {
		return Run{}, err
	}
	return s.Store.Run(ctx, id)
}

// source opens what a request names.
func (s *Service) source(r Request) (Source, error) {
	switch r.Kind {
	case "wxr":
		if _, err := s.Uploads.Open(r.File); err != nil {
			return nil, err
		}
		return NewWXR(func() (io.ReadCloser, error) { return s.Uploads.Open(r.File) }, s.Limits), nil
	case "rest":
		return NewREST(r.URL, s.Fetch, s.Limits)
	}
	return nil, fmt.Errorf("%w: the source is a WXR file or a site's REST API", ErrInvalid)
}

func (o Options) check() error {
	switch o.Media {
	case "", "referenced", "all", "none":
	default:
		return fmt.Errorf("%w: media is referenced, all or none", ErrInvalid)
	}
	for _, handle := range append(mapValues(o.Types), mapValues(o.Taxonomies)...) {
		if handle != "" && slugify(handle) != handle {
			return fmt.Errorf("%w: %q is not a collection handle", ErrInvalid, handle)
		}
	}
	return nil
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// Start begins a run and returns it while it goes: its report fills as it advances. A run made for real
// brings content in as drafts, as the person who asked, and never publishes.
func (s *Service) Start(ctx context.Context, by auth.Session, req Request) (Run, error) {
	// Whatever the run writes, the services check as this person.
	ctx = auth.WithPrincipal(ctx, by.Principal)
	if err := s.check(ctx, by, "imports.start", true); err != nil {
		return Run{}, err
	}
	if err := req.check(); err != nil {
		return Run{}, err
	}
	src, err := s.source(req)
	if err != nil {
		return Run{}, err
	}
	// Reading the head of the file or the site's first answer tells the site, so a bad source is
	// refused now and not by a run that fails at once.
	site := src.Site()
	if site == "" {
		return Run{}, fmt.Errorf("%w: the source does not say which site it is", ErrInvalid)
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return Run{}, ErrBusy
	}
	s.running = true
	s.mu.Unlock()
	started := Run{Kind: req.Kind, Site: site, DryRun: req.DryRun, Status: Running, Options: req.Options, Report: newReport(req.DryRun), StartedBy: by.Principal.UserID()}
	e := audit.New(ctx, by.Principal.AuditActor(), "imports.start", "")
	e.Detail, _ = json.Marshal(map[string]any{"kind": req.Kind, "site": site, "dry_run": req.DryRun, "options": req.Options}) // plain values always encode
	run, err := s.Store.CreateRun(ctx, started, e)
	if err != nil {
		s.release()
		return Run{}, err
	}
	// The run outlives the request that started it, and keeps its principal: whatever it writes, the
	// services check as that person.
	owned := run
	runCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	s.mu.Lock()
	s.stop = stop
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer stop()
		defer s.release()
		s.execute(runCtx, by, owned, src)
	}()
	// The job owns the report from here: the caller gets its own, as it was at the start.
	view := run
	view.Report = newReport(req.DryRun)
	return view, nil
}

func (s *Service) release() {
	s.mu.Lock()
	s.running = false
	s.mu.Unlock()
}

// execute runs the job and records how it ended.
func (s *Service) execute(ctx context.Context, by auth.Session, run Run, src Source) {
	j := newJob(s, ctx, by, run, src)
	status, failure := Done, ""
	func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("import run panicked", "run", run.ID, "panic", r)
				status, failure = Failed, "An internal error stopped the run."
			}
		}()
		if err := j.process(); err != nil {
			// What the source got wrong is for the person to read; what the server got wrong is for its log.
			status, failure = Failed, "The run stopped on an internal error; the server log has the detail."
			if errors.Is(err, ErrInvalid) {
				failure = truncate(err.Error(), 300)
			} else {
				slog.Error("import run failed", "run", run.ID, "error", err)
			}
			if ctx.Err() != nil {
				status, failure = Interrupted, "The server stopped."
			}
		}
	}()
	e := audit.New(ctx, by.Principal.AuditActor(), "imports.finish", run.ID)
	e.Detail, _ = json.Marshal(map[string]any{"status": status, "dry_run": run.DryRun, "summary": j.report.Summary()}) // plain values always encode
	if err := s.Store.Finish(context.WithoutCancel(ctx), run.ID, status, failure, j.report, e); err != nil {
		slog.Error("import run not recorded", "run", run.ID, "error", err)
	}
}

// reason words an error for a line of the report, without anything a person should not read.
func reason(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, "\n"); i >= 0 {
		msg = msg[:i]
	}
	return truncate(msg, 200)
}
