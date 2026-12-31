package mediarights_test

import (
	"context"
	"errors"
	"testing"

	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/modules/mediarights"
)

type library struct {
	asked int
	err   error
}

func (l *library) AlertExpiring(context.Context) error {
	l.asked++
	return l.err
}

// F-EXT-01, F-MED-06: the module asks the library from the start of the server, then at every interval.
func TestTheLibraryIsAskedForEndingRights(t *testing.T) {
	m := &mediarights.Module{}
	host, err := extension.NewHost(extension.Config{Core: []extension.Module{m}})
	if err != nil {
		t.Fatal(err)
	}
	ticks := host.Ticks()
	if len(ticks) != 1 || ticks[0].Name != "media-rights" || ticks[0].Every != media.AlertInterval || !ticks[0].Immediately {
		t.Fatalf("ticks = %+v", ticks)
	}
	failures := func() int64 { return host.Modules(nil)[0].Failures }
	if err := ticks[0].Run(t.Context()); err != nil || failures() != 0 {
		t.Errorf("without a library: %v", err)
	}
	files := &library{}
	m.Library = files
	if err := ticks[0].Run(t.Context()); err != nil || files.asked != 1 || failures() != 0 {
		t.Errorf("Run() = %v after %d calls", err, files.asked)
	}
	files.err = errors.New("no database")
	if err := ticks[0].Run(t.Context()); err != nil || files.asked != 2 || failures() != 1 {
		t.Errorf("a failure: %v, %d calls, %d counted", err, files.asked, failures())
	}
}
