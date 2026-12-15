package content

import (
	"context"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
)

// SearchScope is what the caller of a request may search in one collection (F-RECH-02, ADR 0076).
type SearchScope struct {
	Collection Collection
	// Hidden are the fields of the collection the caller may not read: a search neither matches them
	// nor quotes them.
	Hidden []string
	// Author, when set, is the only author whose entries the caller reads.
	Author string
}

// SearchScopes lists the collections of entries the caller may search, in handle order. A request
// without a principal is the public site: it searches the collections that have pages, and nothing of
// the others. A caller known by a token or a session searches what its permissions let it read, with
// the field rules and the own scope of ADR 0013. Global content and menus are not searched: they are
// never pages of their own (ADR 0055).
func (s *Service) SearchScopes(ctx context.Context) ([]SearchScope, error) {
	all, err := s.repo.Collections(ctx)
	if err != nil {
		return nil, err
	}
	p, known := auth.PrincipalFrom(ctx)
	var scopes []SearchScope
	for _, c := range all {
		if c.Kind.Single() {
			continue
		}
		if !known {
			if c.URLPattern != "" {
				scopes = append(scopes, SearchScope{Collection: c})
			}
			continue
		}
		if _, held := p.Scope(capability.Permission{Resource: "entries", Qualifier: c.Handle, Action: capability.Read}); held {
			scopes = append(scopes, SearchScope{Collection: c, Hidden: HiddenFields(ctx, c.Handle), Author: ownReads(ctx, c.Handle)})
		}
	}
	return scopes, nil
}
