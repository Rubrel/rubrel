package capability

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
)

type allow struct{}

func (allow) Authorize(context.Context, Permission) error { return nil }

type deny struct{}

func (deny) Authorize(_ context.Context, p Permission) error {
	return errors.New("missing " + p.String())
}

// ADR 0013 and F-IA-06: a call is refused unless the capability is exposed to the surface, the actor holds
// the permission and the input and output match their schemas.
func TestInvoke(t *testing.T) {
	r := fixtureRegistry(t)
	// The empty draft breaks the output schema (minLength of id).
	broken := validDraft("entries.broken").Handle(func(context.Context, draftInput) (draft, error) {
		return draft{}, nil
	})
	failing := validDraft("entries.failing").Handle(func(context.Context, draftInput) (draft, error) {
		return draft{}, errHandler
	})
	for _, d := range []Definition{broken, failing} {
		if err := r.Register(d); err != nil {
			t.Fatal(err)
		}
	}
	good := json.RawMessage(`{"collection": "articles", "title": "Hello"}`)
	cases := map[string]struct {
		via   Surface
		authz Authorizer
		id    string
		input json.RawMessage
		want  error
	}{
		"unknown":         {MCP, allow{}, "entries.missing", good, ErrNotFound},
		"not exposed":     {API, allow{}, "entries.createDraft", good, ErrNotExposed},
		"no authorizer":   {MCP, nil, "entries.createDraft", good, ErrForbidden},
		"denied":          {MCP, deny{}, "entries.createDraft", good, ErrForbidden},
		"input not JSON":  {MCP, allow{}, "entries.createDraft", json.RawMessage(`{`), ErrInvalidInput},
		"schema mismatch": {MCP, allow{}, "entries.createDraft", json.RawMessage(`{"title": "x"}`), ErrInvalidInput},
		"bad output":      {MCP, allow{}, "entries.broken", good, ErrInvalidOutput},
		"handler error":   {MCP, allow{}, "entries.failing", good, errHandler},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := r.Invoke(context.Background(), tc.via, tc.authz, tc.id, tc.input); !errors.Is(err, tc.want) {
				t.Fatalf("Invoke() = %v, want %v", err, tc.want)
			}
		})
	}
	out, err := r.Invoke(context.Background(), MCP, allow{}, "entries.createDraft", good)
	if err != nil || string(out) != `{"id":"articles-1","title":"Hello"}` {
		t.Fatalf("Invoke() = %s, %v", out, err)
	}
}

var errHandler = errors.New("handler failed")

// grants authorizes exactly the permissions it lists.
type grants []string

func (g grants) Authorize(_ context.Context, p Permission) error {
	if slices.Contains(g, p.String()) {
		return nil
	}
	return errors.New("missing " + p.String())
}

// ADR 0013: holding a permission on one collection grants nothing on another.
func TestInvokeChecksTheCollection(t *testing.T) {
	r := fixtureRegistry(t)
	input := json.RawMessage(`{"collection": "articles", "title": "Hello"}`)
	_, err := r.Invoke(context.Background(), MCP, grants{"entries:pages.create"}, "entries.createDraft", input)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("Invoke() with pages only = %v, want ErrForbidden", err)
	}
	if _, err := r.Invoke(context.Background(), MCP, grants{"entries:articles.create"}, "entries.createDraft", input); err != nil {
		t.Fatalf("Invoke() with articles = %v", err)
	}
}

// The JSON Schema validates the document; decoding into the Go type is a second, independent check.
func TestInvokeRejectsInputTheGoTypeCannotHold(t *testing.T) {
	r := NewRegistry()
	err := r.Register(New[draftInput, draft]("entries.loose", "entries:articles.create").
		Title("Loose").Description("Accepts any object.").
		Input(`{"type": "object"}`).Output(draftSchema).Expose(API).Handle(createDraft))
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Invoke(context.Background(), API, allow{}, "entries.loose", json.RawMessage(`{"title": 42}`))
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Invoke() = %v, want ErrInvalidInput", err)
	}
}

// Modules register while surfaces read: the registry is safe for concurrent use (go test -race).
func TestRegistryIsSafeForConcurrentUse(t *testing.T) {
	r := NewRegistry()
	var wg sync.WaitGroup
	for _, id := range []string{"entries.a", "entries.b", "entries.c", "entries.d"} {
		wg.Go(func() {
			if err := r.Register(validDraft(id)); err != nil {
				t.Error(err)
			}
			_ = r.MCPTools()
		})
	}
	wg.Wait()
	if n := len(r.All()); n != 4 {
		t.Fatalf("len(All()) = %d, want 4", n)
	}
}

// ADR 0045: a capability listing several collections is granted by any one of their permissions.
func TestInvokeAllowsAnAlternativePermission(t *testing.T) {
	r := NewRegistry()
	listing := func(id string, others ...string) Definition {
		return New[struct{}, struct{}](id, "entries:articles.read").OrAllowedBy(others...).Title("t").Description("d").
			Input(`{"type":"object"}`).Output(`{"type":"object"}`).Expose(MCP).
			Handle(func(context.Context, struct{}) (struct{}, error) { return struct{}{}, nil })
	}
	if err := r.Register(listing("site.list", "entries:pages.read")); err != nil {
		t.Fatal(err)
	}
	for held, want := range map[string]error{"entries:articles.read": nil, "entries:pages.read": nil, "entries:other.read": ErrForbidden} {
		if _, err := r.Invoke(t.Context(), MCP, grants{held}, "site.list", json.RawMessage(`{}`)); !errors.Is(err, want) {
			t.Errorf("%s: %v", held, err)
		}
	}
	tool := r.MCPTools()[0]
	if len(tool.Permissions) != 2 || tool.Permissions[0] != tool.Permission {
		t.Errorf("permissions = %v", tool.Permissions)
	}
	for _, other := range []string{"nonsense", "entries:pages.create", "assets.read"} {
		if err := r.Register(listing("site.other", other)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", other, err)
		}
	}
}

// ADR 0100: a guard sees every run of the handler and nothing the registry refuses; it decides what comes
// out of it.
func TestGuard(t *testing.T) {
	errGuard := errors.New("out of time")
	var runs int
	var stop error
	d := Guard(validDraft("entries.guarded"), func(ctx context.Context, run func(context.Context) error) error {
		runs++
		return errors.Join(run(ctx), stop)
	})
	if c, err := Describe(d); err != nil || c.ID() != "entries.guarded" {
		t.Fatalf("Describe() = %v, %v", c, err)
	}
	r := NewRegistry()
	if err := r.Register(d); err != nil {
		t.Fatal(err)
	}
	invoke := func(authz Authorizer) (json.RawMessage, error) {
		return r.Invoke(t.Context(), MCP, authz, "entries.guarded", json.RawMessage(`{"collection": "articles", "title": "Hello"}`))
	}
	if _, err := invoke(deny{}); !errors.Is(err, ErrForbidden) || runs != 0 {
		t.Errorf("refused: %v after %d runs", err, runs)
	}
	if out, err := invoke(allow{}); err != nil || len(out) == 0 || runs != 1 {
		t.Errorf("Invoke() = %s, %v after %d runs", out, err, runs)
	}
	stop = errGuard
	if out, err := invoke(allow{}); !errors.Is(err, errGuard) || out != nil {
		t.Errorf("stopped: %s, %v", out, err)
	}
	if err := r.Register(Guard(New[draftInput, draft]("bad", ""), nil)); !errors.Is(err, ErrInvalid) {
		t.Errorf("Register() of an invalid declaration = %v", err)
	}
}
