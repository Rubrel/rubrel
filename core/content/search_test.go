package content_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// F-RECH-02, ADR 0076, ADR 0013: where the caller of a request may search.
func TestSearchScopesFollowWhoAsks(t *testing.T) {
	f := newFlow(t)
	ctx := t.Context()
	for _, c := range []content.Collection{
		{Handle: "pages", Name: "Pages", URLPattern: "/{slug}"},
		{Handle: "site", Name: "Site", Kind: content.KindGlobal},
		{Handle: "main", Name: "Main", Kind: content.KindMenu},
	} {
		schema := json.RawMessage(`{"type": "object"}`)
		if c.Kind == content.KindMenu {
			schema = nil
		}
		if _, err := f.service.CreateCollection(ctx, c, schema); err != nil {
			t.Fatal(err)
		}
	}
	handles := func(scopes []content.SearchScope) []string {
		var out []string
		for _, s := range scopes {
			out = append(out, s.Collection.Handle)
		}
		return out
	}

	// The public site has no principal: the collections that have pages, and no global or menu.
	scopes, err := f.service.SearchScopes(ctx)
	if err != nil || !slices.Equal(handles(scopes), []string{"pages"}) {
		t.Fatalf("SearchScopes() of the public site = %v, %v; want pages only", handles(scopes), err)
	}

	role := permission.Role{Handle: "r", Name: "R", FieldRules: []permission.FieldRule{{Collection: "news", Field: "notes", Access: permission.Hidden}}}
	role.Grants = []permission.Grant{readOf("news", permission.Own), readOf("site", permission.All)}
	signedIn := user(ctx, "u1", permission.Compile(role))
	scopes, err = f.service.SearchScopes(signedIn)
	if err != nil || !slices.Equal(handles(scopes), []string{"news"}) {
		t.Fatalf("SearchScopes() of a reader = %v, %v; want what it may read, and no global", handles(scopes), err)
	}
	if s := scopes[0]; s.Author != "u1" || !slices.Equal(s.Hidden, []string{"notes"}) {
		t.Fatalf("scope = %+v; want its own scope and its hidden field", s)
	}
	if scopes, err = f.service.SearchScopes(user(ctx, "nobody", permission.Compile())); err != nil || len(scopes) != 0 {
		t.Fatalf("SearchScopes() of a caller who reads nothing = %v, %v", scopes, err)
	}
}

// readOf grants reading the entries of a collection, in a scope.
func readOf(collection string, scope permission.Scope) permission.Grant {
	return permission.Grant{Permission: capability.Permission{Resource: "entries", Qualifier: collection, Action: capability.Read}, Scope: scope}
}
