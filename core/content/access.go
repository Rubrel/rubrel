package content

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// ErrForbidden reports a caller who may see an entry but not do this to it.
var ErrForbidden = errors.New("forbidden")

// The service applies the permissions of ADR 0013 to the principal carried by the context, whatever
// surface the call comes from. A call without a principal is the process itself (the renderer, the
// scheduler, local development with an open API): every surface that takes outside requests
// authenticates and denies anonymous callers before reaching the service.

// systemActor is who the audit log names when no principal is behind a write.
var systemActor = audit.Actor{Kind: audit.User, ID: "system"}

func actorOf(ctx context.Context) audit.Actor {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		return p.AuditActor()
	}
	return systemActor
}

// ActorOf names who is acting in ctx, for the audit lines written outside this package.
func ActorOf(ctx context.Context) audit.Actor { return actorOf(ctx) }

func authorOf(ctx context.Context) string {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		return p.UserID()
	}
	return ""
}

// PublishedOnly reports whether the caller of ctx reads published content only (public read tokens).
func PublishedOnly(ctx context.Context) bool {
	p, ok := auth.PrincipalFrom(ctx)
	return ok && p.PublishedOnly()
}

// permit checks that the caller holds action on the collection, over this author's entries when the
// grant is limited to its own. An agent never publishes and never deletes, whatever it was granted
// (ADR 0016).
func permit(ctx context.Context, collection string, action capability.Action, authorID string) error {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil
	}
	if p.AuditActor().Kind == audit.Agent && (action == capability.Publish || action == capability.Delete) {
		return ErrForbidden
	}
	scope, held := p.Scope(capability.Permission{Resource: "entries", Qualifier: collection, Action: action})
	if !held || (scope == permission.Own && (authorID == "" || authorID != p.UserID())) {
		return ErrForbidden
	}
	return nil
}

// ownReads returns the author a listing is limited to, or "" for every author.
func ownReads(ctx context.Context, collection string) string {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return ""
	}
	if scope, held := p.Scope(capability.Permission{Resource: "entries", Qualifier: collection, Action: capability.Read}); held && scope == permission.Own {
		return p.UserID()
	}
	return ""
}

// Recorder appends a line to the audit log outside of a write.
type Recorder interface {
	Record(ctx context.Context, e audit.Event) error
}

// WithRefusalLog records the attempts to publish that were refused (ADR 0013).
func WithRefusalLog(r Recorder) Option {
	return func(s *Service) { s.refusals = r }
}

// Refused records that the caller of ctx was refused action on an entry. A line that cannot be written
// is logged: the refusal stands either way. A request with no caller leaves no line: anyone could
// otherwise fill the append-only log, under the server's own name.
func (s *Service) Refused(ctx context.Context, collection, id, action string) {
	if _, known := auth.PrincipalFrom(ctx); !known || s.refusals == nil {
		return
	}
	line := event(ctx, action, collection, id, map[string]any{"outcome": "refused"})
	if err := s.refusals.Record(context.WithoutCancel(ctx), line); err != nil {
		slog.ErrorContext(ctx, "audit a refused attempt", "action", action, "error", err)
	}
}

// event is the audit line of a write on an entry.
func event(ctx context.Context, action, collection, id string, detail map[string]any) audit.Event {
	e := audit.New(ctx, actorOf(ctx), action, collection+"/"+id)
	if detail != nil {
		e.Detail, _ = json.Marshal(detail) // numbers, strings and times always encode
	}
	return e
}
