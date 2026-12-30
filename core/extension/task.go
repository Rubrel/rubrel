package extension

import (
	"context"
	"fmt"
	"time"

	"github.com/rubrel/rubrel/core/foundation"
)

// Task is work repeated while the server runs. Each instance runs its own: what it does must be safe to
// do twice, and to stop in the middle.
type Task struct {
	// Name is unique among the modules: lower case words joined by hyphens.
	Name  string
	Every time.Duration
	// Immediately runs it as the server starts, without waiting for one interval.
	Immediately bool
	Run         func(context.Context) error
}

// Running is the capability of running a task.
func Running(task string) Capability { return Capability{RunTask, task} }

// Task attaches a task. A run is given its interval to end, and 10 minutes at most.
func (r *Registrar) Task(t Task) {
	if t.Every <= 0 || t.Run == nil {
		r.problems = append(r.problems, fmt.Errorf("task %q: give it an interval and something to run", t.Name))
	}
	r.attach(Running(t.Name), DefaultPriority, t)
}

// Ticks are the tasks of every module, for the application to run. Those of a module that is not accepted
// do nothing.
func (h *Host) Ticks() []foundation.Tick {
	if h == nil {
		return nil
	}
	var out []foundation.Tick
	for _, m := range h.modules {
		for _, one := range m.handlers {
			if t, ok := one.run.(Task); ok {
				out = append(out, foundation.Tick{Name: t.Name, Every: t.Every, Immediately: t.Immediately, Run: h.ticking(m, t)})
			}
		}
	}
	return out
}

func (h *Host) ticking(m *module, t Task) func(context.Context) error {
	return func(ctx context.Context) error {
		if m.active.Load() {
			_ = h.call(ctx, m, Running(t.Name), min(t.Every, taskLimit), t.Run) // logged with the module's name
		}
		return nil
	}
}
