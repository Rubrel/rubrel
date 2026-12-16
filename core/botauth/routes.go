package botauth

import (
	"net/http"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/problem"
)

// Routes returns the admin's routes for agent traffic, which the account handler serves to signed-in
// people only: a bearer token is refused.
func Routes(s *Service) accountshttp.Extension {
	const (
		base   = accountshttp.AdminPrefix + "agent-traffic"
		agents = base + "/agents"
		agent  = agents + "/{id}"
	)
	r := routes{s}
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"GET " + base:               r.overview,
		"PUT " + base + "/settings": r.settings,
		"POST " + agents:            r.create,
		"PUT " + agent:              r.update,
		"DELETE " + agent:           r.delete,
	}}
}

type routes struct{ s *Service }

type agentView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Origin string `json:"origin"`
	Token  string `json:"token"`
	Policy Policy `json:"policy"`
	Rate   int    `json:"rate"`
}

func viewOf(a Agent) agentView {
	return agentView{ID: a.ID, Name: a.Name, Origin: a.Origin, Token: a.Token, Policy: a.Policy, Rate: a.Rate}
}

type settingsView struct {
	DefaultPolicy Policy `json:"default_policy"`
	DefaultRate   int    `json:"default_rate"`
	RetentionDays int    `json:"retention_days"`
}

type trafficView struct {
	Agent    string    `json:"agent"`
	Class    string    `json:"class"`
	Decision string    `json:"decision"`
	Reason   string    `json:"reason"`
	Requests int64     `json:"requests"`
	LastSeen time.Time `json:"last_seen"`
}

func (r routes) overview(req *http.Request, by auth.Session) (any, error) {
	days := 7
	if raw := req.URL.Query().Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxDays {
			return nil, problem.New(problem.InvalidQuery, "days is a number from 1 to "+strconv.Itoa(maxDays)+".")
		}
		days = n
	}
	o, err := r.s.Overview(req.Context(), by, days)
	if err != nil {
		return nil, err
	}
	agents := make([]agentView, len(o.Agents))
	for i, a := range o.Agents {
		agents[i] = viewOf(a)
	}
	traffic := make([]trafficView, len(o.Traffic))
	for i, t := range o.Traffic {
		traffic[i] = trafficView(t)
	}
	return map[string]any{
		"agents":   agents,
		"settings": settingsView(o.Settings),
		"traffic":  traffic, "checking": o.Checking, "days": o.Days,
	}, nil
}

type agentBody struct {
	Name   string `json:"name"`
	Origin string `json:"origin"`
	Token  string `json:"token"`
	Policy Policy `json:"policy"`
	Rate   int    `json:"rate"`
}

func (b agentBody) agent() Agent {
	return Agent{Name: b.Name, Origin: b.Origin, Token: b.Token, Policy: b.Policy, Rate: b.Rate}
}

func (r routes) create(req *http.Request, by auth.Session) (any, error) {
	var b agentBody
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	a, err := r.s.CreateAgent(req.Context(), by, b.agent())
	return viewOf(a), err
}

func (r routes) update(req *http.Request, by auth.Session) (any, error) {
	var b agentBody
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	a, err := r.s.UpdateAgent(req.Context(), by, req.PathValue("id"), b.agent())
	return viewOf(a), err
}

func (r routes) delete(req *http.Request, by auth.Session) (any, error) {
	return nil, r.s.DeleteAgent(req.Context(), by, req.PathValue("id"))
}

func (r routes) settings(req *http.Request, by auth.Session) (any, error) {
	var b settingsView
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	s, err := r.s.SaveSettings(req.Context(), by, Settings(b))
	return settingsView(s), err
}
