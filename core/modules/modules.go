// Package modules lists the parts of the core that are written as modules (ADR 0100).
package modules

import (
	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/modules/mediarights"
)

// Core are the modules of the core, which always run. The server gives each the services it needs.
type Core struct {
	MediaRights *mediarights.Module
}

// New returns the modules of the core, without their services.
func New() Core { return Core{MediaRights: &mediarights.Module{}} }

// List are the same modules, to register.
func (c Core) List() []extension.Module { return []extension.Module{c.MediaRights} }
