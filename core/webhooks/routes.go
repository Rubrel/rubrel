package webhooks

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/problem"
)

// Routes returns the admin's webhook routes, which the account handler serves to signed-in people
// only: like the accounts', they are not part of the public API, and a bearer token is refused.
func Routes(s *Service) accountshttp.Extension {
	const (
		hooks = accountshttp.AdminPrefix + "webhooks"
		hook  = hooks + "/{id}"
	)
	r := routes{s}
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"GET " + hooks:                r.list,
		"POST " + hooks:               r.create,
		"GET " + hook:                 r.get,
		"PUT " + hook:                 r.update,
		"DELETE " + hook:              r.delete,
		"POST " + hook + "/secret":    r.rotate,
		"POST " + hook + "/test":      r.test,
		"GET " + hook + "/deliveries": r.deliveries,
	}}
}

type routes struct{ s *Service }

type webhookView struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	URL          string    `json:"url"`
	Events       []Event   `json:"events"`
	Collections  []string  `json:"collections"`
	Enabled      bool      `json:"enabled"`
	SecretPrefix string    `json:"secret_prefix"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	// Secret is set once, when the secret is made.
	Secret string `json:"secret,omitempty"`
}

func viewOf(w Webhook) webhookView {
	return webhookView{ID: w.ID, Name: w.Name, URL: w.URL, Events: w.Events, Collections: nonNil(w.Collections), Enabled: w.Enabled,
		SecretPrefix: w.SecretPrefix, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type deliveryView struct {
	ID             string     `json:"id"`
	Event          Event      `json:"event"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	NextAttemptAt  *time.Time `json:"next_attempt_at"`
	ResponseStatus int        `json:"response_status"`
	DurationMS     int64      `json:"duration_ms"`
	Error          string     `json:"error"`
	CreatedAt      time.Time  `json:"created_at"`
	AttemptedAt    *time.Time `json:"attempted_at"`
	DeliveredAt    *time.Time `json:"delivered_at"`
}

func optional(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func deliveryOf(d Delivery) deliveryView {
	v := deliveryView{ID: d.ID, Event: d.Event, Status: d.Status, Attempts: d.Attempts, ResponseStatus: d.ResponseStatus,
		DurationMS: d.Duration.Milliseconds(), Error: d.Error, CreatedAt: d.CreatedAt,
		AttemptedAt: optional(d.AttemptedAt), DeliveredAt: optional(d.DeliveredAt)}
	if d.Status == Pending {
		v.NextAttemptAt = &d.NextAttemptAt
	}
	return v
}

type body struct {
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Events      []Event  `json:"events"`
	Collections []string `json:"collections"`
	Enabled     *bool    `json:"enabled"`
}

func (b body) input() Input {
	return Input{Name: b.Name, URL: b.URL, Events: b.Events, Collections: b.Collections, Enabled: b.Enabled == nil || *b.Enabled}
}

// unavailable tells the admin why, in words, when the server cannot keep a secret.
func unavailable(err error) error {
	if errors.Is(err, ErrUnavailable) {
		return problem.New(problem.Conflict, err.Error()+".")
	}
	return err
}

func (r routes) list(req *http.Request, by auth.Session) (any, error) {
	all, err := r.s.List(req.Context(), by)
	if err != nil {
		return nil, err
	}
	views := make([]webhookView, len(all))
	for i, w := range all {
		views[i] = viewOf(w)
	}
	return map[string]any{"webhooks": views, "events": Events, "ready": r.s.Sealer != nil}, nil
}

func (r routes) get(req *http.Request, by auth.Session) (any, error) {
	w, err := r.s.Get(req.Context(), by, req.PathValue("id"))
	return viewOf(w), err
}

func (r routes) create(req *http.Request, by auth.Session) (any, error) {
	var b body
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	w, secret, err := r.s.Create(req.Context(), by, b.input())
	if err != nil {
		return nil, unavailable(err)
	}
	v := viewOf(w)
	v.Secret = secret.Reveal()
	return v, nil
}

func (r routes) update(req *http.Request, by auth.Session) (any, error) {
	var b body
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	w, err := r.s.Update(req.Context(), by, req.PathValue("id"), b.input())
	return viewOf(w), err
}

func (r routes) delete(req *http.Request, by auth.Session) (any, error) {
	return nil, r.s.Delete(req.Context(), by, req.PathValue("id"))
}

func (r routes) rotate(req *http.Request, by auth.Session) (any, error) {
	secret, err := r.s.Rotate(req.Context(), by, req.PathValue("id"))
	if err != nil {
		return nil, unavailable(err)
	}
	return map[string]string{"secret": secret.Reveal()}, nil
}

func (r routes) test(req *http.Request, by auth.Session) (any, error) {
	return nil, r.s.Test(req.Context(), by, req.PathValue("id"))
}

func (r routes) deliveries(req *http.Request, by auth.Session) (any, error) {
	limit := 50
	if raw := req.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			return nil, problem.New(problem.InvalidQuery, "limit is a number from 1 to 200.")
		}
		limit = n
	}
	all, err := r.s.Deliveries(req.Context(), by, req.PathValue("id"), limit)
	if err != nil {
		return nil, err
	}
	views := make([]deliveryView, len(all))
	for i, d := range all {
		views[i] = deliveryOf(d)
	}
	return map[string]any{"deliveries": views}, nil
}
