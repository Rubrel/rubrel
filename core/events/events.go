// Package events declares Rubrel's typed events (ADR 0017, ADR 0088): facts that code reacts to once
// they are committed. Each is a variable declared once, with a stable identifier; handlers are attached
// to the variable, never to the string. Delivery is Laravel Go's, behind core/foundation.
package events

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sync"

	"github.com/rubrel/rubrel/core/foundation"
)

// Event is a declared kind of fact, whose payload is E.
type Event[E any] struct{ id, doc string }

var (
	// identifier is "domain.name" in camelCase.
	identifier = regexp.MustCompile(`^[a-z][A-Za-z0-9]*\.[a-z][A-Za-z0-9]*$`)

	mu       sync.Mutex
	declared = map[any]Info{} // by identifier and by payload type
)

// Info is a declared event as a catalog describes it.
type Info struct{ ID, Doc, Payload string }

// Declared lists the events, by identifier.
func Declared() []Info {
	mu.Lock()
	defer mu.Unlock()
	var out []Info
	for key, info := range declared {
		if key == info.ID {
			out = append(out, info)
		}
	}
	slices.SortFunc(out, func(a, b Info) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// Declare declares an event. It panics, which stops the process from starting, on a malformed
// identifier, and on an identifier or a payload type already declared: the type is what listeners are
// matched by.
func Declare[E any](id, doc string) Event[E] {
	payload := reflect.TypeFor[E]()
	mu.Lock()
	defer mu.Unlock()
	_, named := declared[id]
	_, typed := declared[payload]
	if named || typed || !identifier.MatchString(id) {
		panic(fmt.Sprintf("events: %q (%s) is malformed or declared twice", id, payload))
	}
	info := Info{ID: id, Doc: doc, Payload: payload.String()}
	declared[id], declared[payload] = info, info
	return Event[E]{id: id, doc: doc}
}

// ID is the identifier used in logs, and later in catalogs and plugin manifests.
func (e Event[E]) ID() string { return e.id }

// Doc says what the event tells.
func (e Event[E]) Doc() string { return e.doc }

// Listen returns a listener of the event. What it fails at is logged and fails nothing else.
func (e Event[E]) Listen(handle func(context.Context, E) error) foundation.Listener {
	return foundation.Listen(e.id, handle)
}

// To returns the function that tells the listeners of on that the event happened. Call it after the
// commit of what it tells.
func (e Event[E]) To(on *foundation.Events) func(context.Context, E) {
	return func(ctx context.Context, fact E) { on.Dispatch(ctx, fact) }
}
