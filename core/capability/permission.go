package capability

import (
	"fmt"
	"regexp"
	"strings"
)

// Action is the verb of a permission (ADR 0013).
type Action string

// The actions of ADR 0013.
const (
	Read    Action = "read"
	Create  Action = "create"
	Update  Action = "update"
	Publish Action = "publish"
	Delete  Action = "delete"
	Manage  Action = "manage"
)

var actions = map[Action]bool{Read: true, Create: true, Update: true, Publish: true, Delete: true, Manage: true}

// resources maps each ADR 0013 resource to whether it requires a qualifier (collection or taxonomy).
var resources = map[string]bool{
	"entries": true, "terms": true,
	"assets": false, "users": false, "settings": false, "schema": false, "extensions": false, "agents": false,
	"styles": false,
	// audit is the audit log (ADR 0052, amending ADR 0013).
	"audit": false,
	// webhooks send data to other systems (ADR 0077, amending ADR 0013).
	"webhooks": false,
	// help is the override of the contextual help (ADR 0079, amending ADR 0013).
	"help": false,
	// templates are saved from entries, and a person who holds the permission changes the blocks they lock (ADR 0080, amending ADR 0013).
	"templates": false,
	// imports bring content in from WordPress, reading a site chosen by the person who asks (ADR 0084, amending ADR 0013).
	"imports": false,
	// privacy is the export and the erasure of a person's data (ADR 0101, amending ADR 0013).
	"privacy": false,
}

var qualifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// Permission is what a capability requires of its caller, in the ADR 0013 format
// `<resource>[:<qualifier>].<action>`, e.g. `entries:articles.create` or `assets.read`.
//
// The qualifier names a collection (entries) or a taxonomy (terms) and is mandatory for them: an
// unqualified `entries.create` would let an authorizer grant it on any collection, the cross-collection
// wildcard ADR 0013 rules out. Per-collection capabilities are therefore generated per collection. The
// own/all scope belongs to the permissions a role grants, not to what a capability requires.
type Permission struct {
	Resource  string
	Qualifier string
	Action    Action
}

// ParsePermission parses and validates a permission string.
func ParsePermission(s string) (Permission, error) {
	subject, action, ok := cutLast(s, ".")
	if !ok {
		return Permission{}, fmt.Errorf("permission %q: want <resource>[:<qualifier>].<action>", s)
	}
	p := Permission{Action: Action(action)}
	var qualified bool
	p.Resource, p.Qualifier, qualified = strings.Cut(subject, ":")
	needsQualifier, known := resources[p.Resource]
	switch {
	case !known:
		return Permission{}, fmt.Errorf("permission %q: unknown resource %q", s, p.Resource)
	case !actions[p.Action]:
		return Permission{}, fmt.Errorf("permission %q: unknown action %q", s, action)
	case needsQualifier && !qualified:
		return Permission{}, fmt.Errorf("permission %q: name the %s collection or taxonomy, e.g. %s:articles", s, p.Resource, p.Resource)
	case qualified && !needsQualifier:
		return Permission{}, fmt.Errorf("permission %q: resource %q takes no qualifier", s, p.Resource)
	case qualified && !qualifierPattern.MatchString(p.Qualifier):
		return Permission{}, fmt.Errorf("permission %q: invalid qualifier %q", s, p.Qualifier)
	}
	return p, nil
}

// String returns the permission in its ADR 0013 format.
func (p Permission) String() string {
	if p.Qualifier == "" {
		return p.Resource + "." + string(p.Action)
	}
	return p.Resource + ":" + p.Qualifier + "." + string(p.Action)
}

// ReadOnly reports whether the permission only reads.
func (p Permission) ReadOnly() bool {
	return p.Action == Read
}

// ForbiddenToTokens reports whether MCP and agent tokens can never hold the permission: they can neither
// publish, nor delete, nor touch users, settings, schema, extensions or custom styles, webhooks, templates,
// imports or personal data (ADR 0013, ADR 0016, ADR 0042, ADR 0077, ADR 0080, ADR 0084, ADR 0101).
func (p Permission) ForbiddenToTokens() bool {
	switch p.Resource {
	case "users", "settings", "schema", "extensions", "styles", "audit", "webhooks", "templates", "imports", "privacy":
		return true
	}
	return p.Action == Publish || p.Action == Delete
}

func cutLast(s, sep string) (before, after string, found bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}
