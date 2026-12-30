package content

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-CONT-07, ADR-0055: global content and menus are collections holding one entry per locale.
// They keep the permissions, revisions, publication and capabilities of any collection. A global has
// the fields its collection gives it; a menu has the fixed tree of links of menu.schema.json.

// Kind is what a collection holds.
type Kind string

// The kinds of collection.
const (
	KindEntries Kind = ""
	KindGlobal  Kind = "global"
	KindMenu    Kind = "menu"
)

// Single reports whether the collection holds one entry per locale.
func (k Kind) Single() bool { return k == KindGlobal || k == KindMenu }

// MenuDepth is how many levels a menu has, as menu.schema.json says.
const MenuDepth = 3

//go:embed menu.schema.json
var menuSchema []byte

// nameSingle gives the entry of a global or a menu its collection's handle as slug: with the unique
// slug of a locale, the database then allows only one.
func (s *Service) nameSingle(ctx context.Context, e *Entry) error {
	c, err := s.repo.Collection(ctx, e.Collection)
	// An unknown collection is reported by the checks that follow.
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err == nil && c.Kind.Single() {
		e.Slug = c.Handle
	}
	return err
}

// refuseFixed refuses a change to the fields of a menu.
func (s *Service) refuseFixed(ctx context.Context, collection string) error {
	c, err := s.repo.Collection(ctx, collection)
	if err == nil && c.Kind == KindMenu {
		return fmt.Errorf("%w: a menu has fixed fields", ErrInvalid)
	}
	return err
}

// linkable lists the collections a menu may link to: those whose entries have a page.
func (s *Service) linkable(ctx context.Context) ([]string, error) {
	return s.collectionsWhere(ctx, func(c Collection) bool { return c.URLPattern != "" })
}

// collectionsWhere lists the collections of entries that keep accepts, by handle.
func (s *Service) collectionsWhere(ctx context.Context, keep func(Collection) bool) ([]string, error) {
	collections, err := s.repo.Collections(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, c := range collections {
		if !c.Kind.Single() && keep(c) {
			out = append(out, c.Handle)
		}
	}
	return out, nil
}

// menuReferences collects the entries a level of a menu links to, and those under it.
func menuReferences(level any, path string) []reference {
	items, _ := level.([]any)
	var out []reference
	for i, item := range items {
		object, _ := item.(map[string]any)
		at := path + "/" + strconv.Itoa(i)
		if id, ok := object["entry"].(string); ok {
			out = append(out, reference{path: at + "/entry", id: id})
		}
		out = append(out, menuReferences(object["children"], at+"/children")...)
	}
	return out
}

// menuContainments are the documents a menu's data contains when one of its levels links to id.
func menuContainments(collection, id string) []Containment {
	var out []Containment
	link := map[string]any{"entry": id}
	for range MenuDepth {
		raw, _ := json.Marshal(map[string]any{"items": []any{link}}) // strings, maps and slices always encode
		out = append(out, Containment{Collection: collection, Document: raw})
		link = map[string]any{"children": []any{link}}
	}
	return out
}

// singleGrants is what each default role does with global content and menus: they are the site's
// settings rather than its articles, so site administrators manage them and the others read them.
func singleGrants(role string) []allowance {
	if role == "site_admin" {
		return everything
	}
	return []allowance{{capability.Read, permission.All}}
}
