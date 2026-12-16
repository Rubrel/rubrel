package media

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// The service applies the permissions of ADR 0013 ("assets.<action>") to the principal carried by
// the context, whatever surface the call comes from. A call without a principal is the process itself
// or local development with an open API: every surface that takes outside requests authenticates and
// denies anonymous callers first.

// permit checks that the caller holds action over files uploaded by owner; a grant limited to the
// caller's own files does not cover an empty or another owner. An agent never deletes (ADR 0016).
func permit(ctx context.Context, action capability.Action, owner string) error {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return nil
	}
	if p.AuditActor().Kind == audit.Agent && action == capability.Delete {
		return ErrForbidden
	}
	scope, held := p.Scope(capability.Permission{Resource: "assets", Action: action})
	if !held || (scope == permission.Own && (owner == "" || owner != p.UserID())) {
		return ErrForbidden
	}
	return nil
}

// holds checks a permission that is not about files.
func holds(ctx context.Context, permission capability.Permission) error {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		if _, held := p.Scope(permission); !held {
			return ErrForbidden
		}
	}
	return nil
}

// actorOf is who the audit log names for a change.
func actorOf(ctx context.Context) audit.Actor {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		return p.AuditActor()
	}
	return audit.Actor{Kind: audit.User, ID: "system"}
}

// permitSurvey is permit for what tells about more than one known file: the list, and where a file
// is used. A public read token, meant for published content, gets neither: it would learn of files
// and entries not yet published.
func permitSurvey(ctx context.Context) error {
	if p, ok := auth.PrincipalFrom(ctx); ok && p.PublishedOnly() {
		return ErrForbidden
	}
	return permit(ctx, capability.Read, "")
}

// visible returns a usage as the caller may see it, and whether they may see it at all: the entry's
// collection decides, and a role that hides the title field gets no title.
func visible(ctx context.Context, u Usage) (Usage, bool) {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return u, true
	}
	scope, held := p.Scope(capability.Permission{Resource: "entries", Qualifier: u.Collection, Action: capability.Read})
	if !held || (scope == permission.Own && u.AuthorID != p.UserID()) {
		return Usage{}, false
	}
	if !p.FieldAccess(u.Collection, "title").CanRead() {
		u.Title = ""
	}
	return u, true
}

// event is the audit line of a write on an asset.
func event(ctx context.Context, action, id string, detail map[string]any) audit.Event {
	resource, _, _ := strings.Cut(action, ".")
	e := audit.New(ctx, actorOf(ctx), action, resource+"/"+id)
	if detail != nil {
		e.Detail, _ = json.Marshal(detail) // strings and numbers always encode
	}
	return e
}
