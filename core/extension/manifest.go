package extension

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/help"
)

// Kind is what a capability lets a module do.
type Kind string

// The kinds there are.
const (
	// Listen hears an event, once what it tells of is committed.
	Listen Kind = "listen"
	// FilterValue changes a value on its way.
	FilterValue Kind = "filter"
	// InterceptOperation may refuse an operation.
	InterceptOperation Kind = "intercept"
	// ReplaceService puts its own implementation in place of the core's.
	ReplaceService Kind = "replace"
	// ProvideAction adds an action to the registry of ADR 0014.
	ProvideAction Kind = "action"
	// RunTask runs work again and again.
	RunTask Kind = "task"
	// HelpText writes the contextual help of a key.
	HelpText Kind = "help"
)

// kinds gives each kind the targets it takes.
var kinds = map[Kind]func(target string) bool{
	Listen:             identifier.MatchString,
	FilterValue:        identifier.MatchString,
	InterceptOperation: identifier.MatchString,
	ReplaceService:     identifier.MatchString,
	ProvideAction:      func(target string) bool { return target != "" }, // Providing writes it
	RunTask:            modulePattern.MatchString,
	HelpText:           help.ValidKey,
}

// Capability is one thing a module does: a kind and what it does it to. It is not a capability of the
// registry of actions (core/capability), which a module may add to.
type Capability struct {
	Kind   Kind
	Target string
}

// String writes the capability as it is stored, audited and shown: "help:screen.reports".
func (c Capability) String() string { return string(c.Kind) + ":" + c.Target }

// Help is the capability of writing the help of a key.
func Help(key string) Capability { return Capability{HelpText, key} }

func (c Capability) check() error {
	valid, known := kinds[c.Kind]
	if !known {
		return fmt.Errorf("%q is not a kind of capability", c.Kind)
	}
	if !valid(c.Target) {
		return fmt.Errorf("%s: %q is not a valid target", c.Kind, c.Target)
	}
	return nil
}

// Manifest says what a module is and everything it does. An administrator reads it before accepting.
type Manifest struct {
	// ID is stable: acceptances are kept under it. Lower case words joined by hyphens.
	ID string
	// Name and Description are English, as every default text.
	Name, Description string
	// Version is a semantic version, such as 1.4.0. A new version is accepted again only when it does more.
	Version string
	// Capabilities are everything the module attaches, no more and no less.
	Capabilities []Capability
}

const (
	maxName        = 80
	maxDescription = 400
)

var (
	modulePattern  = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	versionPattern = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?$`)
)

// check validates the manifest on its own.
func (m Manifest) check() error {
	refuse := func(why string, args ...any) error {
		return fmt.Errorf("module %q: %w: "+why, append([]any{m.ID, ErrInvalid}, args...)...)
	}
	switch {
	case len(m.ID) > 64 || !modulePattern.MatchString(m.ID) || m.ID == help.CoreModule:
		return refuse("the id is lower case words joined by hyphens, and not %q", help.CoreModule)
	case !versionPattern.MatchString(m.Version):
		return refuse("the version is a semantic version such as 1.0.0, not %q", m.Version)
	case !short(m.Name, maxName) || !short(m.Description, maxDescription):
		return refuse("give it a name of at most %d characters and a description of at most %d", maxName, maxDescription)
	case len(m.Capabilities) == 0:
		return refuse("it does nothing")
	}
	for i, c := range m.Capabilities {
		if err := c.check(); err != nil {
			return refuse("%w", err)
		}
		if i > 0 && c == m.Capabilities[i-1] {
			return refuse("%s is listed twice", c)
		}
	}
	return nil
}

func short(s string, max int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max
}

// sorted returns the manifest with its capabilities in one order, whatever the module wrote.
func (m Manifest) sorted() Manifest {
	m.Capabilities = slices.Clone(m.Capabilities)
	slices.SortFunc(m.Capabilities, byText)
	return m
}

func byText(a, b Capability) int { return cmp.Compare(a.String(), b.String()) }
