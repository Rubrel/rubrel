package capability

import "testing"

// ADR 0013: permissions are <resource>[:<qualifier>].<action>, deny by default.
func TestParsePermission(t *testing.T) {
	valid := map[string]Permission{
		"entries:articles.create": {Resource: "entries", Qualifier: "articles", Action: Create},
		"terms:tags.read":         {Resource: "terms", Qualifier: "tags", Action: Read},
		"terms:tags.update":       {Resource: "terms", Qualifier: "tags", Action: Update},
		"assets.delete":           {Resource: "assets", Action: Delete},
		"settings.manage":         {Resource: "settings", Action: Manage},
		"styles.manage":           {Resource: "styles", Action: Manage},
		"webhooks.manage":         {Resource: "webhooks", Action: Manage},
		"templates.manage":        {Resource: "templates", Action: Manage},
		"imports.manage":          {Resource: "imports", Action: Manage},
		"privacy.manage":          {Resource: "privacy", Action: Manage},
	}
	for s, want := range valid {
		got, err := ParsePermission(s)
		if err != nil || got != want {
			t.Errorf("ParsePermission(%q) = %+v, %v; want %+v", s, got, err, want)
		}
		if got.String() != s {
			t.Errorf("String() = %q, want %q", got.String(), s)
		}
	}
	invalid := []string{
		"", "entries", "entries.read", "terms.update", "entries:articles.write", "pages.read", "assets:logos.read",
		"entries:.read", "entries:Bad.read", "entries:a.b.read", "webhooks:hooks.manage", "templates:news.manage",
	}
	for _, s := range invalid {
		if _, err := ParsePermission(s); err == nil {
			t.Errorf("ParsePermission(%q) succeeded, want an error", s)
		}
	}
}

// ADR 0013 and ADR 0016: MCP and agent tokens never hold publish, delete, users, settings, schema or
// extensions.
func TestForbiddenToTokens(t *testing.T) {
	cases := map[string]bool{
		"entries:pages.read": false, "entries:articles.update": false, "assets.create": false, "agents.read": false,
		"entries:articles.publish": true, "assets.delete": true, "users.read": true, "settings.read": true,
		"schema.read": true, "extensions.manage": true, "styles.manage": true,
		"webhooks.manage": true, "templates.manage": true, "imports.manage": true, "privacy.manage": true,
	}
	for s, want := range cases {
		p, err := ParsePermission(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.ForbiddenToTokens(); got != want {
			t.Errorf("%s: ForbiddenToTokens() = %v, want %v", s, got, want)
		}
	}
}
