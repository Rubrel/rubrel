package content

import (
	"context"
	"encoding/json"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-USR-01, ADR-0013, the roles table of docs/specs/Vision-and-functional.md: there is no
// wildcard grant, so the default roles receive theirs when a collection is made.

// RoleGrant is a permission a default role receives on a new collection.
type RoleGrant struct {
	Role       string                `json:"role"`
	Permission capability.Permission `json:"-"`
	Scope      permission.Scope      `json:"scope"`
}

// MarshalJSON writes the permission in its ADR 0013 form, for the audit log.
func (g RoleGrant) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"role": g.Role, "permission": g.Permission.String(), "scope": string(g.Scope)})
}

type allowance struct {
	action capability.Action
	scope  permission.Scope
}

var (
	everything = []allowance{{capability.Read, permission.All}, {capability.Create, permission.All},
		{capability.Update, permission.All}, {capability.Publish, permission.All}, {capability.Delete, permission.All}}
	drafting = []allowance{{capability.Read, permission.All}, {capability.Create, permission.All},
		{capability.Update, permission.All}}
	ownWork = []allowance{{capability.Read, permission.Own}, {capability.Create, permission.All},
		{capability.Update, permission.Own}}
	reading = []allowance{{capability.Read, permission.All}}
)

// rolesTable is what each default role does with a collection of content, and with a classification:
// managing editors manage the classifications, editors and agents attach their terms.
var rolesTable = []struct {
	role           string
	content, terms []allowance
}{
	{"site_admin", everything, everything},
	{"managing_editor", everything, everything},
	{"editor", ownWork, reading},
	{"ai_agent", drafting, reading},
}

// defaultGrants are the grants of a new collection, never wider than what its creator holds on it: a
// creator who is not a technical administrator and holds nothing on it gives nothing.
func defaultGrants(ctx context.Context, c Collection) []RoleGrant {
	creator, known := auth.PrincipalFrom(ctx)
	var out []RoleGrant
	for _, row := range rolesTable {
		allowances := row.content
		if c.Classification {
			allowances = row.terms
		}
		if c.Kind.Single() {
			allowances = singleGrants(row.role)
		}
		for _, a := range allowances {
			g := RoleGrant{Role: row.role, Scope: a.scope,
				Permission: capability.Permission{Resource: "entries", Qualifier: c.Handle, Action: a.action}}
			if known && !g.capBy(creator) {
				continue
			}
			out = append(out, g)
		}
	}
	return out
}

// capBy narrows the grant to the scope its creator holds, and reports whether they hold it at all.
func (g *RoleGrant) capBy(creator *auth.Principal) bool {
	held, ok := creator.Scope(g.Permission)
	if ok && !held.Includes(g.Scope) {
		g.Scope = held
	}
	return ok
}

// collectionEvent is the audit line of a change of the collections themselves (F-USR-03).
func collectionEvent(ctx context.Context, action, handle string, grants []RoleGrant) audit.Event {
	e := audit.New(ctx, actorOf(ctx), action, handle)
	if len(grants) > 0 {
		e.Detail, _ = json.Marshal(map[string]any{"grants": grants}) // strings always encode
	}
	return e
}
