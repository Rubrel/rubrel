package foundation

import (
	"context"
	"log/slog"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// Tick is work repeated inside the process while it runs. Each instance runs its own: what it does must
// be safe to do twice.
type Tick struct {
	Name  string
	Every time.Duration
	// Immediately runs the tick as the process starts, without waiting for one interval.
	Immediately bool
	// Run does the work; an error or a panic is logged, and the next run happens all the same.
	Run func(context.Context) error
}

func ticks(own []Tick) []laravel.Tick {
	out := make([]laravel.Tick, len(own))
	for i, t := range own {
		out[i] = laravel.Tick{Name: t.Name, Every: t.Every, Immediately: t.Immediately, Run: t.Run}
	}
	return out
}

// Run runs serve as a long-running command of the application: the ticks run beside it, and a tick in
// progress is given time to finish once it returns. Listening, draining and the timeouts of connections
// stay serve's own: the framework's server has no drain delay and no timeout on reading or writing a
// request. Run it once per App.
func (a *App) Run(ctx context.Context, serve func(context.Context) error) error {
	a.serving = serve
	out := logWriter{}
	return a.app.Call(ctx, console.New(nil, out, out), processName)
}

const processName = "rubrel:serve"

// process is the framework command Run calls. The framework's own "serve" cannot be replaced.
type process struct{ app *App }

func (*process) Name() string { return processName }

func (*process) Description() string { return "Serve Rubrel" }

// LongRunning keeps the process out of a single trace span.
func (*process) LongRunning() bool { return true }

// WithTicks runs the application's ticks while the command does.
func (*process) WithTicks() bool { return true }

// Run serves until the context ends.
func (p *process) Run(ctx context.Context, _ *console.Console) error { return p.app.serving(ctx) }

// logWriter sends what the framework's console says to the logs, which may be JSON.
type logWriter struct{}

func (logWriter) Write(b []byte) (int, error) {
	if line := strings.TrimSpace(string(b)); line != "" {
		slog.Warn(line)
	}
	return len(b), nil
}
