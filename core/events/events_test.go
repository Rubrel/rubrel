package events_test

import (
	"context"
	"testing"

	"github.com/rubrel/rubrel/core/events"
	"github.com/rubrel/rubrel/core/foundation"
)

type ran struct{ job string }

var jobRan = events.Declare[ran]("test.ran", "A job ran.")

func TestADeclaredEventReachesItsListeners(t *testing.T) {
	var got ran
	on := foundation.NewEvents(jobRan.Listen(func(_ context.Context, e ran) error { got = e; return nil }))
	jobRan.To(on)(t.Context(), ran{"backup"})
	if got.job != "backup" || jobRan.ID() != "test.ran" || jobRan.Doc() != "A job ran." {
		t.Errorf("%s %q heard %+v", jobRan.ID(), jobRan.Doc(), got)
	}
}

// ADR 0017: identifiers are "domain.name", and a duplicate prevents startup.
func TestADuplicateOrMalformedEventPreventsStartup(t *testing.T) {
	type fresh struct{}
	for name, declare := range map[string]func(){
		"same identifier": func() { events.Declare[fresh]("test.ran", "") },
		"same payload":    func() { events.Declare[ran]("test.again", "") },
		"no domain":       func() { events.Declare[fresh]("ran", "") },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("declared")
				}
			}()
			declare()
		})
	}
}
