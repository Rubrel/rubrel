// Package assist is what a person asks of AI in the admin, and decides on (F-IA-02, F-IA-04, F-MED-04,
// ADR 0099). A task is asked for one entry or one file, on what the person may read of it. Its result is a
// suggestion next to what it would replace. Approving it is an ordinary change, made by the content or media
// service with the permissions of whoever approves: a draft revision, never a publication.
//
// It is for signed-in people only. Tokens and agents reach none of it.
package assist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// Entries is the content service.
type Entries interface {
	Entry(ctx context.Context, collection, id string) (content.Entry, error)
	UpdateEntryIf(ctx context.Context, e content.Entry, expect content.Expect) (content.Entry, error)
	Locales(ctx context.Context) (content.Locales, error)
	TermFields(ctx context.Context, e content.Entry) ([]content.TermField, error)
	Terms(ctx context.Context, classification, locale string) ([]content.Term, error)
	SharedFields(ctx context.Context, e content.Entry) ([]string, error)
}

// Library is the media service.
type Library interface {
	Asset(ctx context.Context, id string) (media.Asset, error)
	Describe(ctx context.Context, id string, d media.Description) (media.Asset, error)
}

// Tasks is the runner of the AI tasks.
type Tasks interface {
	Offered(ctx context.Context) ([]string, error)
	Ask(ctx context.Context, by *auth.Principal, task, target string, m ai.Material, base json.RawMessage) (string, error)
}

// Suggestions keeps the suggestions and the jobs that make them.
type Suggestions interface {
	About(ctx context.Context, target string) ([]ai.Job, []ai.Suggestion, error)
	Suggestion(ctx context.Context, id string) (ai.Suggestion, error)
	Decide(ctx context.Context, id, status string, e audit.Event) error
}

// Service asks for suggestions and applies them. It is safe for concurrent use.
type Service struct {
	Tasks       Tasks
	Suggestions Suggestions
	Entries     Entries
	// Library is nil on a server without a media library.
	Library Library
	// Markdown writes the documents of an entry, and knows which props of a block are text.
	Markdown markdown.Writer
}

// ErrStale refuses to replace something other than what the suggestion was made for.
var ErrStale = errors.New("what this suggestion would replace has changed since: ask again")

// subject is what a task is about, as the person may see and change it.
type subject interface {
	// tasks names what can be done to it.
	tasks() []string
	// question is what a task sends, and what is there now of what it writes.
	question(ctx context.Context, task string) (ai.Material, error)
	current(task string) any
	apply(ctx context.Context, g ai.Suggestion) error
	// open tells that nothing of it is hidden from the person, so that nothing a suggestion says can be.
	open() bool
}

// subject reads a target, "assets/<id>" or "entries/<collection>/<id>", for a person who may change it.
func (s *Service) subject(ctx context.Context, target string) (subject, *auth.Principal, error) {
	by, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil, nil, permission.ErrForbidden
	}
	parts := strings.Split(target, "/")
	switch {
	case len(parts) == 2 && parts[0] == "assets" && s.Library != nil:
		a, err := s.Library.Asset(ctx, parts[1])
		if err != nil {
			return nil, nil, err
		}
		return file{s, a}, by, mayUpdate(by, capability.Permission{Resource: "assets", Action: capability.Update}, a.UploadedBy)
	case len(parts) == 3 && parts[0] == "entries":
		e, err := s.Entries.Entry(ctx, parts[1], parts[2])
		if err != nil {
			return nil, nil, err
		}
		update := capability.Permission{Resource: "entries", Qualifier: e.Collection, Action: capability.Update}
		if err := mayUpdate(by, update, e.AuthorID); err != nil {
			return nil, nil, err
		}
		found, err := s.entrySubject(ctx, e, by.RestrictedFields(e.Collection))
		return found, by, err
	}
	return nil, nil, permission.ErrNotFound
}

func mayUpdate(by *auth.Principal, update capability.Permission, owner string) error {
	scope, held := by.Scope(update)
	if !held || (scope == permission.Own && (owner == "" || owner != by.UserID())) {
		return permission.ErrForbidden
	}
	return nil
}

// Overview is what the admin shows of AI next to an entry or a file.
type Overview struct {
	// Tasks are those that are on and make sense here.
	Tasks       []string
	Jobs        []ai.Job
	Suggestions []ai.Suggestion
	// Applied are the approved suggestions whose text is still there.
	Applied []ai.Suggestion
}

// About returns what AI can do for a target, does and did.
func (s *Service) About(ctx context.Context, target string) (Overview, error) {
	subject, by, err := s.subject(ctx, target)
	if err != nil {
		return Overview{}, err
	}
	offered, err := s.Tasks.Offered(ctx)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{}
	o.Tasks = slices.DeleteFunc(subject.tasks(), func(task string) bool { return !slices.Contains(offered, task) })
	jobs, suggestions, err := s.Suggestions.About(ctx, target)
	if err != nil {
		return Overview{}, err
	}
	o.Jobs = jobs
	for _, g := range suggestions {
		switch {
		case !subject.open() && g.By != by.UserID():
			// It was made from what someone else may read.
		case g.Status == ai.Pending:
			o.Suggestions = append(o.Suggestions, g)
		case same(subject.current(g.Task), g.After):
			o.Applied = append(o.Applied, g)
		}
	}
	return o, nil
}

// Ask queues a task for a target.
func (s *Service) Ask(ctx context.Context, target, task string) error {
	subject, by, err := s.subject(ctx, target)
	if err != nil {
		return err
	}
	if !slices.Contains(subject.tasks(), task) {
		return fmt.Errorf("%w: %q does not apply here", permission.ErrInvalid, task)
	}
	material, err := subject.question(ctx, task)
	if err != nil {
		return err
	}
	base, err := json.Marshal(subject.current(task))
	if err != nil {
		return err
	}
	_, err = s.Tasks.Ask(ctx, by, task, target, material, base)
	return err
}

// Approve applies a suggestion with the permissions of whoever approves. It refuses when the value it would
// replace is no longer the one it was made for.
func (s *Service) Approve(ctx context.Context, id string) error {
	g, subject, by, err := s.pending(ctx, id)
	if err != nil {
		return err
	}
	if !same(subject.current(g.Task), g.Before) {
		return errors.Join(ErrStale, s.decide(ctx, by, g, ai.Stale))
	}
	if err := subject.apply(ctx, g); err != nil {
		return err
	}
	// Applied first: were the server to stop here, approving again would find the value changed.
	return s.decide(ctx, by, g, ai.Approved)
}

// Reject drops a suggestion.
func (s *Service) Reject(ctx context.Context, id string) error {
	g, _, by, err := s.pending(ctx, id)
	if err != nil {
		return err
	}
	return s.decide(ctx, by, g, ai.Rejected)
}

func (s *Service) pending(ctx context.Context, id string) (ai.Suggestion, subject, *auth.Principal, error) {
	g, err := s.Suggestions.Suggestion(ctx, id)
	if err != nil {
		return g, nil, nil, err
	}
	subject, by, err := s.subject(ctx, g.Target)
	switch {
	case err != nil:
	case !subject.open() && g.By != by.UserID():
		err = permission.ErrNotFound
	case g.Status != ai.Pending:
		err = fmt.Errorf("someone decided on this suggestion already: %w", permission.ErrConflict)
	case !slices.Contains(subject.tasks(), g.Task):
		err = permission.ErrForbidden
	}
	return g, subject, by, err
}

func (s *Service) decide(ctx context.Context, by *auth.Principal, g ai.Suggestion, status string) error {
	e := audit.New(ctx, by.AuditActor(), "ai.suggestions."+status, g.Target)
	e.Detail, _ = json.Marshal(map[string]any{"ai": true, "task": g.Task, "suggestion": g.ID, "model": g.Model}) // strings always encode
	return s.Suggestions.Decide(context.WithoutCancel(ctx), g.ID, status, e)
}

// same compares a value with a stored one, whatever the order of the keys.
func same(value any, stored json.RawMessage) bool {
	now, err := json.Marshal(value)
	var a, b any
	return err == nil && json.Unmarshal(now, &a) == nil && json.Unmarshal(stored, &b) == nil && fmt.Sprint(a) == fmt.Sprint(b)
}

type altText struct {
	Alt string `json:"alt"`
}

// file is a file of the media library.
type file struct {
	s     *Service
	asset media.Asset
}

func (file) open() bool { return true }

func (f file) tasks() []string {
	if !f.asset.IsImage() {
		return nil
	}
	return []string{ai.ImageAlt}
}

func (f file) current(string) any { return altText{f.asset.Alt} }

func (f file) question(ctx context.Context, _ string) (ai.Material, error) {
	languages, err := f.s.Entries.Locales(ctx)
	if err != nil {
		return ai.Material{}, err
	}
	data, err := json.Marshal(map[string]string{"language": languages.OrSingle().Default, "file": f.asset.Filename})
	return ai.Material{Data: data, Image: f.asset.ID}, err
}

func (f file) apply(ctx context.Context, g ai.Suggestion) error {
	var next altText
	if err := json.Unmarshal(g.After, &next); err != nil {
		return err
	}
	_, err := f.s.Library.Describe(ctx, f.asset.ID, media.Description{Alt: &next.Alt})
	return err
}
