package assist

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

// Routes returns the admin's routes, served to signed-in people only.
func Routes(s *Service) accountshttp.Extension {
	const root = accountshttp.AdminPrefix + "ai/"
	r := routes{s}
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"GET " + root + "assist":                     r.about,
		"POST " + root + "assist":                    r.ask,
		"POST " + root + "suggestions/{id}/approval": byID(s.Approve),
		"DELETE " + root + "suggestions/{id}":        byID(s.Reject),
	}}
}

type routes struct{ s *Service }

func byID(do func(context.Context, string) error) accountshttp.SignedIn {
	return func(req *http.Request, _ auth.Session) (any, error) {
		return nil, told(do(req.Context(), req.PathValue("id")))
	}
}

type jobView struct {
	Task   string `json:"task"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type suggestionView struct {
	ID       string          `json:"id"`
	Task     string          `json:"task"`
	Provider string          `json:"provider"`
	Model    string          `json:"model"`
	Before   json.RawMessage `json:"before"`
	After    json.RawMessage `json:"after"`
	Created  time.Time       `json:"created_at"`
	Decided  *time.Time      `json:"decided_at"`
}

func viewsOf(all []ai.Suggestion) []suggestionView {
	views := make([]suggestionView, len(all))
	for i, g := range all {
		views[i] = suggestionView{g.ID, g.Task, g.ProviderName, g.Model, g.Before, g.After, g.Created, g.Decided}
	}
	return views
}

func (r routes) about(req *http.Request, _ auth.Session) (any, error) {
	o, err := r.s.About(req.Context(), req.URL.Query().Get("target"))
	if err != nil {
		return nil, told(err)
	}
	jobs := make([]jobView, len(o.Jobs))
	for i, j := range o.Jobs {
		jobs[i] = jobView{j.Task, j.Status, j.Reason}
	}
	return map[string]any{
		"tasks": append([]string{}, o.Tasks...), "jobs": jobs, "suggestions": viewsOf(o.Suggestions), "applied": viewsOf(o.Applied),
	}, nil
}

func (r routes) ask(req *http.Request, _ auth.Session) (any, error) {
	var b struct {
		Target string `json:"target"`
		Task   string `json:"task"`
	}
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	return nil, told(r.s.Ask(req.Context(), b.Target, b.Task))
}

// told maps the errors of the services to what the admin shows.
func told(err error) error {
	switch {
	case errors.Is(err, ErrStale):
		return problem.New(problem.Conflict, "What this suggestion would replace has changed since. Ask again.")
	case errors.Is(err, content.ErrConflict):
		return problem.New(problem.Conflict, "The entry changed meanwhile. Reload it.")
	case errors.Is(err, content.ErrNotFound), errors.Is(err, media.ErrNotFound):
		return permission.ErrNotFound
	case errors.Is(err, content.ErrForbidden), errors.Is(err, media.ErrForbidden):
		return permission.ErrForbidden
	case errors.Is(err, content.ErrInvalid):
		return problem.From(err) // with the fields that refuse it
	case errors.Is(err, media.ErrInvalid):
		return problem.New(problem.ValidationFailed, "This suggestion cannot be saved here.")
	}
	return ai.Told(err)
}
