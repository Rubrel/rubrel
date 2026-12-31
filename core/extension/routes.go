package extension

import (
	"net/http"
	"slices"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
)

// Routes returns the admin's routes of the modules, which the account handler serves to signed-in people
// only: like the accounts', they are not part of the public API, and a bearer token is refused.
//
//	GET    /admin/extensions        the modules and the extension points
//	PUT    /admin/extensions/{id}   accept what a module does
//	DELETE /admin/extensions/{id}   withdraw it: the module stops
func Routes(s *Administration) accountshttp.Extension {
	const (
		all = accountshttp.AdminPrefix + "extensions"
		one = all + "/{id}"
	)
	r := routes{s}
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"GET " + all: r.list, "PUT " + one: r.accept, "DELETE " + one: r.withdraw,
	}}
}

type routes struct{ s *Administration }

type capabilityView struct {
	// ID is what is sent back to accept it.
	ID       string `json:"id"`
	Kind     Kind   `json:"kind"`
	Target   string `json:"target"`
	Accepted bool   `json:"accepted"`
}

type moduleView struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	Version      string           `json:"version"`
	Core         bool             `json:"core"`
	State        State            `json:"state"`
	Restart      bool             `json:"restart"`
	Failures     int64            `json:"failures"`
	Capabilities []capabilityView `json:"capabilities"`
	AcceptedAt   *time.Time       `json:"accepted_at"`
}

func viewOf(m Status, a Acceptance) moduleView {
	v := moduleView{ID: m.Manifest.ID, Name: m.Manifest.Name, Description: m.Manifest.Description, Version: m.Manifest.Version,
		Core: m.Core, State: m.State, Restart: m.Restart, Failures: m.Failures}
	for _, c := range m.Manifest.Capabilities {
		v.Capabilities = append(v.Capabilities, capabilityView{c.String(), c.Kind, c.Target, !slices.Contains(m.New, c)})
	}
	if !a.At.IsZero() {
		v.AcceptedAt = &a.At
	}
	return v
}

func (r routes) list(req *http.Request, by auth.Session) (any, error) {
	all, err := r.s.Modules(req.Context(), by)
	if err != nil {
		return nil, err
	}
	modules := make([]moduleView, len(all.Modules))
	for i, m := range all.Modules {
		modules[i] = viewOf(m, all.Accepted[m.Manifest.ID])
	}
	return map[string]any{"modules": modules, "points": Points()}, nil
}

func (r routes) accept(req *http.Request, by auth.Session) (any, error) {
	var body struct {
		Capabilities []string `json:"capabilities"`
	}
	if err := accountshttp.Read(req, &body); err != nil {
		return nil, err
	}
	return nil, r.s.Accept(req.Context(), by, req.PathValue("id"), body.Capabilities)
}

func (r routes) withdraw(req *http.Request, by auth.Session) (any, error) {
	return nil, r.s.Withdraw(req.Context(), by, req.PathValue("id"))
}
