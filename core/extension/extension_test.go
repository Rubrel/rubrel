package extension

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/help"
)

// stub is a module made for a test.
type stub struct {
	manifest Manifest
	register func(*Registrar)
}

func (s stub) Manifest() Manifest { return s.manifest }

func (s stub) Register(r *Registrar) {
	if s.register != nil {
		s.register(r)
	}
}

// doing is a valid module that lists these capabilities.
func doing(id string, register func(*Registrar), capabilities ...Capability) stub {
	return stub{Manifest{ID: id, Name: "Test", Description: "A module of the tests.", Version: "1.0.0", Capabilities: capabilities}, register}
}

func helping(id, key string) stub {
	return doing(id, func(r *Registrar) { r.Help("en", map[string]help.Entry{key: {Hint: "From " + id + "."}}) }, Help(key))
}

func host(t *testing.T, cfg Config) *Host {
	t.Helper()
	h, err := NewHost(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// F-EXT-01: a manifest that an administrator could not read or trust stops the server.
func TestAManifestIsChecked(t *testing.T) {
	const key = "screen.reports"
	for name, change := range map[string]func(*Manifest){
		"no id":                 func(m *Manifest) { m.ID = "" },
		"an id in capitals":     func(m *Manifest) { m.ID = "Reports" },
		"a long id":             func(m *Manifest) { m.ID = strings.Repeat("a", 65) },
		"the core's id":         func(m *Manifest) { m.ID = "core" },
		"no version":            func(m *Manifest) { m.Version = "" },
		"a loose version":       func(m *Manifest) { m.Version = "v1" },
		"no name":               func(m *Manifest) { m.Name = " " },
		"a long name":           func(m *Manifest) { m.Name = strings.Repeat("é", maxName+1) },
		"no description":        func(m *Manifest) { m.Description = "" },
		"nothing to do":         func(m *Manifest) { m.Capabilities = nil },
		"an unknown kind":       func(m *Manifest) { m.Capabilities = []Capability{{"shell", "rm"}} },
		"an invalid target":     func(m *Manifest) { m.Capabilities = []Capability{Help("nowhere")} },
		"a capability twice":    func(m *Manifest) { m.Capabilities = []Capability{Help(key), Help(key)} },
		"more than it attaches": func(m *Manifest) { m.Capabilities = append(m.Capabilities, Help("screen.other")) },
		"less than it attaches": func(m *Manifest) { m.Capabilities = []Capability{Help("screen.other")} },
	} {
		t.Run(name, func(t *testing.T) {
			m := helping("reports", key)
			change(&m.manifest)
			if h, err := NewHost(Config{Modules: []Module{m}}); !errors.Is(err, ErrInvalid) || h != nil {
				t.Errorf("NewHost() = %v, %v", h, err)
			}
		})
	}
}

// Every module that is wrong is reported at once, and so are two that claim the same name or help.
func TestModulesDoNotCollide(t *testing.T) {
	taken := help.NewCoreRegistry().Keys()[0]
	for name, modules := range map[string][]Module{
		"the same id":         {helping("a", "screen.x"), helping("a", "screen.y")},
		"the same help":       {helping("a", "screen.x"), helping("b", "screen.x")},
		"the help of Rubrel":  {helping("a", taken)},
		"help that is markup": {doing("a", func(r *Registrar) { r.Help("en", map[string]help.Entry{"screen.x": {Hint: "<b>"}}) }, Help("screen.x"))},
	} {
		if _, err := NewHost(Config{Modules: modules}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: NewHost() = %v", name, err)
		}
	}
	_, err := NewHost(Config{Modules: []Module{doing("Bad", nil), doing("worse", nil)}})
	if err == nil || !strings.Contains(err.Error(), "Bad") || !strings.Contains(err.Error(), "worse") {
		t.Errorf("NewHost() = %v, want both modules named", err)
	}
}

// F-EXT-02: a module of the site does nothing until all it does is accepted; the core's always run.
func TestAModuleRunsOnceItIsAccepted(t *testing.T) {
	texts := help.NewRegistry()
	const added = "screen.added"
	two := doing("added", func(r *Registrar) {
		r.Help("en", map[string]help.Entry{added: {Hint: "Added."}, "screen.more": {Hint: "More."}})
		r.Help("fr", map[string]help.Entry{added: {Hint: "Ajouté."}})
	}, Help("screen.more"), Help(added))
	h := host(t, Config{Core: []Module{helping("built-in", "screen.core")}, Modules: []Module{two}, Help: texts})

	declared := func(key string) bool { _, _, ok := texts.Declared("en", key); return ok }
	if !declared("screen.core") || declared(added) {
		t.Fatalf("declared at the start: core %t, added %t", declared("screen.core"), declared(added))
	}
	for _, tt := range []struct {
		accepted Accepted
		state    State
		missing  int
	}{
		{nil, Pending, 2},
		{Accepted{"other": {"help:screen.added", "help:screen.more"}}, Pending, 2},
		{Accepted{"added": {"help:screen.more"}}, Changed, 1},
		{Accepted{"added": {"help:screen.added", "help:screen.more", "help:screen.dropped"}}, Active, 0},
		{nil, Pending, 2},
		{Accepted{"added": {"help:screen.added", "help:screen.more"}}, Active, 0}, // its help is declared already
	} {
		if err := h.Apply(tt.accepted); err != nil {
			t.Fatal(err)
		}
		checkStatus(t, h, tt.accepted, tt.state, tt.missing)
		if tt.state == Changed && declared(added) {
			t.Error("a module accepted in part declared its help")
		}
	}
	if !declared(added) {
		t.Error("an accepted module's help is not declared")
	}
	if got := h.Modules(nil)[1].Manifest.Capabilities; !slices.IsSortedFunc(got, byText) {
		t.Errorf("capabilities = %v, want them sorted", got)
	}
}

func checkStatus(t *testing.T, h *Host, accepted Accepted, want State, missing int) {
	t.Helper()
	all := h.Modules(accepted)
	if len(all) != 2 || !all[0].Core || all[0].State != Active || len(all[0].New) != 0 {
		t.Fatalf("the core's module = %+v", all)
	}
	if got := all[1]; got.Core || got.State != want || len(got.New) != missing || h.module("added").active.Load() != (want == Active) {
		t.Errorf("accepted %v: %+v", accepted, got)
	}
}

// Help that is refused when it is declared is reported, not lost.
func TestApplyReportsHelpItCannotDeclare(t *testing.T) {
	texts := help.NewRegistry()
	if err := texts.Declare("another", "en", map[string]help.Entry{"screen.x": {Hint: "Mine."}}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewHost(Config{Core: []Module{helping("late", "screen.x")}, Help: texts}); !errors.Is(err, ErrInvalid) {
		t.Errorf("NewHost() = %v", err)
	}
}

// A server without modules has no host.
func TestNoHost(t *testing.T) {
	var none *Host
	if err := none.Apply(nil); err != nil || none.Modules(nil) != nil {
		t.Errorf("a nil host: %v, %v", err, none.Modules(nil))
	}
}
