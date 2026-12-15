package wpimport

import (
	"errors"
	"net/http"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/problem"
)

// Routes returns the admin's import routes, which the account handler serves to signed-in people only:
// like the accounts', they are not part of the public API, and a bearer token is refused. The file route
// reads a body far larger than the others, within the limit of the service.
func Routes(s *Service) accountshttp.Extension {
	const (
		files = accountshttp.AdminPrefix + "import/files"
		runs  = accountshttp.AdminPrefix + "import/runs"
	)
	r := routes{s}
	return accountshttp.Extension{
		SignedIn: map[string]accountshttp.SignedIn{
			"POST " + files:         r.upload,
			"GET " + runs:           r.list,
			"POST " + runs:          r.start,
			"GET " + runs + "/{id}": r.get,
		},
		Limits: map[string]int64{"POST " + files: s.Uploads.Max + 1<<10},
	}
}

type routes struct{ s *Service }

// translate words what the service refuses.
func translate(err error) error {
	switch {
	case errors.Is(err, ErrBusy):
		return problem.New(problem.Conflict, "An import is already going: wait for it to end.")
	case errors.Is(err, ErrTooLarge):
		return problem.New(problem.ValidationFailed, err.Error()+".")
	case errors.Is(err, ErrInvalid):
		return problem.New(problem.ValidationFailed, err.Error())
	}
	return err
}

func (r routes) upload(req *http.Request, by auth.Session) (any, error) {
	id, size, err := r.s.Upload(req.Context(), by, req.Body)
	if err != nil {
		return nil, translate(err)
	}
	return map[string]any{"file": id, "size": size}, nil
}

func (r routes) list(req *http.Request, by auth.Session) (any, error) {
	runs, err := r.s.Runs(req.Context(), by)
	if err != nil {
		return nil, err
	}
	return map[string]any{"runs": runs, "limits": map[string]int64{"max_file": r.s.Uploads.Max}}, nil
}

func (r routes) start(req *http.Request, by auth.Session) (any, error) {
	var body Request
	if err := accountshttp.Read(req, &body); err != nil {
		return nil, err
	}
	run, err := r.s.Start(req.Context(), by, body)
	return run, translate(err)
}

func (r routes) get(req *http.Request, by auth.Session) (any, error) {
	return r.s.Get(req.Context(), by, req.PathValue("id"))
}
