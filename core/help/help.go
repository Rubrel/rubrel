// Package help serves the product's contextual help (F-AIDE-01, F-AIDE-02, ADR 0079): a text for every
// screen, collection, field and action, at four levels (a hint under the control, a tooltip, a panel,
// and the steps of a guided tour). The core and the modules declare their help in code, a collection's
// fields tell their own help from the schema, and the site administrator can override or enrich any of
// it, per key and per locale.
//
// Help is plain text, never markup: the admin shows it as text, so nobody who writes help can script
// the admin. It is stored as English defaults in catalog/en.json, one file per locale, so a translation
// is a new file and not a change of code.
package help

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/permission"
)

// Kinds of key. A key is "<kind>.<name>".
const (
	KindScreen     = "screen"
	KindCollection = "collection"
	KindField      = "field"
	KindAction     = "action"
	KindTour       = "tour"
)

// DefaultLocale is the language the product's own help is written in, and the last one tried.
const DefaultLocale = "en"

// Limits of what a person or a module writes, in characters.
const (
	MaxHint    = 200
	MaxTooltip = 300
	MaxPanel   = 4000
	MaxSteps   = 8
	MaxTitle   = 80
	MaxBody    = 400
)

// keyPattern is the grammar of a key: a kind, then a name that may hold the dots that separate a
// collection from its field, and the colon of a capability identifier.
var keyPattern = regexp.MustCompile(`^(screen|collection|field|action|tour)\.[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)

var (
	targetPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]{0,79}$`)
	localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,8}){0,2}$`)
)

// Key builders: the one way to write a key, so a screen, the schema and a module agree on it.

func ScreenKey(name string) string            { return KindScreen + "." + name }
func CollectionKey(handle string) string      { return KindCollection + "." + handle }
func FieldKey(collection, path string) string { return KindField + "." + collection + "." + path }
func ActionKey(name string) string            { return KindAction + "." + name }
func TourKey(name string) string              { return KindTour + "." + name }

// KindOf returns the kind of a key that passed ValidKey.
func KindOf(key string) string { kind, _, _ := strings.Cut(key, "."); return kind }

// ValidKey tells whether a key follows the grammar.
func ValidKey(key string) bool { return keyPattern.MatchString(key) }

// Errors of the package. They wrap the permission package's, which the admin routes already map to
// the answers 404 and 422.
var (
	// ErrUnknownKey is a key no module declares and no schema has.
	ErrUnknownKey = fmt.Errorf("no such help key: %w", permission.ErrNotFound)
	// ErrDuplicate is a key two modules declare in the same locale.
	ErrDuplicate = errors.New("help key declared twice")
)

// refusal is an input the person must change; the routes answer it as a validation failure.
type refusal struct{ words string }

func (r refusal) Error() string { return r.words }

func (refusal) Unwrap() error { return permission.ErrInvalid }

func invalid(format string, args ...any) error { return refusal{fmt.Sprintf(format, args...)} }

// Step is one stop of a guided tour. Target names a part of the screen (the admin marks it with
// data-help-target); a step whose target is not on the screen is shown without pointing at anything.
type Step struct {
	Target string `json:"target,omitempty"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

// Entry is the help of one key. Every level is optional; an empty one says nothing.
type Entry struct {
	// Hint is one line shown under the control.
	Hint string `json:"hint,omitempty"`
	// Tooltip is a sentence shown on request, next to the control.
	Tooltip string `json:"tooltip,omitempty"`
	// Panel is the longer text of the help panel; blank lines separate paragraphs.
	Panel string `json:"panel,omitempty"`
	// Steps are those of a tour.
	Steps []Step `json:"steps,omitempty"`
}

// Empty tells whether the entry says nothing.
func (e Entry) Empty() bool {
	return e.Hint == "" && e.Tooltip == "" && e.Panel == "" && len(e.Steps) == 0
}

// Over returns the entry with each level the other one writes replacing its own: an override that
// leaves a level empty keeps the shipped text of that level.
func (e Entry) Over(other Entry) Entry {
	if other.Hint != "" {
		e.Hint = other.Hint
	}
	if other.Tooltip != "" {
		e.Tooltip = other.Tooltip
	}
	if other.Panel != "" {
		e.Panel = other.Panel
	}
	if len(other.Steps) > 0 {
		e.Steps = other.Steps
	}
	return e
}

// Levels names the levels an entry writes, for the audit log.
func (e Entry) Levels() []string {
	var out []string
	for _, l := range []struct {
		name string
		set  bool
	}{{"hint", e.Hint != ""}, {"tooltip", e.Tooltip != ""}, {"panel", e.Panel != ""}, {"steps", len(e.Steps) > 0}} {
		if l.set {
			out = append(out, l.name)
		}
	}
	return out
}

func clean(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

// Check trims an entry and refuses what the admin could not show well. Control characters other than
// line breaks are refused, and so are markup brackets in a hint, tooltip or step: the text is shown as
// text, and a person who types "<b>" meant something the admin would not do.
func (e Entry) Check() (Entry, error) {
	e.Hint, e.Tooltip, e.Panel = clean(e.Hint), clean(e.Tooltip), clean(e.Panel)
	for _, f := range []struct {
		name, text string
		max        int
		lines      bool
	}{{"hint", e.Hint, MaxHint, false}, {"tooltip", e.Tooltip, MaxTooltip, false}, {"panel", e.Panel, MaxPanel, true}} {
		if err := text(f.name, f.text, f.max, f.lines); err != nil {
			return e, err
		}
	}
	if len(e.Steps) > MaxSteps {
		return e, invalid("a tour has at most %d steps", MaxSteps)
	}
	steps := make([]Step, len(e.Steps))
	for i, s := range e.Steps {
		s.Target, s.Title, s.Body = strings.TrimSpace(s.Target), clean(s.Title), clean(s.Body)
		switch {
		case s.Target != "" && !targetPattern.MatchString(s.Target):
			return e, invalid("step %d: the target is lowercase words joined by dots or hyphens", i+1)
		case s.Title == "" || s.Body == "":
			return e, invalid("step %d: give it a title and a text", i+1)
		}
		if err := text(fmt.Sprintf("step %d title", i+1), s.Title, MaxTitle, false); err != nil {
			return e, err
		}
		if err := text(fmt.Sprintf("step %d text", i+1), s.Body, MaxBody, false); err != nil {
			return e, err
		}
		steps[i] = s
	}
	e.Steps = steps
	return e, nil
}

func text(name, s string, max int, lines bool) error {
	if utf8.RuneCountInString(s) > max {
		return invalid("the %s has at most %d characters", name, max)
	}
	for _, r := range s {
		switch {
		case r == '\n' && lines:
		case r < ' ' || r == 0x7f:
			return invalid("the %s holds a control character", name)
		case r == '<' || r == '>':
			return invalid("the %s is plain text: leave out < and >", name)
		}
	}
	return nil
}

// NormalizeLocale lowercases a language tag and refuses what is not one.
func NormalizeLocale(locale string) (string, error) {
	l := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(locale), "_", "-"))
	if !localePattern.MatchString(l) {
		return "", invalid("the locale is a language tag such as en or fr-ca")
	}
	return l, nil
}

// Chain returns the locales to try, most specific first: "fr-ca" gives fr-ca, fr.
func Chain(locale string) []string {
	out := []string{locale}
	for {
		i := strings.LastIndex(locale, "-")
		if i < 0 {
			return out
		}
		locale = locale[:i]
		out = append(out, locale)
	}
}
