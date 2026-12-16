// Package events declares Rubrel's typed events (ADR 0017, ADR 0088): facts that code reacts to once
// they are committed. Each is a variable declared once, with a stable identifier; handlers are attached
// to the variable, never to the string. Delivery is Laravel Go's, behind core/foundation.
package events

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"sync"

	"github.com/rubrel/rubrel/core/foundation"
)

// Event is a declared kind of fact, whose payload is E.
type Event[E any] struct{ id, doc string }

var (
	// identifier is "domain.name" in camelCase.
	identifier = regexp.MustCompile(`^[a-z][A-Za-z0-9]*\.[a-z][A-Za-z0-9]*$`)

	mu       sync.Mutex
	declared = map[any]bool{} // identifiers and payload types
)

// Declare declares an event. It panics, which stops the process from starting, on a malformed
// identifier, and on an identifier or a payload type already declared: the type is what listeners are
// matched by.
func Declare[E any](id, doc string) Event[E] {
	payload := reflect.TypeFor[E]()
	mu.Lock()
	defer mu.Unlock()
	if !identifier.MatchString(id) || declared[id] || declared[payload] {
		panic(fmt.Sprintf("events: %q (%s) is malformed or declared twice", id, payload))
	}
	declared[id], declared[payload] = true, true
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
