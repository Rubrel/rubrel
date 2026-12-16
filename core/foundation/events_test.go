package foundation_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/foundation"
)

type happened struct{ n int }

type other struct{}

// ADR 0017: listeners run in the order given, and one that fails or panics does not stop the next.
func TestEventsReachTheirListenersInOrder(t *testing.T) {
	var got []string
	heard := func(name string, then func() error) foundation.Listener {
		return foundation.Listen("test.happened", func(_ context.Context, e happened) error {
			got = append(got, name)
			return then()
		})
	}
	events := foundation.NewEvents(
		heard("failing", func() error { return errors.New("no") }),
		heard("panicking", func() error { panic("no") }),
		heard("last", func() error { return nil }),
		foundation.Listen("test.other", func(context.Context, other) error { got = append(got, "other"); return nil }),
	)
	events.Dispatch(t.Context(), happened{1})
	if want := []string{"failing", "panicking", "last"}; !slices.Equal(got, want) {
		t.Errorf("heard %v, want %v", got, want)
	}
}
