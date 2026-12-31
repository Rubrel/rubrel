// Package audit describes the append-only audit log (ADR 0013, F-USR-03): every write, permission
// change, token creation, use of a token from a new address and refused sensitive access is recorded
// with its actor, its action, its target and the request it came from.
package audit

import (
	"context"
	"encoding/json"
	"net/netip"
)

// ActorKind tells who acted: a person, a token or a site agent (ADR 0016).
type ActorKind string

const (
	User  ActorKind = "user"
	Token ActorKind = "token"
	Agent ActorKind = "agent"
	// Anonymous is a caller nobody identified, such as a failed sign-in (ADR 0046).
	Anonymous ActorKind = "anonymous"
	// AI is the author of a revision that applies an AI suggestion, whose ID it has (ADR 0099). It never
	// acts: the log names the person who approved.
	AI ActorKind = "ai"
)

// Actor identifies who acted. ID is a user, token or agent identifier; the log keeps it even after the
// actor is deleted, so it is not a foreign key.
type Actor struct {
	Kind ActorKind
	ID   string
}

// Event is one line of the audit log. Stores append it in the same transaction as the change it
// describes, so a change is never committed without its line. Action is a capability identifier or a dotted event name such as
// "tokens.create"; Detail never holds a secret.
type Event struct {
	Actor     Actor
	Action    string
	Target    string
	RequestID string
	Address   netip.Addr
	Detail    json.RawMessage
}

type requestIDKey struct{}

// WithRequestID returns ctx carrying the request identifier, which every event recorded during the
// request repeats; the HTTP layer sets it once per request.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID returns the request identifier carried by ctx, or "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// New returns an event for the request in ctx.
func New(ctx context.Context, by Actor, action, target string) Event {
	return Event{Actor: by, Action: action, Target: target, RequestID: RequestID(ctx)}
}
