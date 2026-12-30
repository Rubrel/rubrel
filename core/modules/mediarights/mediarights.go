// Package mediarights is the module that warns about ending media rights (F-MED-06, ADR 0090). It is the
// first part of the core written as a module (F-EXT-01, ADR 0100), and the example to start from.
package mediarights

import (
	"context"

	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/media"
)

const task = "media-rights"

// Module tells once about each file whose rights are ending. Several instances may run it: a file is
// claimed in the database.
type Module struct {
	// Library is the media library, given while the server is put together and before it runs. A server
	// without one has nothing to warn about.
	Library interface{ AlertExpiring(context.Context) error }
}

// Manifest implements extension.Module.
func (*Module) Manifest() extension.Manifest {
	return extension.Manifest{
		ID: "media-rights", Name: "Media rights", Version: "1.0.0",
		Description:  "Warns when the right to use a file of the media library is about to end.",
		Capabilities: []extension.Capability{extension.Running(task)},
	}
}

// Register implements extension.Module.
func (m *Module) Register(r *extension.Registrar) {
	r.Task(extension.Task{Name: task, Every: media.AlertInterval, Immediately: true, Run: m.alert})
}

func (m *Module) alert(ctx context.Context) error {
	if m.Library == nil {
		return nil
	}
	return m.Library.AlertExpiring(ctx)
}
