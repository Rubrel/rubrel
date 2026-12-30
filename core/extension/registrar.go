package extension

import (
	"errors"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/help"
)

// Registrar is what a module attaches its code to. What goes wrong is reported by NewHost.
type Registrar struct {
	module   *module
	attached []Capability
	problems []error
}

// attach records a module's code at a point.
func (r *Registrar) attach(at Capability, priority int, run any) {
	r.attached = append(r.attached, at)
	r.module.handlers = append(r.module.handlers, handler{r.module, at, priority, run})
}

// Help declares help texts for a locale. It is plain text, checked as the core's is (ADR 0079).
func (r *Registrar) Help(locale string, entries map[string]help.Entry) {
	for key := range entries {
		if c := Help(key); !slices.Contains(r.attached, c) { // the same key in another locale
			r.attached = append(r.attached, c)
		}
	}
	r.module.help = append(r.module.help, helpText{locale, entries})
}

// check compares what was attached with the manifest, both ways: a capability attached but not listed
// would run without being accepted, and one listed but not attached asks for an acceptance of nothing.
func (r *Registrar) check() error {
	listed := r.module.manifest.Capabilities
	slices.SortFunc(r.attached, byText)
	for _, c := range r.attached {
		if !slices.Contains(listed, c) {
			r.problems = append(r.problems, fmt.Errorf("it attaches %s, which its manifest does not list", c))
		}
	}
	for _, c := range listed {
		if !slices.Contains(r.attached, c) {
			r.problems = append(r.problems, fmt.Errorf("its manifest lists %s, which it does not attach", c))
		}
	}
	return errors.Join(r.problems...)
}
