package ai

import (
	"net/http"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
)

// UseRoutes returns the admin's routes for what AI may do on the site, what it used and its jobs. Like
// Routes, they are for signed-in people who manage the settings.
func UseRoutes(r *Runner) accountshttp.Extension {
	const root = accountshttp.AdminPrefix + "ai/"
	return accountshttp.Extension{SignedIn: map[string]accountshttp.SignedIn{
		"GET " + root + "use":          r.use,
		"PUT " + root + "settings":     r.saveSettings,
		"DELETE " + root + "jobs/{id}": r.cancel,
	}}
}

// shown is how many of the latest jobs the admin lists.
const shown = 50

type taskView struct {
	Name      string  `json:"name"`
	Classes   []Class `json:"classes"`
	MaxTokens int     `json:"max_tokens"`
}

type jobView struct {
	ID       string     `json:"id"`
	Task     string     `json:"task"`
	Target   string     `json:"target"`
	Provider string     `json:"provider"`
	Model    string     `json:"model"`
	Status   string     `json:"status"`
	Reason   string     `json:"reason"`
	Attempts int        `json:"attempts"`
	Created  time.Time  `json:"created_at"`
	Ended    *time.Time `json:"ended_at"`
}

type useView struct {
	Settings Settings   `json:"settings"`
	Version  int        `json:"version"`
	Tasks    []taskView `json:"tasks"`
	Since    time.Time  `json:"since"`
	Use      []TaskUse  `json:"use"`
	Jobs     []jobView  `json:"jobs"`
}

func (r *Runner) use(req *http.Request, by auth.Session) (any, error) {
	ctx := req.Context()
	v := useView{Since: month(r.now()), Tasks: make([]taskView, len(Tasks))}
	for i, t := range Tasks {
		v.Tasks[i] = taskView{t.Name, t.Classes, t.MaxTokens}
	}
	err := r.Providers.run(ctx, by, "ai.use.read", "", func() (err error) {
		if v.Settings, v.Version, err = r.Providers.settings(ctx); err != nil {
			return err
		}
		if v.Use, err = r.Jobs.Use(ctx, v.Since); err != nil {
			return err
		}
		jobs, err := r.Jobs.Jobs(ctx, shown)
		v.Jobs = make([]jobView, len(jobs))
		for i, j := range jobs {
			v.Jobs[i] = jobView{j.ID, j.Task, j.Target, j.ProviderName, j.Model, j.Status, j.Reason, j.Attempts, j.Created, j.Ended}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (r *Runner) saveSettings(req *http.Request, by auth.Session) (any, error) {
	var b struct {
		Settings Settings `json:"settings"`
		Version  int      `json:"version"`
	}
	if err := accountshttp.Read(req, &b); err != nil {
		return nil, err
	}
	return nil, r.Providers.SaveSettings(req.Context(), by, b.Settings, b.Version)
}

func (r *Runner) cancel(req *http.Request, by auth.Session) (any, error) {
	const action = "ai.jobs.cancel"
	ctx, id := req.Context(), req.PathValue("id")
	return nil, r.Providers.run(ctx, by, action, id, func() error {
		return r.Jobs.Cancel(ctx, id, line(ctx, by, action, id, map[string]any{}))
	})
}
