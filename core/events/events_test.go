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

// F-EXT-03: the catalog is made of what is declared, each event once.
func TestDeclaredEventsAreListed(t *testing.T) {
	all := events.Declared()
	want := events.Info{ID: "content.changed", Doc: events.ContentChanged.Doc(), Payload: "content.Change"}
	if len(all) != 3 || all[0] != want || all[1].ID != "site.localesChanged" || all[2].ID != "test.ran" {
		t.Errorf("Declared() = %+v", all)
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
