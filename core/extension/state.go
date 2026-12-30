package extension

import (
	"errors"
	"slices"
)

// State is where a module stands.
type State string

const (
	// Active: it runs.
	Active State = "active"
	// Pending: it waits for an administrator to accept what it does.
	Pending State = "pending"
	// Changed: it was accepted, and its new version does more than what was accepted.
	Changed State = "changed"
)

// Accepted are the capabilities an administrator accepted, written as Capability.String does, by module.
type Accepted map[string][]string

// Status is a module as an administrator sees it.
type Status struct {
	Manifest Manifest
	// Core modules are part of the product: they always run.
	Core  bool
	State State
	// New are the capabilities that are not accepted.
	New []Capability
	// Restart is set when a service it replaces changes hands at the next start only.
	Restart bool
	// Failures counts how often it failed since this instance started.
	Failures int64
}

// missing are the capabilities of a module that are not accepted: none for the core's.
func (m *module) missing(accepted Accepted) []Capability {
	if m.core {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(m.manifest.Capabilities), func(c Capability) bool {
		return slices.Contains(accepted[m.manifest.ID], c.String())
	})
}

func (m *module) replaces() bool {
	return slices.ContainsFunc(m.manifest.Capabilities, func(c Capability) bool { return c.Kind == ReplaceService })
}

// Apply makes the acceptances take effect: a module runs when everything its manifest lists is accepted,
// and does nothing at all otherwise. It must not be called by two goroutines at once.
func (h *Host) Apply(accepted Accepted) error {
	if h == nil {
		return nil
	}
	var problems []error
	for _, m := range h.modules {
		active := len(m.missing(accepted)) == 0
		if active && !m.helped && h.help != nil {
			m.helped = true
			problems = append(problems, m.declareHelp(h.help))
		}
		m.active.Store(active)
	}
	return errors.Join(problems...)
}

// running names the modules that run.
func (h *Host) running() []string {
	var out []string
	for _, m := range h.modules {
		if m.active.Load() {
			out = append(out, m.manifest.ID)
		}
	}
	return out
}

// Modules tells where every module stands for these acceptances, in the order they run.
func (h *Host) Modules(accepted Accepted) []Status {
	if h == nil {
		return nil
	}
	out := make([]Status, len(h.modules))
	for i, m := range h.modules {
		s := Status{Manifest: m.manifest, Core: m.core, State: Active, New: m.missing(accepted), Failures: m.failures.Load()}
		s.Restart = m.replaces() && m.serving.Load() == (len(s.New) > 0)
		if _, known := accepted[m.manifest.ID]; len(s.New) > 0 {
			s.State = Pending
			if known {
				s.State = Changed
			}
		}
		out[i] = s
	}
	return out
}
