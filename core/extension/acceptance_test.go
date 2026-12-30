package extension

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/help"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

// kept is a Store in memory.
type kept struct {
	lines
	accepted map[string]Acceptance
	broken   error // of every read
	refuses  error // of every write
}

func (k *kept) Acceptances(context.Context) (json.RawMessage, error) {
	raw, err := json.Marshal(k.accepted)
	return raw, errors.Join(err, k.broken)
}

func (k *kept) Accept(ctx context.Context, module string, acceptance json.RawMessage, e audit.Event) error {
	if k.refuses != nil {
		return k.refuses
	}
	var a Acceptance
	if err := json.Unmarshal(acceptance, &a); err != nil {
		return err
	}
	k.accepted[module] = a
	return k.Record(ctx, e)
}

func (k *kept) Withdraw(ctx context.Context, module string, e audit.Event) error {
	if _, ok := k.accepted[module]; !ok {
		return permission.ErrNotFound
	}
	delete(k.accepted, module)
	return k.Record(ctx, e)
}

// actions are what was audited: the action, its target, and the reason of a refusal.
func (k *kept) actions() []string {
	var out []string
	for _, e := range k.all {
		var detail struct{ Reason string }
		_ = json.Unmarshal(e.Detail, &detail)
		out = append(out, strings.TrimSpace(e.Action+" "+e.Target+" "+detail.Reason))
	}
	return out
}

type fresh bool

func (f *fresh) Fresh(auth.Session) bool { return bool(*f) }

func holding(id string, permissions ...string) auth.Session {
	var role permission.Role
	for _, p := range permissions {
		parsed, err := capability.ParsePermission(p)
		if err != nil {
			panic(err)
		}
		role.Grants = append(role.Grants, permission.Grant{Permission: parsed, Scope: permission.All})
	}
	return auth.Session{Principal: auth.UserPrincipal(id, permission.Compile(role))}
}

// administered is a server with a module of the core and one of the site, and who administers them.
func administered(t *testing.T) (*Administration, *kept, *fresh, auth.Session) {
	t.Helper()
	store, recently := &kept{accepted: map[string]Acceptance{}}, fresh(true)
	h := host(t, Config{Core: []Module{titled("built-in", 1, adding("+"))}, Modules: []Module{titled("added", 2, adding("!"))}})
	return &Administration{Host: h, Store: store, Sessions: &recently}, store, &recently, holding("ada", "extensions.manage")
}

const titleText = "filter:test.title"

// F-EXT-02: a person who may manage the modules reads what one does, accepts it, and can withdraw it. Each
// change is audited and takes effect at once.
func TestAModuleIsAcceptedAndWithdrawn(t *testing.T) {
	s, store, _, ada := administered(t)
	ctx := t.Context()
	changed := 0
	s.Changed = func() { changed++ }
	applied := func() string { return title.Apply(ctx, s.Host, "t", about{}) }

	if err := s.Accept(ctx, ada, "added", []string{titleText}); err != nil || applied() != "t+!" {
		t.Fatalf("Accept() = %v; title %q", err, applied())
	}
	if a := store.accepted["added"]; a.By != "ada" || a.Version != "1.0.0" || a.At.IsZero() || !slices.Equal(a.Capabilities, []string{titleText}) {
		t.Errorf("kept %+v", a)
	}
	if err := s.Load(ctx); err != nil || changed != 1 {
		t.Errorf("Load() = %v; changed %d times", err, changed)
	}
	all, err := s.Modules(ctx, ada)
	if err != nil || len(all.Modules) != 2 || all.Modules[1].State != Active || all.Accepted["added"].By != "ada" {
		t.Errorf("Modules() = %+v, %v", all, err)
	}
	if err := s.Withdraw(ctx, ada, "added"); err != nil || applied() != "t+" || changed != 2 {
		t.Errorf("Withdraw() = %v; title %q; changed %d times", err, applied(), changed)
	}
	if err := s.Withdraw(ctx, ada, "added"); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("a second Withdraw() = %v", err)
	}
	if got := store.actions(); !slices.Equal(got, []string{"extensions.accept extensions/added", "extensions.withdraw extensions/added"}) {
		t.Errorf("audited %q", got)
	}
}

// Whoever may not is refused, and the refusal is audited; what was not read cannot be accepted.
func TestAcceptingIsGuarded(t *testing.T) {
	s, store, recently, ada := administered(t)
	ctx := t.Context()
	seen := []string{titleText}
	grace := holding("grace", "settings.manage", "help.manage")
	for name, tt := range map[string]struct {
		do   func() error
		want error
	}{
		"listed without the permission":    {func() error { _, err := s.Modules(ctx, grace); return err }, permission.ErrForbidden},
		"accepted without the permission":  {func() error { return s.Accept(ctx, grace, "added", seen) }, permission.ErrForbidden},
		"withdrawn without the permission": {func() error { return s.Withdraw(ctx, grace, "added") }, permission.ErrForbidden},
		"unknown":                          {func() error { return s.Accept(ctx, ada, "nowhere", seen) }, permission.ErrNotFound},
		"of the core":                      {func() error { return s.Withdraw(ctx, ada, "built-in") }, permission.ErrConflict},
		"more than what was read":          {func() error { return s.Accept(ctx, ada, "added", nil) }, permission.ErrConflict},
		"other than what was read":         {func() error { return s.Accept(ctx, ada, "added", []string{"filter:test.other"}) }, permission.ErrConflict},
	} {
		if err := tt.do(); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
	if got := store.actions(); len(got) != 3 || !strings.HasSuffix(got[0], " permission") {
		t.Errorf("audited %q", got)
	}
	*recently = false
	if err := s.Accept(ctx, ada, "added", seen); !errors.Is(err, auth.ErrReauth) {
		t.Errorf("without a recent proof of identity: %v", err)
	}
	if _, err := s.Modules(ctx, ada); err != nil {
		t.Errorf("reading asks for a proof of identity: %v", err)
	}
	if len(store.accepted) != 0 || title.Apply(ctx, s.Host, "t", about{}) != "t+" {
		t.Error("a refused module runs")
	}
}

// A database that does not answer changes nothing of what runs.
func TestAcceptancesThatCannotBeRead(t *testing.T) {
	s, store, _, ada := administered(t)
	ctx := t.Context()
	if err := s.Accept(ctx, ada, "added", []string{titleText}); err != nil {
		t.Fatal(err)
	}
	store.broken = errors.New("no database")
	if err := s.Refreshing().Run(ctx); !errors.Is(err, store.broken) || title.Apply(ctx, s.Host, "t", about{}) != "t+!" {
		t.Errorf("Load() = %v", err)
	}
	store.broken, store.refuses = nil, errors.New("read only")
	if err := s.Accept(ctx, ada, "added", []string{titleText}); !errors.Is(err, store.refuses) {
		t.Errorf("Accept() = %v", err)
	}
}

func answering(id string, answer func(context.Context, saved) (saved, error)) capability.Definition {
	const schema = `{"type": "object", "properties": {"ID": {"type": "string"}}}`
	return capability.New[saved, saved](id, "settings.manage").Title("Answer").Description("Answers.").
		Input(schema).Output(schema).Expose(capability.Palette, capability.API).Handle(answer)
}

type everyone struct{}

func (everyone) Authorize(context.Context, capability.Permission) error { return nil }

// F-IA-06, ADR 0100: a module adds an action, whose permission and surfaces are part of what is accepted.
// Its errors are its answers; a panic or a call out of time is a failure.
func TestAModuleProvidesAnAction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		errAnswer := errors.New("no such thing")
		action := answering("test.answer", func(_ context.Context, in saved) (saved, error) {
			switch in.ID {
			case "missing":
				return saved{}, errAnswer
			case "stuck":
				time.Sleep(time.Hour)
			}
			return in, nil
		})
		at := Providing(action)
		if at.String() != "action:test.answer needs settings.manage on api, palette" {
			t.Errorf("Providing() = %q", at)
		}
		h := host(t, Config{Modules: []Module{doing("answers", func(r *Registrar) { r.Action(action) }, at)}})
		if key, actions := h.Actions(); key != "" || actions != nil {
			t.Errorf("before it is accepted: %q %v", key, actions)
		}
		accepted := Accepted{"answers": {at.String()}}
		if err := h.Apply(accepted); err != nil {
			t.Fatal(err)
		}
		checkRuns(t, h, accepted, errAnswer)
		time.Sleep(time.Hour)
	})
}

func checkRuns(t *testing.T, h *Host, accepted Accepted, errAnswer error) {
	t.Helper()
	key, actions := h.Actions()
	registry := capability.NewRegistry()
	if len(actions) != 1 || key == "" || registry.Register(actions[0]) != nil {
		t.Fatalf("Actions() = %q %v", key, actions)
	}
	run := func(id string) (string, error) {
		out, err := registry.Invoke(t.Context(), capability.Palette, everyone{}, "test.answer", json.RawMessage(`{"ID": "`+id+`"}`))
		return string(out), err
	}
	if out, err := run("7"); err != nil || out != `{"ID":"7"}` {
		t.Errorf("Invoke() = %s, %v", out, err)
	}
	if _, err := run("missing"); !errors.Is(err, errAnswer) || h.Modules(accepted)[0].Failures != 0 {
		t.Errorf("an error of the action = %v", err)
	}
	if _, err := run("stuck"); !errors.Is(err, ErrFailed) || h.Modules(accepted)[0].Failures != 1 {
		t.Errorf("a stuck action = %v", err)
	}
	_ = h.Apply(nil) // withdrawn, while the registry still has the action
	if _, err := run("7"); !errors.Is(err, capability.ErrNotFound) {
		t.Errorf("a withdrawn action = %v", err)
	}
}

func TestAnActionIsChecked(t *testing.T) {
	var none *Host
	if _, actions := none.Actions(); actions != nil {
		t.Error("a nil host has actions")
	}
	bad := capability.New[saved, saved]("bad", "")
	if _, err := NewHost(Config{Modules: []Module{doing("a", func(r *Registrar) { r.Action(bad) }, Providing(bad))}}); !errors.Is(err, ErrInvalid) {
		t.Errorf("NewHost() with a bad action = %v", err)
	}
	if _, err := NewHost(Config{Modules: []Module{doing("a", func(r *Registrar) { r.Action(bad) }, title.Capability())}}); !errors.Is(err, capability.ErrInvalid) {
		t.Errorf("NewHost() with a bad action = %v", err)
	}
}

// F-EXT-03: the catalog describes every point, events included, in one order.
func TestPointsAreListed(t *testing.T) {
	byID := map[string]Point{}
	all := Points()
	for _, p := range all {
		byID[string(p.Kind)+":"+p.ID] = p
	}
	for id, want := range map[string]Point{
		"listen:test.saved":     {Kind: Listen, ID: "test.saved", Doc: "Something was saved.", Types: []string{"extension.saved"}},
		titleText:               {Kind: FilterValue, ID: "test.title", Doc: "A title.", Types: []string{"string", "extension.about"}},
		"intercept:test.remove": {Kind: InterceptOperation, ID: "test.remove", Doc: "A removal.", Types: []string{"extension.saved"}, Refuses: true},
		"replace:test.greeter":  {Kind: ReplaceService, ID: "test.greeter", Doc: "Greets.", Types: []string{"extension.greeter"}},
	} {
		if got := byID[id]; got.Doc != want.Doc || got.Refuses != want.Refuses || !slices.Equal(got.Types, want.Types) {
			t.Errorf("%s = %+v", id, got)
		}
	}
	if !slices.IsSortedFunc(all, func(a, b Point) int { return strings.Compare(string(a.Kind)+a.ID, string(b.Kind)+b.ID) }) {
		t.Errorf("not sorted: %+v", all)
	}
}

// The routes answer what the screen needs, and take back exactly what it showed.
func TestRoutes(t *testing.T) {
	s, _, _, ada := administered(t)
	served := Routes(s).SignedIn
	call := func(pattern, body string, by auth.Session) (any, error) {
		method, path, _ := strings.Cut(pattern, " ")
		r, err := http.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		r.SetPathValue("id", "added")
		return served[pattern](r, by)
	}
	const list, one = "GET " + accountshttp.AdminPrefix + "extensions", accountshttp.AdminPrefix + "extensions/{id}"
	shown := func() moduleView {
		out, err := call(list, "", ada)
		if err != nil {
			t.Fatal(err)
		}
		return out.(map[string]any)["modules"].([]moduleView)[1]
	}
	if m := shown(); m.State != Pending || m.AcceptedAt != nil || m.Capabilities[0] != (capabilityView{titleText, FilterValue, "test.title", false}) {
		t.Errorf("before = %+v", m)
	}
	if _, err := call("PUT "+one, `{"capabilities": ["`+titleText+`"]}`, ada); err != nil {
		t.Fatal(err)
	}
	if m := shown(); m.State != Active || m.AcceptedAt == nil || !m.Capabilities[0].Accepted {
		t.Errorf("accepted = %+v", m)
	}
	if _, err := call("DELETE "+one, "", ada); err != nil {
		t.Fatal(err)
	}
	var p *problem.Problem
	if _, err := call("PUT "+one, `{"everything": true}`, ada); !errors.As(err, &p) {
		t.Errorf("an unknown field = %v", err)
	}
	if _, err := call(list, "", holding("grace")); !errors.Is(err, permission.ErrForbidden) {
		t.Errorf("without the permission = %v", err)
	}
}

// Help declared by something else since the start stops the acceptance from taking effect silently.
func TestHelpThatCollidesLaterIsReported(t *testing.T) {
	texts := help.NewRegistry()
	h := host(t, Config{Modules: []Module{helping("late", "screen.x")}, Help: texts})
	if err := texts.Declare("another", "en", map[string]help.Entry{"screen.x": {Hint: "Mine."}}); err != nil {
		t.Fatal(err)
	}
	s := &Administration{Host: h, Store: &kept{accepted: map[string]Acceptance{"late": {Capabilities: []string{"help:screen.x"}}}}}
	if err := s.Load(t.Context()); !errors.Is(err, ErrInvalid) {
		t.Errorf("Load() = %v", err)
	}
}
