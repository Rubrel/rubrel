package extension

import (
	"context"
	"fmt"
	"strings"

	"github.com/rubrel/rubrel/core/capability"
)

// Providing is the capability of adding an action to the registry (ADR 0014). It says what the action
// needs of its caller and which surfaces offer it, so that none of it changes without being accepted.
func Providing(action capability.Definition) Capability {
	c, err := capability.Describe(action)
	if err != nil {
		return Capability{Kind: ProvideAction} // which no manifest may list; Action tells why
	}
	var needs, on []string
	for _, p := range c.Permissions() {
		needs = append(needs, p.String())
	}
	for _, s := range c.Surfaces() {
		on = append(on, string(s))
	}
	return Capability{ProvideAction, c.ID() + " needs " + strings.Join(needs, " or ") + " on " + strings.Join(on, ", ")}
}

// Action adds an action to the registry. The registry checks the permission of the caller and both
// schemas, as it does for the core's own.
func (r *Registrar) Action(action capability.Definition) {
	if _, err := capability.Describe(action); err != nil {
		r.problems = append(r.problems, err)
	}
	r.attach(Providing(action), DefaultPriority, action)
}

// Actions are those of the modules that run, to register after the core's: the core's win when two have
// the same identifier. The key changes whenever the list does.
func (h *Host) Actions() (key string, actions []capability.Definition) {
	if h == nil {
		return "", nil
	}
	for _, m := range h.modules {
		if !m.active.Load() {
			continue
		}
		for _, one := range m.handlers {
			if action, ok := one.run.(capability.Definition); ok {
				key += one.at.String() + "\n"
				actions = append(actions, capability.Guard(action, h.acting(m, one.at)))
			}
		}
	}
	return key, actions
}

// acting runs an action within its time. What it answers, an error included, is the caller's; only a
// panic or a call out of time is a failure of the module.
func (h *Host) acting(m *module, at Capability) func(context.Context, func(context.Context) error) error {
	return func(ctx context.Context, run func(context.Context) error) error {
		if !m.active.Load() { // withdrawn since the registry was built
			return fmt.Errorf("%s: %w", at.Target, capability.ErrNotFound)
		}
		var answer error
		if err := h.call(ctx, m, at, actionLimit, func(ctx context.Context) error { answer = run(ctx); return nil }); err != nil {
			return err
		}
		return answer
	}
}
