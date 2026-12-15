package entrylock

import (
	"context"
	"net/http"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
)

// Routes returns the admin's lock routes, which only signed-in people reach: a token has no window.
func Routes(s *Service) accountshttp.Extension {
	const lock = accountshttp.AdminPrefix + "collections/{collection}/entries/{id}/lock"
	r := routes{s}
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"POST " + lock:           r.holding((*Service).Claim),
		"POST " + lock + "/take": r.holding((*Service).Take),
		"DELETE " + lock:         r.release,
	}}
}

type routes struct{ s *Service }

type windowBody struct {
	Tab string `json:"tab"`
}

type holderView struct {
	Name string `json:"name"`
	// You is true when the holder is the caller's own other window.
	You   bool      `json:"you"`
	Since time.Time `json:"since"`
	Beat  time.Time `json:"beat"`
}

type stateView struct {
	Held bool `json:"held"`
	// Holder is who has the entry when the caller does not.
	Holder *holderView `json:"holder,omitempty"`
	// Beat is how often the editor should repeat its claim, in seconds.
	Beat int `json:"beat"`
}

func view(by auth.Session, st State) stateView {
	v := stateView{Held: st.Held, Beat: int(TTL.Seconds()) / 3}
	if !st.Held {
		v.Holder = &holderView{Name: st.Holder.Name, You: st.Holder.UserID == by.Principal.UserID(), Since: st.Holder.Since, Beat: st.Holder.Beat}
	}
	return v
}

func window(req *http.Request) (string, error) {
	var b windowBody
	if err := accountshttp.Read(req, &b); err != nil {
		return "", err
	}
	return b.Tab, nil
}

// holding makes a route of what changes the lock: the window is read from the body, and the answer says
// who holds the lock afterwards.
func (r routes) holding(change func(*Service, context.Context, auth.Session, string, string, string) (State, error)) accountshttp.SignedIn {
	return func(req *http.Request, by auth.Session) (any, error) {
		tab, err := window(req)
		if err != nil {
			return nil, err
		}
		st, err := change(r.s, req.Context(), by, req.PathValue("collection"), req.PathValue("id"), tab)
		return view(by, st), err
	}
}

func (r routes) release(req *http.Request, by auth.Session) (any, error) {
	tab, err := window(req)
	if err != nil {
		return nil, err
	}
	return nil, r.s.Release(req.Context(), by, req.PathValue("collection"), req.PathValue("id"), tab)
}
