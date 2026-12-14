package api

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/seo"
	"github.com/rubrel/rubrel/core/validation"
)

// The site's settings for search engines and agents, and its redirects (F-SEO-01, F-SEO-02,
// ADR 0051). Both are settings: they need settings.read or settings.manage, which tokens of agents
// and MCP clients can never hold to write.

var (
	readSettings   = capability.Permission{Resource: "settings", Action: capability.Read}
	manageSettings = capability.Permission{Resource: "settings", Action: capability.Manage}
)

// WithSEO turns on the settings and redirect routes. Without it they answer 404.
func WithSEO(service *seo.Service) HandlerOption { return func(h *Handlers) { h.seo = service } }

func (h *Handlers) seoAccess(ctx context.Context, p capability.Permission) error {
	if h.seo == nil {
		return Problem(ctx, problem.New(problem.NotFound, ""))
	}
	return h.authorize(ctx, p)
}

func seoProblem(ctx context.Context, err error) error {
	var invalid *validation.Error
	switch {
	case errors.As(err, &invalid):
		p := problem.New(problem.ValidationFailed, "Some settings are invalid.")
		for _, f := range invalid.Fields {
			p = p.With(problem.InvalidField{Pointer: f.Path, Code: f.Code, Detail: f.Message})
		}
		return Problem(ctx, p)
	case errors.Is(err, seo.ErrInvalid):
		return Problem(ctx, problem.New(problem.ValidationFailed, err.Error()))
	case errors.Is(err, seo.ErrNotFound):
		return Problem(ctx, problem.New(problem.NotFound, ""))
	case errors.Is(err, seo.ErrConflict):
		return Problem(ctx, problem.New(problem.Conflict, "This address is already redirected, or the redirect would chain with another one."))
	}
	return Problem(ctx, err)
}

// SEOSettingsOutput returns the settings.
type SEOSettingsOutput struct {
	Body seo.Settings
}

// GetSEOSettingsInput has no parameter.
type GetSEOSettingsInput struct{}

// GetSEOSettings returns the site's settings for search engines and agents.
func (h *Handlers) GetSEOSettings(ctx context.Context, _ *GetSEOSettingsInput) (*SEOSettingsOutput, error) {
	if err := h.seoAccess(ctx, readSettings); err != nil {
		return nil, err
	}
	settings, err := h.seo.Settings(ctx)
	if err != nil {
		return nil, seoProblem(ctx, err)
	}
	return &SEOSettingsOutput{Body: settings}, nil
}

// PutSEOSettingsInput replaces the settings. Their JSON Schema, core/seo/settings.schema.json, is
// what validates them.
type PutSEOSettingsInput struct {
	Body map[string]any
}

// PutSEOSettings replaces the settings; what is left out returns to its default.
func (h *Handlers) PutSEOSettings(ctx context.Context, in *PutSEOSettingsInput) (*SEOSettingsOutput, error) {
	if err := h.seoAccess(ctx, manageSettings); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(in.Body)
	if err != nil {
		return nil, seoProblem(ctx, err)
	}
	settings, err := h.seo.SaveSettings(ctx, raw)
	if err != nil {
		return nil, seoProblem(ctx, err)
	}
	return &SEOSettingsOutput{Body: settings}, nil
}

// Redirect is a redirect as the API returns it.
type Redirect struct {
	ID        string    `json:"id"`
	From      string    `json:"from" doc:"Old path of the site."`
	To        string    `json:"to" doc:"Path it now answers at."`
	Status    int       `json:"status" doc:"301 or 302."`
	Automatic bool      `json:"automatic" doc:"Made by the server when a published slug changed."`
	CreatedAt time.Time `json:"created_at"`
}

func redirectOf(r seo.Redirect) Redirect {
	return Redirect{ID: r.ID, From: r.From, To: r.To, Status: r.Status, Automatic: r.Automatic(), CreatedAt: r.CreatedAt}
}

func redirectsOf(all []seo.Redirect) []Redirect {
	out := make([]Redirect, 0, len(all))
	for _, r := range all {
		out = append(out, redirectOf(r))
	}
	return out
}

// ListRedirectsInput has no parameter.
type ListRedirectsInput struct{}

// ListRedirectsOutput lists the redirects.
type ListRedirectsOutput struct {
	Body struct {
		Redirects []Redirect `json:"redirects"`
	}
}

// ListRedirects lists the redirects, those written by hand first.
func (h *Handlers) ListRedirects(ctx context.Context, _ *ListRedirectsInput) (*ListRedirectsOutput, error) {
	if err := h.seoAccess(ctx, readSettings); err != nil {
		return nil, err
	}
	all, err := h.seo.Redirects(ctx)
	if err != nil {
		return nil, seoProblem(ctx, err)
	}
	out := &ListRedirectsOutput{}
	out.Body.Redirects = redirectsOf(all)
	return out, nil
}

// CreateRedirectInput adds a redirect between two paths of the site.
type CreateRedirectInput struct {
	Body struct {
		From   string `json:"from" maxLength:"512" doc:"Old path, such as /old-page."`
		To     string `json:"to" maxLength:"512" doc:"Path of this site to send to; another site is refused."`
		Status int    `json:"status,omitempty" doc:"301 (default) or 302."`
	}
}

// RedirectOutput returns one redirect.
type RedirectOutput struct {
	Body Redirect
}

// CreateRedirect adds a redirect.
func (h *Handlers) CreateRedirect(ctx context.Context, in *CreateRedirectInput) (*RedirectOutput, error) {
	added := seo.Redirect{From: in.Body.From, To: in.Body.To, Status: in.Body.Status}
	err := h.seoAccess(ctx, manageSettings)
	if err == nil {
		var failed error
		if added, failed = h.seo.AddRedirect(ctx, added); failed != nil {
			err = seoProblem(ctx, failed)
		}
	}
	if err != nil {
		return nil, err
	}
	return &RedirectOutput{Body: redirectOf(added)}, nil
}

// RedirectPath names a redirect in the path.
type RedirectPath struct {
	ID string `path:"id" maxLength:"40" doc:"ID of the redirect."`
}

// DeleteRedirect removes a redirect.
func (h *Handlers) DeleteRedirect(ctx context.Context, in *RedirectPath) (*struct{}, error) {
	err := h.seoAccess(ctx, manageSettings)
	if err == nil {
		if failed := h.seo.DeleteRedirect(ctx, in.ID); failed != nil {
			err = seoProblem(ctx, failed)
		}
	}
	return nil, err
}
