package content

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-CONT-08, ADR-0011, ADR-0078: include=author,author.company loads the entries that reference
// fields of a page point to, up to MaxIncludeDepth levels, in one query per level.

// relation is a reference field of a collection: where it points, and whether it holds several IDs.
type relation struct {
	targets  []string
	multiple bool
}

// relationLookup returns the relations of a collection by field key: the top-level reference fields the
// caller may read. A collection it does not know has none.
type relationLookup func(collection string) map[string]relation

// parseInclude checks each path against the relations of the collections it walks: the first segment
// is a field of the collection, the next one a field of the collection the first points to, and so on.
// A path is refused as a whole, never loaded in part.
func parseInclude(raw, collection string, relations relationLookup, problems *QueryError) [][]string {
	paths := splitList(raw)
	if len(paths) > MaxIncludePaths {
		problems.add("/include", CodeMalformed, "at most %d relation paths", MaxIncludePaths)
		return nil
	}
	var out [][]string
	for i, path := range paths {
		pointer := "/include/" + strconv.Itoa(i)
		segments := strings.Split(path, ".")
		if len(segments) > MaxIncludeDepth {
			problems.add(pointer, CodeIncludeTooDeep, "relations can be included at most %d levels deep", MaxIncludeDepth)
			continue
		}
		if relations == nil || !walkable(segments, collection, relations) {
			problems.add(pointer, CodeUnknownRelation, "%q is not a relation of this collection", path)
			continue
		}
		if !slices.ContainsFunc(out, func(known []string) bool { return slices.Equal(known, segments) }) {
			out = append(out, segments)
		}
	}
	return out
}

func walkable(segments []string, collection string, relations relationLookup) bool {
	at := []string{collection}
	for _, segment := range segments {
		var next []string
		for _, c := range at {
			if r, ok := relations(c)[segment]; ok {
				next = append(next, r.targets...)
			}
		}
		if len(next) == 0 {
			return false
		}
		at = slices.Compact(slices.Sorted(slices.Values(next)))
	}
	return true
}

// relationsReader returns the lookup of the relations for one query, and a function that reports the
// first error met while reading a schema: a failing database must not read as "no such relation".
func (s *Service) relationsReader(ctx context.Context) (relationLookup, func() error) {
	var failure error
	lookup := func(collection string) map[string]relation {
		c, err := s.repo.Collection(ctx, collection)
		if err != nil {
			if err != ErrNotFound {
				failure = err
			}
			return nil
		}
		compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
		if err != nil {
			failure = err
			return nil
		}
		hidden := HiddenFields(ctx, collection)
		out := map[string]relation{}
		for _, f := range allFields(compiled.model) {
			if f.Type != model.Reference || slices.Contains(hidden, f.Key) {
				continue
			}
			r := out[f.Key]
			r.targets, r.multiple = append(r.targets, f.To...), f.Multiple
			out[f.Key] = r
		}
		return out
	}
	return lookup, func() error { return failure }
}

// included loads the entries the paths lead to, from the entries of the page: one query per path and
// level, never one per entry. Each is read as the caller reads that collection: the published copy for
// a caller limited to published content, only its own entries when its permission says so, hidden fields
// left out. An entry the caller may not read, or that does not exist, is left out silently, as it is
// when it is read directly. They come in the order they are first met.
func (s *Service) included(ctx context.Context, paths [][]string, page []Entry, published bool) ([]Entry, error) {
	loaded := &loadedEntries{known: map[string]*Entry{}}
	for _, path := range paths {
		level := page
		for _, key := range path {
			ids := referencedBy(level, key)
			if err := s.load(ctx, loaded, ids, published); err != nil {
				return nil, err
			}
			level = loaded.among(ids)
		}
	}
	return loaded.inOrder(), nil
}

// loadedEntries are the entries an include has read so far, by ID: nil for an ID that is not readable, so
// that it is not asked for twice.
type loadedEntries struct {
	known map[string]*Entry
	order []string
}

func (l *loadedEntries) among(ids []string) []Entry {
	var out []Entry
	for _, id := range ids {
		if e := l.known[id]; e != nil {
			out = append(out, *e)
		}
	}
	return out
}

func (l *loadedEntries) inOrder() []Entry {
	out := make([]Entry, 0, len(l.order))
	for _, id := range l.order {
		out = append(out, *l.known[id])
	}
	return out
}

// load reads the entries of ids that are not known yet, keeping the ones the caller may read.
func (s *Service) load(ctx context.Context, loaded *loadedEntries, ids []string, published bool) error {
	fetch := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { _, seen := loaded.known[id]; return seen })
	if len(loaded.known)+len(fetch) > MaxIncluded {
		problems := &QueryError{}
		problems.add("/include", CodeIncludeTooLarge, "the page leads to more than %d entries: ask for fewer entries or relations", MaxIncluded)
		return problems
	}
	if len(fetch) == 0 {
		return nil
	}
	found, err := s.repo.EntriesByID(ctx, fetch, published)
	if err != nil {
		return err
	}
	for _, id := range fetch {
		loaded.known[id] = nil
	}
	for _, e := range found {
		if permit(ctx, e.Collection, capability.Read, e.AuthorID) != nil {
			continue
		}
		e = rulesOf(ctx, e.Collection).entry(e)
		loaded.known[e.ID] = &e
		loaded.order = append(loaded.order, e.ID)
	}
	return nil
}

// referencedBy returns the IDs the entries hold in a top-level field, once each, in order.
func referencedBy(entries []Entry, key string) []string {
	var ids []string
	add := func(id string) {
		if uuidPattern.MatchString(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, e := range entries {
		var data map[string]json.RawMessage
		_ = json.Unmarshal(e.Data, &data) // stored data is a JSON object
		var one string
		var many []string
		switch raw := data[key]; {
		case json.Unmarshal(raw, &one) == nil:
			add(one)
		case json.Unmarshal(raw, &many) == nil:
			for _, id := range many {
				add(id)
			}
		}
	}
	return ids
}
