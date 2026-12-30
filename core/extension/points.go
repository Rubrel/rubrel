package extension

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/rubrel/rubrel/core/events"
	"github.com/rubrel/rubrel/core/foundation"
)

// DefaultPriority is the place of a handler that asks for none: the smallest runs first, then the order
// of the modules (ADR 0017).
const DefaultPriority = 10

// handler is a module's code at a point. run is of a type the point knows.
type handler struct {
	module   *module
	at       Capability
	priority int
	run      any
}

var (
	// identifier is "domain.name" in camelCase, as an event's.
	identifier = regexp.MustCompile(`^[a-z][A-Za-z0-9]*\.[a-z][A-Za-z0-9]*$`)

	declaring sync.Mutex
	declared  = map[Capability]Point{}
)

// Point is an extension point as the catalog describes it.
type Point struct {
	Kind Kind   `json:"kind"`
	ID   string `json:"id"`
	Doc  string `json:"doc"`
	// Types are the Go types it carries: the fact of an event, the value and context of a filter, the
	// operation of an interceptor, the interface of a service.
	Types []string `json:"types"`
	// Refuses tells whether a module can stop what happens there.
	Refuses bool `json:"refuses"`
}

// Points lists what this binary declares, events included, by kind and identifier. The core's are
// declared by importing core/extension/points.
func Points() []Point {
	declaring.Lock()
	out := slices.Collect(maps.Values(declared))
	declaring.Unlock()
	for _, e := range events.Declared() {
		out = append(out, Point{Kind: Listen, ID: e.ID, Doc: e.Doc, Types: []string{e.Payload}})
	}
	slices.SortFunc(out, func(a, b Point) int { return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID)) })
	return out
}

// declare registers a point, which is a package variable: a mistake stops the process from starting.
func declare(at Capability, doc string, carries ...reflect.Type) Capability {
	declaring.Lock()
	defer declaring.Unlock()
	if _, taken := declared[at]; taken || !identifier.MatchString(at.Target) {
		panic(fmt.Sprintf("extension: %s is malformed or declared twice", at))
	}
	point := Point{Kind: at.Kind, ID: at.Target, Doc: doc, Refuses: at.Kind == InterceptOperation}
	for _, t := range carries {
		point.Types = append(point.Types, t.String())
		if at.Kind != ReplaceService && !plain(t) {
			panic(fmt.Sprintf("extension: %s carries a %s, which shares memory with the server", at, t))
		}
	}
	declared[at] = point
	return at
}

// plain tells whether copying a value of the type copies all of it, so that a call the server gave up on
// cannot touch what the server goes on using.
func plain(t reflect.Type) bool {
	if t == reflect.TypeFor[time.Time]() {
		return true
	}
	switch kind := t.Kind(); kind {
	case reflect.Struct:
		for i := range t.NumField() {
			if !plain(t.Field(i).Type) {
				return false
			}
		}
		return true
	case reflect.Array:
		return plain(t.Elem())
	default:
		return kind == reflect.String || kind >= reflect.Bool && kind <= reflect.Float64 && kind != reflect.Uintptr
	}
}

// at returns the handlers of a point, in order.
func (h *Host) at(point Capability) []handler {
	if h == nil {
		return nil
	}
	return h.handlers[point]
}

// Listening is the capability of hearing an event.
func Listening[E any](e events.Event[E]) Capability { return Capability{Listen, e.ID()} }

type listening func(*Host, *module) foundation.Listener

// On attaches a listener to an event: something that is done and committed. What the listener fails at
// changes nothing. Do not write to what the event carries: the listeners after it receive the same.
func On[E any](r *Registrar, e events.Event[E], handle func(context.Context, E) error) {
	at := Listening(e)
	r.attach(at, DefaultPriority, listening(func(h *Host, m *module) foundation.Listener {
		return e.Listen(func(ctx context.Context, fact E) error {
			if m.active.Load() {
				_ = h.call(ctx, m, at, listenLimit, func(ctx context.Context) error { return handle(ctx, fact) }) // logged
			}
			return nil
		})
	}))
}

// Listeners are those of every module for an event, to put after the core's own.
func Listeners[E any](h *Host, e events.Event[E]) []foundation.Listener {
	var out []foundation.Listener
	for _, one := range h.at(Listening(e)) {
		out = append(out, one.run.(listening)(h, one.module))
	}
	return out
}

// Filter is a value that modules may change on its way: V, known by A, which is only read.
type Filter[V, A any] struct {
	at  Capability
	doc string
}

type filtering[V, A any] func(context.Context, V, A) V

// DeclareFilter declares a filter. It panics on a malformed or duplicate identifier, and unless V and A
// are plain values: texts, numbers, booleans, times, and structs of them.
func DeclareFilter[V, A any](id, doc string) Filter[V, A] {
	return Filter[V, A]{declare(Capability{FilterValue, id}, doc, reflect.TypeFor[V](), reflect.TypeFor[A]()), doc}
}

// Capability is what a manifest lists to use the filter.
func (f Filter[V, A]) Capability() Capability { return f.at }

// Doc says what the value is.
func (f Filter[V, A]) Doc() string { return f.doc }

// Add attaches a handler, which returns the value to go on with.
func (f Filter[V, A]) Add(r *Registrar, handle func(context.Context, V, A) V) {
	f.AddAt(r, DefaultPriority, handle)
}

// AddAt attaches a handler at a priority of its own.
func (f Filter[V, A]) AddAt(r *Registrar, priority int, handle func(context.Context, V, A) V) {
	r.attach(f.at, priority, filtering[V, A](handle))
}

// Apply passes a value through the handlers. One that fails leaves the value as it was before it.
func (f Filter[V, A]) Apply(ctx context.Context, h *Host, v V, about A) V {
	for _, one := range h.at(f.at) {
		if !one.module.active.Load() {
			continue
		}
		before, handle := v, one.run.(filtering[V, A])
		var after V
		err := h.call(ctx, one.module, f.at, filterLimit, func(ctx context.Context) error {
			after = handle(ctx, before, about)
			return nil
		})
		if err == nil { // otherwise the handler may still be writing to after
			v = after
		}
	}
	return v
}

// Service is an implementation that a module may replace with its own.
type Service[T any] struct {
	at  Capability
	doc string
}

// DeclareService declares a service that may be replaced.
func DeclareService[T any](id, doc string) Service[T] {
	return Service[T]{declare(Capability{ReplaceService, id}, doc, reflect.TypeFor[T]()), doc}
}

// Capability is what a manifest lists to replace the service.
func (s Service[T]) Capability() Capability { return s.at }

// Doc says what the service does.
func (s Service[T]) Doc() string { return s.doc }

// Replace gives the module's implementation. It is called like the core's own, without a time limit: it
// must honour the context of each call.
func (s Service[T]) Replace(r *Registrar, with T) {
	if any(with) == nil {
		r.problems = append(r.problems, fmt.Errorf("%s: it gives no implementation", s.at))
	}
	r.attach(s.at, DefaultPriority, with)
}

// Resolve returns the implementation of the module that replaces the service, or the core's. Call it once,
// as the server starts: accepting a module later replaces nothing before the next start.
func (s Service[T]) Resolve(h *Host, core T) T {
	for _, one := range h.at(s.at) {
		if one.module.active.Load() {
			one.module.serving.Store(true)
			return one.run.(T)
		}
	}
	return core
}
