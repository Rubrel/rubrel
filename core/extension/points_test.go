package extension

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/events"
	"github.com/rubrel/rubrel/core/foundation"
)

type (
	about    struct{ At time.Time }
	saved    struct{ ID string }
	greeter  interface{ Greet() string }
	greeting string
	nested   struct {
		N     [2]int
		Times [1]time.Time
	}
)

func (g greeting) Greet() string { return string(g) }

var (
	title    = DeclareFilter[string, about]("test.title", "A title.")
	removal  = DeclareInterceptor[saved]("test.remove", "A removal.")
	welcome  = DeclareService[greeter]("test.greeter", "Greets.")
	_        = DeclareInterceptor[nested]("test.nested", "Plain values inside plain values.")
	wasSaved = events.Declare[saved]("test.saved", "Something was saved.")
)

// lines is an audit log in memory.
type lines struct {
	mu   sync.Mutex
	all  []audit.Event
	fail error
}

func (l *lines) Record(ctx context.Context, e audit.Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all = append(l.all, e)
	return errors.Join(l.fail, ctx.Err())
}

// titled is a module that changes the title at a priority.
func titled(id string, priority int, change func(context.Context, string) string) stub {
	return doing(id, func(r *Registrar) {
		title.AddAt(r, priority, func(ctx context.Context, s string, _ about) string { return change(ctx, s) })
	}, title.Capability())
}

func adding(suffix string) func(context.Context, string) string {
	return func(_ context.Context, s string) string { return s + suffix }
}

// perRequest gives a context as the server does for a request.
func perRequest(t *testing.T, serve func(context.Context)) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	PerRequest(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { serve(r.Context()) })).ServeHTTP(httptest.NewRecorder(), r)
}

// ADR 0017: by priority, then the core's modules, then the site's in the order they are given.
func TestHandlersRunInOrder(t *testing.T) {
	h := host(t, Config{Core: []Module{titled("core-b", DefaultPriority, adding("2"))}, Modules: []Module{
		titled("a", DefaultPriority, adding("3")), titled("b", 1, adding("1")), titled("off", 1, adding("never")),
	}})
	if err := h.Apply(Accepted{"a": {"filter:test.title"}, "b": {"filter:test.title"}}); err != nil {
		t.Fatal(err)
	}
	if got := title.Apply(t.Context(), h, "0", about{}); got != "0123" {
		t.Errorf("Apply() = %q", got)
	}
	if got := title.Apply(t.Context(), nil, "0", about{}); got != "0" {
		t.Errorf("Apply() without a host = %q", got)
	}
	for doc, want := range map[string]string{title.Doc(): "A title.", removal.Doc(): "A removal.", welcome.Doc(): "Greets."} {
		if doc != want {
			t.Errorf("Doc() = %q, want %q", doc, want)
		}
	}
}

// ADR 0100: a filter that breaks leaves the value alone, is skipped for the rest of the request, and is
// audited once a minute, without what went wrong.
func TestAFilterThatFailsIsSkipped(t *testing.T) {
	for name, broken := range map[string]struct {
		reason string
		change func(context.Context, string) string
	}{
		"panic":            {"panic", func(context.Context, string) string { panic("the password is hunter2") }},
		"exits":            {"panic", func(context.Context, string) string { runtime.Goexit(); return "" }},
		"sees its time up": {"timeout", func(ctx context.Context, _ string) string { <-ctx.Done(); return "late" }},
		"ignores its time": {"timeout", func(context.Context, string) string { time.Sleep(time.Hour); return "late" }},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { checkSkipped(t, broken.reason, broken.change) })
		})
	}
}

func checkSkipped(t *testing.T, reason string, change func(context.Context, string) string) {
	t.Helper()
	log := &lines{}
	var calls atomic.Int32
	h := host(t, Config{Core: []Module{
		titled("before", 1, adding("+")),
		titled("broken", 2, func(ctx context.Context, s string) string { calls.Add(1); return change(ctx, s) }),
		titled("after", 3, adding("+")),
	}, Audit: log})
	perRequest(t, func(ctx context.Context) {
		for range 2 {
			if got := title.Apply(ctx, h, "t", about{}); got != "t++" {
				t.Errorf("Apply() = %q", got)
			}
		}
	})
	perRequest(t, func(ctx context.Context) { title.Apply(ctx, h, "t", about{}) })
	h.Close()
	if calls.Load() != 2 {
		t.Errorf("called %d times, want once in each request", calls.Load())
	}
	checkFailureLines(t, log, reason, 1)
	time.Sleep(auditEvery)
	title.Apply(t.Context(), h, "t", about{})
	h.Close()
	checkFailureLines(t, log, reason, 2)
	time.Sleep(time.Hour) // the calls nobody waits for end with the test
}

func checkFailureLines(t *testing.T, log *lines, reason string, want int) {
	t.Helper()
	if len(log.all) != want {
		t.Fatalf("%d audit lines, want %d", len(log.all), want)
	}
	var detail map[string]string
	e := log.all[0]
	if err := json.Unmarshal(e.Detail, &detail); err != nil || detail["reason"] != reason || detail["capability"] != "filter:test.title" ||
		len(detail) != 2 || e.Action != "extensions.failed" || e.Target != "extensions/broken" {
		t.Errorf("line = %+v %s", e, e.Detail)
	}
}

// A module whose calls never end is not called for ever: past a number of them it waits for some to end.
func TestAStuckModuleIsNotCalledAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		h := host(t, Config{Core: []Module{titled("stuck", 1, func(context.Context, string) string { calls.Add(1); time.Sleep(time.Hour); return "" })}})
		for range maxAbandoned + 3 {
			title.Apply(t.Context(), h, "t", about{})
		}
		if calls.Load() != maxAbandoned {
			t.Errorf("called %d times, want %d", calls.Load(), maxAbandoned)
		}
		time.Sleep(time.Hour)
		title.Apply(t.Context(), h, "t", about{})
		if calls.Load() != maxAbandoned+1 {
			t.Errorf("called %d times once its calls had ended", calls.Load())
		}
		time.Sleep(time.Hour)
	})
}

// A client that goes away is not the module's failure.
func TestACancelledRequestBlamesNoModule(t *testing.T) {
	log := &lines{}
	h := host(t, Config{Core: []Module{titled("fine", 1, func(ctx context.Context, _ string) string { <-ctx.Done(); return "late" })}, Audit: log})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := title.Apply(ctx, h, "t", about{}); got != "t" && got != "late" {
		t.Errorf("Apply() = %q", got)
	}
	h.Close()
	if len(log.all) != 0 {
		t.Errorf("audited %+v", log.all)
	}
}

// A failure that cannot be audited is logged, and changes nothing else.
func TestAFailureThatCannotBeAudited(t *testing.T) {
	log := &lines{fail: errors.New("no database")}
	h := host(t, Config{Core: []Module{titled("broken", 1, func(context.Context, string) string { panic("x") })}, Audit: log})
	if got := title.Apply(t.Context(), h, "t", about{}); got != "t" {
		t.Errorf("Apply() = %q", got)
	}
	h.Close()
	var none *Host
	none.Close()
}

// F-EXT-03: listeners hear what has happened; one that fails changes nothing for the others.
func TestListenersHearAnEvent(t *testing.T) {
	var heard []string
	hearing := func(id string, err error) stub {
		return doing(id, func(r *Registrar) {
			On(r, wasSaved, func(_ context.Context, s saved) error { heard = append(heard, id+" "+s.ID); return err })
		}, Listening(wasSaved))
	}
	h := host(t, Config{Core: []Module{hearing("first", errors.New("broken")), hearing("second", nil)}, Modules: []Module{hearing("off", nil)}})
	wasSaved.To(foundation.NewEvents(Listeners(h, wasSaved)...))(t.Context(), saved{"7"})
	if !slices.Equal(heard, []string{"first 7", "second 7"}) {
		t.Errorf("heard %v", heard)
	}
}

// F-EXT-03: a service is replaced when the server starts, by one module only.
func TestAServiceIsReplaced(t *testing.T) {
	replacing := func(id string, with greeter) stub {
		return doing(id, func(r *Registrar) { welcome.Replace(r, with) }, welcome.Capability())
	}
	h := host(t, Config{Modules: []Module{replacing("polite", greeting("Good morning"))}})
	restart := func(a Accepted) bool { return h.Modules(a)[0].Restart }
	accepted := Accepted{"polite": {"replace:test.greeter"}}
	if got := welcome.Resolve(h, greeter(greeting("Hi"))).Greet(); got != "Hi" || restart(nil) || !restart(accepted) {
		t.Errorf("before it is accepted: %q, restart %t, once accepted %t", got, restart(nil), restart(accepted))
	}
	if err := h.Apply(accepted); err != nil {
		t.Fatal(err)
	}
	if got := welcome.Resolve(h, greeter(greeting("Hi"))).Greet(); got != "Good morning" || restart(accepted) || !restart(nil) {
		t.Errorf("once accepted: %q, restart %t, once withdrawn %t", got, restart(accepted), restart(nil))
	}
	for name, modules := range map[string][]Module{
		"two modules": {replacing("a", greeting("a")), replacing("b", greeting("b"))},
		"nothing":     {replacing("a", nil)},
	} {
		if _, err := NewHost(Config{Modules: modules}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: NewHost() = %v", name, err)
		}
	}
}

// Tasks run at their interval, for a module that is accepted, and never past it.
func TestTasksOfAModule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		log := &lines{}
		var runs atomic.Int32
		m := doing("cleaner", func(r *Registrar) {
			r.Task(Task{Name: "clean", Every: time.Minute, Immediately: true, Run: func(context.Context) error { runs.Add(1); time.Sleep(time.Hour); return nil }})
			On(r, wasSaved, func(context.Context, saved) error { return nil }) // not a task
		}, Running("clean"), Listening(wasSaved))
		h := host(t, Config{Modules: []Module{m}, Audit: log})
		ticks := h.Ticks()
		if len(ticks) != 1 || ticks[0].Name != "clean" || ticks[0].Every != time.Minute || !ticks[0].Immediately {
			t.Fatalf("ticks = %+v", ticks)
		}
		if err := ticks[0].Run(t.Context()); err != nil || runs.Load() != 0 {
			t.Errorf("a module not accepted ran %d times, %v", runs.Load(), err)
		}
		if err := h.Apply(Accepted{"cleaner": {"task:clean", "listen:test.saved"}}); err != nil {
			t.Fatal(err)
		}
		from := time.Now()
		if err := ticks[0].Run(t.Context()); err != nil || runs.Load() != 1 || time.Since(from) != time.Minute {
			t.Errorf("ran %d times in %s, %v", runs.Load(), time.Since(from), err)
		}
		h.Close()
		if len(log.all) != 1 {
			t.Errorf("%d audit lines", len(log.all))
		}
		time.Sleep(time.Hour)
	})
}

func TestATaskIsChecked(t *testing.T) {
	var none *Host
	if none.Ticks() != nil {
		t.Error("a nil host has tasks")
	}
	for name, task := range map[string]Task{
		"no interval": {Name: "clean", Run: func(context.Context) error { return nil }},
		"no work":     {Name: "clean", Every: time.Minute},
	} {
		if _, err := NewHost(Config{Modules: []Module{doing("a", func(r *Registrar) { r.Task(task) }, Running("clean"))}}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: NewHost() = %v", name, err)
		}
	}
}

// ADR 0017, ADR 0100: a point is declared once, under a good name, and shares no memory with a module.
func TestADeclarationIsChecked(t *testing.T) {
	for name, declare := range map[string]func(){
		"a duplicate":  func() { DeclareFilter[string, about]("test.title", "") },
		"a bad name":   func() { DeclareService[greeter]("greeter", "") },
		"a slice":      func() { DeclareFilter[[]string, about]("test.slice", "") },
		"a pointer":    func() { DeclareInterceptor[*saved]("test.pointer", "") },
		"a map inside": func() { DeclareInterceptor[struct{ M map[string]int }]("test.map", "") },
		"an interface": func() { DeclareFilter[string, any]("test.any", "") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was declared", name)
				}
			}()
			declare()
		}()
	}
}

// removing runs the operation behind interceptors, and tells whether it ran and what came of it.
func removing(ctx context.Context, h *Host, fails error) (ran int, err error) {
	err = removal.Run(ctx, h, saved{"7"}, func() error { ran++; return fails })
	return ran, err
}

type interceptor = func(ctx context.Context, op saved, next func() error) error

func guarding(id string, handle interceptor) stub {
	return doing(id, func(r *Registrar) { removal.Add(r, handle) }, removal.Capability())
}

// F-EXT-03, ADR 0100: an interceptor wraps an operation or refuses it, and when it breaks the operation is
// refused. The operation never runs twice, and its own error is never hidden.
func TestInterceptors(t *testing.T) {
	errOperation := errors.New("the database said no")
	pass := func(_ context.Context, _ saved, next func() error) error { return next() }
	for name, tt := range map[string]struct {
		handle interceptor
		fails  error
		ran    int
		want   error  // errors.Is
		reason string // of a refusal
	}{
		"passes":                    {handle: pass, ran: 1},
		"passes an error on":        {handle: pass, fails: errOperation, ran: 1, want: errOperation},
		"refuses":                   {handle: func(_ context.Context, op saved, _ func() error) error { return Refuse(op.ID + " stays") }, reason: "7 stays"},
		"refuses once it has run":   {handle: func(_ context.Context, _ saved, next func() error) error { _ = next(); return Refuse("no") }, ran: 1, reason: "no"},
		"hides an error":            {handle: func(_ context.Context, _ saved, next func() error) error { _ = next(); return nil }, fails: errOperation, ran: 1, want: errOperation},
		"breaks after an error":     {handle: func(_ context.Context, _ saved, next func() error) error { _ = next(); panic("x") }, fails: errOperation, ran: 1, want: errOperation},
		"runs it twice":             {handle: func(_ context.Context, _ saved, next func() error) error { return errors.Join(next(), next()) }, ran: 1, want: ErrFailed},
		"does nothing":              {handle: func(context.Context, saved, func() error) error { return nil }, want: ErrFailed},
		"fails":                     {handle: func(context.Context, saved, func() error) error { return errors.New("x") }, want: ErrFailed},
		"panics":                    {handle: func(context.Context, saved, func() error) error { panic("x") }, want: ErrFailed},
		"never ends":                {handle: func(context.Context, saved, func() error) error { time.Sleep(time.Hour); return nil }, want: ErrFailed},
		"wakes up once given up on": {handle: func(_ context.Context, _ saved, next func() error) error { time.Sleep(time.Hour); return next() }, want: ErrFailed},
		"never ends once it has run": {handle: func(_ context.Context, _ saved, next func() error) error {
			_ = next()
			time.Sleep(time.Hour)
			return nil
		}, ran: 1, want: ErrFailed},
		"ends with its own time left": {handle: func(_ context.Context, _ saved, next func() error) error { time.Sleep(time.Second); return next() }, ran: 1},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := host(t, Config{Core: []Module{guarding("outer", pass), guarding("guard", tt.handle)}, Modules: []Module{guarding("off", nil)}})
				ran, err := removing(t.Context(), h, tt.fails)
				if ran != tt.ran {
					t.Errorf("the operation ran %d times, want %d", ran, tt.ran)
				}
				checkRefusal(t, err, tt.want, tt.reason)
				time.Sleep(time.Hour) // the calls nobody waits for end with the test
			})
		})
	}
	if ran, err := removing(t.Context(), nil, nil); ran != 1 || err != nil {
		t.Errorf("without a host: ran %d times, %v", ran, err)
	}
}

// checkRefusal wants the reason of a refusal, or without one an error that is not a refusal.
func checkRefusal(t *testing.T, err, want error, reason string) {
	t.Helper()
	var refusal *Refusal
	switch refused := errors.As(err, &refusal); {
	case reason != "":
		if !refused || refusal.Module != "guard" || err.Error() != reason {
			t.Errorf("Run() = %v, want the refusal %q", err, reason)
		}
	case refused || !errors.Is(err, want):
		t.Errorf("Run() = %v, want %v", err, want)
	}
}

// The time the operation takes is not the interceptor's.
func TestASlowOperationIsNotTheInterceptorsFault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := host(t, Config{Core: []Module{guarding("guard", func(_ context.Context, _ saved, next func() error) error { return next() })}})
		if err := removal.Run(t.Context(), h, saved{}, func() error { time.Sleep(time.Minute); return nil }); err != nil {
			t.Errorf("Run() = %v", err)
		}
	})
}

// A module that failed earlier in the request cannot say yes any more: what it guards is refused.
func TestAGuardThatFailedElsewhereStillRefuses(t *testing.T) {
	both := doing("both", func(r *Registrar) {
		title.Add(r, func(context.Context, string, about) string { panic("x") })
		removal.Add(r, func(_ context.Context, _ saved, next func() error) error { return next() })
	}, title.Capability(), removal.Capability())
	h := host(t, Config{Core: []Module{both}})
	perRequest(t, func(ctx context.Context) {
		title.Apply(ctx, h, "t", about{})
		if ran, err := removing(ctx, h, nil); ran != 0 || !errors.Is(err, ErrFailed) || !strings.Contains(err.Error(), "earlier") {
			t.Errorf("ran %d times, %v", ran, err)
		}
	})
}

// When the caller goes away or the operation panics, nobody waits.
func TestInterceptedOperationsThatEndBadly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var released atomic.Int32
		waits := guarding("waits", func(ctx context.Context, _ saved, next func() error) error {
			defer func() { released.Add(1) }()
			<-ctx.Done()
			return next()
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		if ran, err := removing(ctx, host(t, Config{Core: []Module{waits}}), nil); ran != 0 || !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrFailed) {
			t.Errorf("ran %d times, %v", ran, err)
		}
		passes := guarding("passes", func(_ context.Context, _ saved, next func() error) error {
			defer func() { released.Add(1) }()
			return next()
		})
		func() {
			defer func() {
				if p := recover(); p != "the operation" {
					t.Errorf("recovered %v", p)
				}
			}()
			_ = removal.Run(t.Context(), host(t, Config{Core: []Module{passes}}), saved{}, func() error { panic("the operation") })
		}()
		synctest.Wait()
		if released.Load() != 2 {
			t.Errorf("%d interceptors ended, want 2", released.Load())
		}
	})
}

// ADR 0017: a filter nobody uses must cost almost nothing.
func BenchmarkFilterWithoutHandler(b *testing.B) {
	h, err := NewHost(Config{})
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		title.Apply(b.Context(), h, "t", about{})
	}
}
