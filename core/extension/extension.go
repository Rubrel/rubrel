// Package extension runs the modules compiled into the server (F-EXT-01 to F-EXT-03, ADR 0009, 0017, 0100).
//
// A module is a Go package that the server imports: there is no loading at run time. It gives a Manifest,
// which lists everything it does as capabilities, and attaches its code to the Registrar. NewHost refuses
// to start when the two differ, so what an administrator reads and accepts is what the module does. A
// module that the site added runs only once every capability of its manifest is accepted; the core's own
// modules always run.
//
// Accepting is a decision about what Rubrel hands to a module, not a sandbox: compiled code can do
// whatever the process can. Review a module as you review any dependency.
package extension

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rubrel/rubrel/core/help"
)

// Module is what a compiled module implements.
type Module interface {
	Manifest() Manifest
	// Register attaches the module's code. It must do nothing else: it also runs for a module that nobody
	// has accepted, and when the catalog is generated.
	Register(*Registrar)
}

// ErrInvalid is a module that cannot be registered: the server does not start with it.
var ErrInvalid = errors.New("invalid module")

// Config is what a Host is made of.
type Config struct {
	// Core are the modules the product is made of: they run without being accepted.
	Core []Module
	// Modules are those the site added, in the order they run at equal priority (ADR 0017).
	Modules []Module
	// Help receives the help of the modules that run; nil leaves it out.
	Help *help.Registry
	// Audit receives the failures of the modules; nil only logs them.
	Audit Recorder
}

// Host holds the modules of a server. It is safe for concurrent use. A nil Host has no module.
type Host struct {
	modules  []*module
	handlers map[Capability][]handler // in the order they run
	help     *help.Registry
	recorder Recorder

	auditing sync.WaitGroup
	mu       sync.Mutex
	audited  map[string]time.Time // when a failure was last audited, by module and point
}

// module is a registered module and whether it runs.
type module struct {
	manifest Manifest
	core     bool
	help     []helpText
	handlers []handler
	active   atomic.Bool
	// serving is set when a service it replaces was resolved to it, which holds until a restart.
	serving atomic.Bool
	// abandoned counts its calls that still run after the server gave up on them.
	abandoned atomic.Int32
	// failures counts its failures since the server started.
	failures atomic.Int64
	// helped is set once its help is declared, which cannot be undone before a restart. Apply guards it.
	helped bool
}

type helpText struct {
	locale  string
	entries map[string]help.Entry
}

// NewHost registers the modules and reports everything wrong with them. The core's run at once, and the
// site's once Apply is given their acceptances.
func NewHost(cfg Config) (*Host, error) {
	h := &Host{help: cfg.Help, recorder: cfg.Audit, handlers: map[Capability][]handler{}, audited: map[string]time.Time{}}
	var problems []error
	for i, m := range slices.Concat(cfg.Core, cfg.Modules) {
		if err := h.add(m, i < len(cfg.Core)); err != nil {
			problems = append(problems, err)
		}
	}
	h.order()
	if err := errors.Join(append(problems, h.checkHelp(), h.checkAlone())...); err != nil {
		return nil, err
	}
	return h, h.Apply(nil)
}

// add checks a module's manifest, then that what it attaches is what the manifest says.
func (h *Host) add(m Module, core bool) error {
	r := &Registrar{module: &module{manifest: m.Manifest().sorted(), core: core}}
	manifest := r.module.manifest
	if err := manifest.check(); err != nil {
		return err
	}
	if h.module(manifest.ID) != nil {
		return fmt.Errorf("module %s: %w: registered twice", manifest.ID, ErrInvalid)
	}
	m.Register(r)
	if err := r.check(); err != nil {
		return fmt.Errorf("module %s: %w: %w", manifest.ID, ErrInvalid, err)
	}
	h.modules = append(h.modules, r.module)
	return nil
}

// order gathers the handlers by point: by priority, then in the order of the modules.
func (h *Host) order() {
	for _, m := range h.modules {
		for _, one := range m.handlers {
			h.handlers[one.at] = append(h.handlers[one.at], one)
		}
	}
	for _, all := range h.handlers {
		slices.SortStableFunc(all, func(a, b handler) int { return cmp.Compare(a.priority, b.priority) })
	}
}

// checkAlone refuses two replacements of a service, and two tasks of the same name.
func (h *Host) checkAlone() error {
	var problems []error
	for at, all := range h.handlers {
		if (at.Kind == ReplaceService || at.Kind == RunTask) && len(all) > 1 {
			problems = append(problems, fmt.Errorf("%w: %s is attached twice, by %s and %s", ErrInvalid, at, all[0].module.manifest.ID, all[1].module.manifest.ID))
		}
	}
	return errors.Join(problems...)
}

// checkHelp declares the help of every module, running or not, beside the core's: two that claim the same
// key are found when the server starts, not the day the second is accepted.
func (h *Host) checkHelp() error {
	all := help.NewCoreRegistry()
	var problems []error
	for _, m := range h.modules {
		problems = append(problems, m.declareHelp(all))
	}
	return errors.Join(problems...)
}

func (m *module) declareHelp(into help.Declarer) error {
	for _, t := range m.help {
		if err := into.Declare(m.manifest.ID, t.locale, t.entries); err != nil {
			return fmt.Errorf("module %s: %w: %w", m.manifest.ID, ErrInvalid, err)
		}
	}
	return nil
}

func (h *Host) module(id string) *module {
	for _, m := range h.modules {
		if m.manifest.ID == id {
			return m
		}
	}
	return nil
}
