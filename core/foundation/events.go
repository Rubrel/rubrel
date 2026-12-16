package foundation

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"

	"go.laravel.com/event"
)

// Listener handles the events of one type. Listen makes one; core/events declares the events.
type Listener struct{ listener event.Listener }

// Listen calls handle for each dispatched event of type E. An event tells what has already happened, so
// a handler that fails or panics fails nothing: that is logged under name, and the listeners after it run
// (ADR 0017).
func Listen[E any](name string, handle func(context.Context, E) error) Listener {
	return Listener{event.Listen(func(ctx context.Context, e E) error {
		defer func() {
			if p := recover(); p != nil {
				slog.ErrorContext(ctx, "an event listener panicked", "event", name, "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			}
		}()
		if err := handle(ctx, e); err != nil {
			slog.ErrorContext(ctx, "an event listener failed", "event", name, "error", err)
		}
		return nil
	})}
}

// Events delivers events to the listeners it was made with, in the order given. It is a value of its own,
// not the application's: content is served and written before an App is built, and in tests without one.
type Events struct{ dispatcher *event.Dispatcher }

// NewEvents makes the dispatcher of these listeners.
func NewEvents(listeners ...Listener) *Events {
	own := make([]event.Listener, len(listeners))
	for i, l := range listeners {
		own[i] = l.listener
	}
	return &Events{event.New(own)}
}

// Dispatch runs the listeners of e's type on the caller's goroutine. Call it once the write it tells of
// has committed: the framework waits for the commit of its own transactions only, and Rubrel's are pgx's.
func (e *Events) Dispatch(ctx context.Context, fact any) {
	_ = e.dispatcher.Dispatch(ctx, fact) // no listener made by Listen returns an error
}
