package help

import (
	"net/http"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
)

// Routes returns the admin's help routes, which the account handler serves to signed-in people only:
// like the accounts', they are not part of the public API, and a bearer token is refused.
//
//	GET    /admin/help?locale=            the help the caller sees, and the tours the caller has seen
//	GET    /admin/help/entries?locale=    every key with what is shipped and what the site wrote (help.manage)
//	PUT    /admin/help/entries/{key}      override a key (help.manage)
//	DELETE /admin/help/entries/{key}      reset it to the shipped text (help.manage)
//	PUT    /admin/help/tours/{tour}       the caller has seen a tour
//	DELETE /admin/help/tours/{tour}       the tour starts again for the caller
func Routes(s *Service) accountshttp.Extension {
	const (
		root    = accountshttp.AdminPrefix + "help"
		entries = root + "/entries"
		tours   = root + "/tours/{tour}"
	)
	r := routes{s}
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"GET " + root:                  r.catalog,
		"GET " + entries:               r.rows,
		"PUT " + entries + "/{key}":    r.override,
		"DELETE " + entries + "/{key}": r.reset,
		"PUT " + tours:                 r.finish,
		"DELETE " + tours:              r.restart,
	}}
}

type routes struct{ s *Service }

// locale is the query's, English without one.
func locale(r *http.Request) string {
	if l := r.URL.Query().Get("locale"); l != "" {
		return l
	}
	return DefaultLocale
}

func (r routes) catalog(req *http.Request, by auth.Session) (any, error) {
	return r.s.Catalog(req.Context(), by, locale(req))
}

func (r routes) rows(req *http.Request, by auth.Session) (any, error) {
	rows, err := r.s.Rows(req.Context(), by, locale(req))
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []Row{}
	}
	return map[string]any{"entries": rows}, nil
}

func (r routes) override(req *http.Request, by auth.Session) (any, error) {
	var in Entry
	if err := accountshttp.Read(req, &in); err != nil {
		return nil, err
	}
	return nil, r.s.Override(req.Context(), by, req.PathValue("key"), locale(req), in)
}

func (r routes) reset(req *http.Request, by auth.Session) (any, error) {
	return nil, r.s.Reset(req.Context(), by, req.PathValue("key"), locale(req))
}

func (r routes) finish(req *http.Request, by auth.Session) (any, error) {
	return nil, r.s.Finish(req.Context(), by, req.PathValue("tour"))
}

func (r routes) restart(req *http.Request, by auth.Session) (any, error) {
	return nil, r.s.Restart(req.Context(), by, req.PathValue("tour"))
}
