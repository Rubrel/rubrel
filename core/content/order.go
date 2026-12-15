package content

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/capability"
)

// Spec: F-CONT-01, ADR-0078: the entries of a collection with the manual or the tree sort mode are
// ordered by the position editors gave them.

// MaxPlaced bounds how many entries one call places.
const MaxPlaced = 1000

// Reorder places the entries of a collection in the order of ids: the first one gets position 1, the
// next 2, and so on, all or none. Entries that are not named keep the position they have and come after
// the placed ones, which is also where a new entry goes. In a tree, list the children of one parent: the
// positions order siblings. It takes the permission to update every entry of the collection, so a role
// limited to its own entries cannot reorder.
func (s *Service) Reorder(ctx context.Context, collection string, ids []string) error {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return err
	}
	if err := permit(ctx, collection, capability.Update, ""); err != nil {
		return err
	}
	switch {
	case c.Kind.Single():
		return fmt.Errorf("%w: a %s has no entries to order", ErrInvalid, c.Kind)
	case c.Sort == SortByDate:
		return fmt.Errorf("%w: the entries of %q are sorted by date: give the collection the manual or the tree sort mode first", ErrInvalid, collection)
	case len(ids) == 0 || len(ids) > MaxPlaced:
		return fmt.Errorf("%w: place between 1 and %d entries at a time", ErrInvalid, MaxPlaced)
	}
	if i := firstDuplicate(ids); i >= 0 {
		return fmt.Errorf("%w: entry %q is listed twice", ErrInvalid, ids[i])
	}
	ev := audit.New(ctx, actorOf(ctx), "entries.reorder", collection)
	ev.Detail, _ = json.Marshal(map[string]int{"entries": len(ids)}) // a map of integers always encodes
	err = s.repo.PlaceEntries(ctx, collection, ids, ev)
	return s.changed(err, Change{Collection: collection, Listing: true})
}

func firstDuplicate(ids []string) int {
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return i
		}
	}
	return -1
}
