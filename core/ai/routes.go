package ai

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/problem"
)

// Routes returns the admin's routes for the providers, served to signed-in people only: like the
// accounts', they are not part of the public API, and a bearer token is refused.
func Routes(s *Service) accountshttp.Extension {
	const (
		providers = accountshttp.AdminPrefix + "ai/providers"
		provider  = providers + "/{id}"
	)
	r := routes{s}
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"GET " + providers:                r.list,
		"POST " + providers:               r.create,
		"PUT " + provider:                 r.update,
		"DELETE " + provider:              byID(s.Delete),
		"PUT " + provider + "/key":        r.setKey,
		"DELETE " + provider + "/key":     byID(s.RemoveKey),
		"PUT " + provider + "/consent":    r.consent,
		"DELETE " + provider + "/consent": byID(s.Revoke),
		"POST " + provider + "/test":      r.test,
	}}
}

type routes struct{ s *Service }

// byID is a route that needs the provider's identifier and says nothing back.
func byID(do func(context.Context, auth.Session, string) error) accountshttp.SignedIn {
	return func(req *http.Request, by auth.Session) (any, error) {
		return nil, do(req.Context(), by, req.PathValue("id"))
	}
}

type consentView struct {
	Classes []Class   `json:"classes"`
	GivenBy string    `json:"given_by"`
	GivenAt time.Time `json:"given_at"`
}

type providerView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    Kind   `json:"kind"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	// Key says where the key comes from: "stored", "environment" or "none". The key itself is never here.
	Key     string       `json:"key"`
	KeyHint string       `json:"key_hint"`
	Consent *consentView `json:"consent"`
}

func (r routes) view(p Provider) providerView {
	v := providerView{ID: p.ID, Name: p.Name, Kind: p.Kind, BaseURL: p.BaseURL, Model: p.Model, Key: "none", KeyHint: p.KeyHint}
	if _, ok := r.s.EnvKeys.For(p); ok {
		v.Key = "environment"
	}
	if p.HasKey {
		v.Key = "stored"
	}
	if c := p.Consent; c != nil {
		v.Consent = &consentView{Classes: c.Classes, GivenBy: c.GivenByName, GivenAt: c.GivenAt}
	}
	return v
}

func (r routes) list(req *http.Request, by auth.Session) (any, error) {
	all, err := r.s.List(req.Context(), by)
	if err != nil {
		return nil, err
	}
	views := make([]providerView, len(all))
	for i, p := range all {
		views[i] = r.view(p)
	}
	return map[string]any{"providers": views, "kinds": Kinds, "classes": Classes, "can_store_keys": r.s.Sealer != nil}, nil
}

type body struct {
	Name    string `json:"name"`
	Kind    Kind   `json:"kind"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
}

func (r routes) create(req *http.Request, by auth.Session) (any, error) {
	var b body
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	id, err := r.s.Create(req.Context(), by, Input(b))
	return map[string]string{"id": id}, err
}

func (r routes) update(req *http.Request, by auth.Session) (any, error) {
	var b body
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	return nil, r.s.Update(req.Context(), by, req.PathValue("id"), Input(b))
}

func (r routes) setKey(req *http.Request, by auth.Session) (any, error) {
	var b struct {
		Key string `json:"key"`
	}
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	return nil, told(r.s.SetKey(req.Context(), by, req.PathValue("id"), b.Key))
}

func (r routes) consent(req *http.Request, by auth.Session) (any, error) {
	var b struct {
		BaseURL string  `json:"base_url"`
		Classes []Class `json:"classes"`
	}
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	return nil, r.s.Consent(req.Context(), by, req.PathValue("id"), Agreement(b))
}

func (r routes) test(req *http.Request, by auth.Session) (any, error) {
	models, err := r.s.Test(req.Context(), by, req.PathValue("id"))
	if err != nil {
		return nil, told(err)
	}
	return map[string]any{"models": models}, nil
}

// told turns what keeps a provider from being called into a problem with its reason.
func told(err error) error {
	var failed *CallError
	if errors.As(err, &failed) {
		return problem.New(problem.Conflict, sentence(failed))
	}
	for _, known := range []error{ErrNoConsent, ErrNoKey, ErrUnavailable, ErrUnreadable} {
		if errors.Is(err, known) {
			return problem.New(problem.Conflict, sentence(known))
		}
	}
	return err
}

func sentence(err error) string {
	words := err.Error()
	return strings.ToUpper(words[:1]) + words[1:] + "."
}
