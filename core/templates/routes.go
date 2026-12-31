package templates

import (
	"net/http"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/permission"
)

// Routes returns the admin's template routes, which only signed-in people reach.
func Routes(s *Service) accountshttp.Extension {
	const (
		list  = accountshttp.AdminPrefix + "collections/{collection}/templates"
		start = list + "/start"
		one   = accountshttp.AdminPrefix + "templates/{id}"
	)
	r := routes{s}
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"GET " + list:   r.list,
		"POST " + list:  r.save,
		"PUT " + start:  r.start,
		"DELETE " + one: r.delete,
	}}
}

type routes struct{ s *Service }

func (r routes) list(req *http.Request, by auth.Session) (any, error) {
	all, err := r.s.List(req.Context(), by, req.PathValue("collection"))
	if err != nil {
		return nil, err
	}
	start, err := r.s.Start(req.Context(), req.PathValue("collection"), all)
	if err != nil {
		return nil, err
	}
	scope, ok := by.Principal.Scope(Manage)
	return map[string]any{"templates": all, "start": start, "can_manage": ok && scope == permission.All}, nil
}

func (r routes) save(req *http.Request, by auth.Session) (any, error) {
	var b struct {
		Entry       string `json:"entry"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	return r.s.SaveEntry(req.Context(), by, req.PathValue("collection"), b.Entry, b.Name, b.Description)
}

func (r routes) start(req *http.Request, by auth.Session) (any, error) {
	var b struct {
		Template string `json:"template"`
	}
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	return nil, r.s.SetStart(req.Context(), by, req.PathValue("collection"), b.Template)
}

func (r routes) delete(req *http.Request, by auth.Session) (any, error) {
	return nil, r.s.Delete(req.Context(), by, req.PathValue("id"))
}
