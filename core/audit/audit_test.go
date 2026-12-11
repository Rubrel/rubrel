package audit

import "testing"

// ADR 0013: every event carries the identifier of the request it came from.
func TestNewCarriesTheRequestID(t *testing.T) {
	ctx := WithRequestID(t.Context(), "req-1")
	e := New(ctx, Actor{Kind: User, ID: "u1"}, "roles.create", "editor")
	want := Event{Actor: Actor{Kind: User, ID: "u1"}, Action: "roles.create", Target: "editor", RequestID: "req-1"}
	if e.Actor != want.Actor || e.Action != want.Action || e.Target != want.Target || e.RequestID != want.RequestID {
		t.Fatalf("New() = %+v, want %+v", e, want)
	}
	if got := RequestID(t.Context()); got != "" {
		t.Fatalf("RequestID() without one = %q, want empty", got)
	}
}
