package extension

import (
	"context"
	"errors"
	"reflect"
	"time"
)

// Interceptor is a sensitive operation that modules may refuse, or wrap. Op describes it.
type Interceptor[Op any] struct {
	at  Capability
	doc string
}

// DeclareInterceptor declares an operation that may be intercepted. Op is a plain value, as a filter's.
func DeclareInterceptor[Op any](id, doc string) Interceptor[Op] {
	return Interceptor[Op]{declare(Capability{InterceptOperation, id}, doc, reflect.TypeFor[Op]()), doc}
}

// Capability is what a manifest lists to intercept the operation.
func (i Interceptor[Op]) Capability() Capability { return i.at }

// Doc says what the operation is.
func (i Interceptor[Op]) Doc() string { return i.doc }

// Refusal is an operation a module does not allow, with the reason to show to the person who asked.
type Refusal struct{ Module, Reason string }

func (r *Refusal) Error() string { return r.Reason }

// Refuse is what an interceptor returns to refuse the operation. The reason is shown as it is.
func Refuse(reason string) error { return &Refusal{Reason: reason} }

var (
	errSilent = errors.New("it neither refused nor called next")
	errTwice  = errors.New("the operation has run already")
)

type intercepting[Op any] func(ctx context.Context, op Op, next func() error) error

// Add attaches a handler. It refuses the operation by returning Refuse, or calls next, once, and returns
// its error. After next it can still refuse: nothing is committed yet. What it would send outside belongs
// to an event.
func (i Interceptor[Op]) Add(r *Registrar, handle func(ctx context.Context, op Op, next func() error) error) {
	i.AddAt(r, DefaultPriority, handle)
}

// AddAt attaches a handler at a priority of its own: the smallest is the outermost.
func (i Interceptor[Op]) AddAt(r *Registrar, priority int, handle func(ctx context.Context, op Op, next func() error) error) {
	r.attach(i.at, priority, intercepting[Op](handle))
}

// Run runs the operation inside the handlers. The operation runs on the caller's goroutine, once at most.
// Unlike the other points a module that fails here stops the operation: an interceptor is there to refuse,
// and breaking it must not be a way around it.
func (i Interceptor[Op]) Run(ctx context.Context, h *Host, op Op, operation func() error) error {
	run := operation
	all := h.at(i.at)
	for n := len(all) - 1; n >= 0; n-- {
		m, handle, inner := all[n].module, all[n].run.(intercepting[Op]), run
		if !m.active.Load() {
			continue
		}
		run = func() error {
			return h.intercept(ctx, m, i.at, inner, func(ctx context.Context, next func() error) error { return handle(ctx, op, next) })
		}
	}
	return run()
}

// intercept runs one interceptor on a goroutine of its own, which asks this one to run the operation: a
// transaction belongs to a single goroutine, even once the interceptor is given up on.
func (h *Host) intercept(ctx context.Context, m *module, at Capability, operation func() error, handle func(context.Context, func() error) error) error {
	if err := admit(ctx, m); err != nil {
		return err
	}
	inside, cancel := context.WithCancel(ctx)
	defer cancel()
	asked, answers := make(chan struct{}), make(chan error, 1)
	r := start(m, func() error { return handle(inside, asking(inside, asked, answers)) })
	var outcome error
	ran, left, since := false, interceptLimit, time.Now()
	clock := time.NewTimer(left)
	defer clock.Stop()
	for {
		select {
		case <-asked:
			if ran {
				answers <- errTwice
				continue
			}
			// The time the operation takes is not the module's.
			clock.Stop()
			left -= time.Since(since)
			ran, outcome = true, answer(answers, operation)
			clock.Reset(max(left, 0))
		case err := <-r.done:
			return h.verdict(ctx, m, at, ran, outcome, err)
		case <-clock.C:
			r.abandon()
			return h.verdict(ctx, m, at, ran, outcome, errTimeout)
		case <-ctx.Done():
			r.abandon()
			return ctx.Err()
		}
	}
}

// asking is the interceptor's side of next.
func asking(ctx context.Context, asked chan<- struct{}, answers <-chan error) func() error {
	return func() error {
		select {
		case asked <- struct{}{}:
			return <-answers
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// answer runs the operation and tells the interceptor how it went, even when the operation panics: the
// panic goes on to the caller, and the interceptor must not wait for ever.
func answer(answers chan<- error, operation func() error) (err error) {
	err = errPanic
	defer func() { answers <- err }()
	return operation()
}

// verdict decides what becomes of the operation once the interceptor ended with err. An error of the
// operation always wins: an interceptor cannot hide it.
func (h *Host) verdict(ctx context.Context, m *module, at Capability, ran bool, outcome, err error) error {
	var refusal *Refusal
	switch {
	case outcome != nil:
		if errors.Is(err, errPanic) || errors.Is(err, errTimeout) {
			_ = h.failed(ctx, m, at, err)
		}
		return outcome
	case errors.As(err, &refusal):
		return &Refusal{Module: m.manifest.ID, Reason: refusal.Reason}
	case err == nil && ran:
		return nil
	case err == nil:
		err = errSilent
	}
	return h.failed(ctx, m, at, err)
}
