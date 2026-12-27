package content

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-RECH-03, ADR-0093: the entries related to one: those an editor pinned, then those that share
// its classification terms, then, once something ranks them, those that resemble it.

// RelatedField is the entry field that holds what an editor decided about its related entries. It is in
// the data, so it follows the publication workflow (ADR 0044): a pin reaches the public with the next
// publication. Its name starts with an underscore, which no field of a model can.
const RelatedField = "_related"

//go:embed related.schema.json
var relatedSchemaJSON []byte

var relatedSchema = mustCompile(relatedSchemaJSON)

const (
	// DefaultRelated and MaxRelated bound how many related entries one call returns.
	DefaultRelated = 6
	MaxRelated     = 20
	// maxRankedTerms bounds the terms of an entry that rank others.
	maxRankedTerms = 50
)

// RelatedChoices are what an editor decided about the related entries of an entry.
type RelatedChoices struct {
	Pinned   []string `json:"pinned"`
	Excluded []string `json:"excluded"`
}

// RelatedOf reads the choices in an entry's data; data without any, or malformed, gives none.
func RelatedOf(data json.RawMessage) RelatedChoices {
	return coreValue[RelatedChoices](data, RelatedField, relatedSchema)
}

// RelatedReason is why an entry is related to another.
type RelatedReason string

// The reasons, in the order the entries come.
const (
	RelatedPinned  RelatedReason = "pinned"
	RelatedTerms   RelatedReason = "terms"
	RelatedSimilar RelatedReason = "similar"
)

// RelatedEntry is an entry related to another one.
type RelatedEntry struct {
	Entry  Entry
	Reason RelatedReason
	// PinnedID is the ID an editor pinned, for RelatedPinned: Entry may be its translation.
	PinnedID string
	// SharedTerms is how many classification terms both have, for RelatedTerms.
	SharedTerms int
}

// RelatedList is what is related to an entry.
type RelatedList struct {
	Entries []RelatedEntry
	// Sources are the pinned entries and the terms the list was made from, shown or not, and Groups
	// their translation groups: a change to any of them may change the list (ADR 0012).
	Sources, Groups []string
}

// RelatedQuery asks a ranker for the entries closest to one.
type RelatedQuery struct {
	// Entry is the entry to start from, without the fields hidden from the caller.
	Entry Entry
	// Terms are the classification terms it holds, and TermFields the fields of its collection that may
	// hold some.
	Terms      []string
	TermFields []ReferenceField
	// Leave are the translation groups to leave out: its own, those pinned and those excluded.
	Leave []string
	// Published asks for entries that are online, and AuthorID, when set, for those of one author.
	Published bool
	AuthorID  string
	Limit     int
}

// RelatedMatch is an entry a ranker proposes.
type RelatedMatch struct {
	ID          string
	SharedTerms int
}

// RelatedRanker proposes the entries closest to one, best first. Its answers are candidates: the service
// reads each one again as the caller may read it, so a ranker that is late or wrong shows nothing it
// should not. It answers while a page is built, so it must read what was computed beforehand, never call a
// provider.
type RelatedRanker interface {
	RankRelated(ctx context.Context, q RelatedQuery) ([]RelatedMatch, error)
}

// WithSimilarEntries ranks related entries by likeness too, after the terms they share: the place of the
// embeddings of ADR 0002. Without it, pins and terms are all there is.
func WithSimilarEntries(r RelatedRanker) Option {
	return func(s *Service) { s.similar = r }
}

// Related lists the entries related to one, as the caller may read them. It is empty for a collection
// that did not turn related entries on.
func (s *Service) Related(ctx context.Context, collection, id string, limit int) (RelatedList, error) {
	if limit < 1 || limit > MaxRelated {
		return RelatedList{}, fmt.Errorf("%w: ask for 1 to %d related entries", ErrInvalid, MaxRelated)
	}
	e, err := s.entry(ctx, collection, id)
	if err == nil {
		err = permit(ctx, collection, capability.Read, e.AuthorID)
	}
	if err != nil {
		return RelatedList{}, err
	}
	return s.related(ctx, e, limit, PublishedOnly(ctx))
}

// PublishedRelated lists the published entries related to an entry as it is given, whatever its status:
// what its page shows, and what the preview of a draft does.
func (s *Service) PublishedRelated(ctx context.Context, e Entry, limit int) (RelatedList, error) {
	return s.related(ctx, e, limit, true)
}

func (s *Service) related(ctx context.Context, e Entry, limit int, published bool) (RelatedList, error) {
	c, err := s.repo.Collection(ctx, e.Collection)
	if err != nil || !c.Related {
		return RelatedList{}, err
	}
	// A choice or a term the caller may not read must not show through the list.
	e = rulesOf(ctx, e.Collection).entry(e)
	choices := RelatedOf(e.Data)
	fields, terms, err := s.termsOf(ctx, e)
	if err != nil {
		return RelatedList{}, err
	}
	sources := append(slices.Clone(choices.Pinned), terms...)
	groups, err := s.repo.TranslationGroups(ctx, append(slices.Clone(sources), choices.Excluded...))
	if err != nil {
		return RelatedList{}, err
	}
	list := RelatedList{Sources: sources, Groups: groupsOf(groups, sources)}
	pinned := slices.DeleteFunc(groupsOf(groups, choices.Pinned), func(g string) bool { return g == groupOf(e) })
	leave := append([]string{groupOf(e)}, append(slices.Clone(pinned), groupsOf(groups, choices.Excluded)...)...)
	if list.Entries, err = s.pinned(ctx, e, choices.Pinned, pinned, published); err != nil {
		return RelatedList{}, err
	}
	for i, p := range list.Entries {
		at := slices.IndexFunc(choices.Pinned, func(id string) bool { return groups[id] == groupOf(p.Entry) })
		list.Entries[i].PinnedID = choices.Pinned[at]
	}
	q := RelatedQuery{Entry: e, Terms: terms, TermFields: fields, Leave: leave, Published: published, AuthorID: ownReads(ctx, e.Collection)}
	if err := s.ranked(ctx, &list, q, limit); err != nil {
		return RelatedList{}, err
	}
	list.Entries = list.Entries[:min(len(list.Entries), limit)]
	return list, nil
}

// groupOf is the translation group of an entry, its own ID when it was never translated.
func groupOf(e Entry) string { return cmp.Or(e.Group, e.ID) }

// groupsOf are the groups of the ids that exist, once each, in order.
func groupsOf(groups map[string]string, ids []string) []string {
	var out []string
	for _, id := range ids {
		if g, ok := groups[id]; ok && !slices.Contains(out, g) {
			out = append(out, g)
		}
	}
	return out
}

// termsOf returns the terms an entry holds and the fields of its collection they may be in: its
// top-level reference fields to a classification. The parent of a term is its place, not a term.
func (s *Service) termsOf(ctx context.Context, e Entry) ([]ReferenceField, []string, error) {
	classifications, err := s.collectionsWhere(ctx, func(c Collection) bool { return c.Classification })
	if err != nil {
		return nil, nil, err
	}
	m, err := s.currentModel(ctx, e.Collection)
	if err != nil {
		return nil, nil, err
	}
	hidden := HiddenFields(ctx, e.Collection)
	var fields []ReferenceField
	var terms []string
	for _, f := range allFields(m) {
		found := ReferenceField{Collection: e.Collection, Key: f.Key, Multiple: f.Multiple}
		if f.Type != model.Reference || slices.Contains(hidden, f.Key) || slices.Contains(fields, found) ||
			(f.Key == ParentField && slices.Contains(f.To, e.Collection)) ||
			!slices.ContainsFunc(f.To, func(to string) bool { return slices.Contains(classifications, to) }) {
			continue
		}
		fields = append(fields, found)
		for _, id := range referencedBy([]Entry{e}, f.Key) {
			if !slices.Contains(terms, id) {
				terms = append(terms, id)
			}
		}
	}
	return fields, terms[:min(len(terms), maxRankedTerms)], nil
}

// pinned reads the entries an editor pinned, in their order: each in the language of the entry when it
// has a translation in it. One that is offline or that the caller may not read is left out.
func (s *Service) pinned(ctx context.Context, e Entry, ids, groups []string, published bool) ([]RelatedEntry, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	found, err := s.repo.EntriesByID(ctx, ids, published)
	if err != nil {
		return nil, err
	}
	translated, err := s.repo.Translations(ctx, groups, published)
	if err != nil {
		return nil, err
	}
	shown := map[string]Entry{}
	for _, p := range append(found, translated...) {
		_, known := shown[groupOf(p)]
		if (p.Locale == e.Locale || (!known && slices.Contains(ids, p.ID))) && permit(ctx, p.Collection, capability.Read, p.AuthorID) == nil {
			shown[groupOf(p)] = p
		}
	}
	var out []RelatedEntry
	for _, g := range groups {
		if p, ok := shown[g]; ok {
			out = append(out, RelatedEntry{Entry: rulesOf(ctx, p.Collection).entry(p), Reason: RelatedPinned})
		}
	}
	return out, nil
}

type ranking struct {
	reason RelatedReason
	rank   func(context.Context, RelatedQuery) ([]RelatedMatch, error)
}

// ranked fills the list up to limit: the shared terms first, then likeness, each only for the places the
// one before left.
func (s *Service) ranked(ctx context.Context, list *RelatedList, q RelatedQuery, limit int) error {
	var rankings []ranking
	if len(q.Terms) > 0 {
		rankings = append(rankings, ranking{RelatedTerms, s.repo.RankByTerms})
	}
	if s.similar != nil {
		rankings = append(rankings, ranking{RelatedSimilar, s.similar.RankRelated})
	}
	for _, r := range rankings {
		if q.Limit = limit - len(list.Entries); q.Limit <= 0 {
			return nil
		}
		matches, err := r.rank(ctx, q)
		if err != nil {
			return fmt.Errorf("rank related entries by %s: %w", r.reason, err)
		}
		entries, err := s.confirmed(ctx, matches, q, r.reason)
		if err != nil {
			return err
		}
		list.Entries = append(list.Entries, entries...)
		for _, added := range entries {
			q.Leave = append(q.Leave, groupOf(added.Entry))
		}
	}
	return nil
}

// confirmed reads the proposed entries, and keeps those the query allows and the caller may read.
func (s *Service) confirmed(ctx context.Context, matches []RelatedMatch, q RelatedQuery, reason RelatedReason) ([]RelatedEntry, error) {
	if len(matches) == 0 {
		return nil, nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}
	found, err := s.repo.EntriesByID(ctx, ids, q.Published)
	if err != nil {
		return nil, err
	}
	rules := rulesOf(ctx, q.Entry.Collection)
	var out []RelatedEntry
	for _, m := range matches {
		i := slices.IndexFunc(found, func(e Entry) bool { return e.ID == m.ID })
		if i < 0 || len(out) == q.Limit {
			continue
		}
		e := found[i]
		if e.Collection != q.Entry.Collection || e.Locale != q.Entry.Locale || slices.Contains(q.Leave, groupOf(e)) ||
			permit(ctx, e.Collection, capability.Read, e.AuthorID) != nil {
			continue
		}
		out = append(out, RelatedEntry{Entry: rules.entry(e), Reason: reason, SharedTerms: m.SharedTerms})
	}
	return out, nil
}

// pinReferences are the entries pinned in some data, which a write checks as it does any reference.
// What is excluded is not: an ID that names nothing hides nothing.
func pinReferences(data map[string]any) []reference {
	related, _ := data[RelatedField].(map[string]any)
	pinned, _ := related["pinned"].([]any)
	var out []reference
	for i, item := range pinned {
		if id, ok := item.(string); ok {
			out = append(out, reference{path: "/" + RelatedField + "/pinned/" + strconv.Itoa(i), id: id})
		}
	}
	return out
}

// pinContainment is the document the data of an entry contains when it pins id.
func pinContainment(collection, id string) Containment {
	raw, _ := json.Marshal(map[string]any{RelatedField: map[string]any{"pinned": []string{id}}}) // always encodes
	return Containment{Collection: collection, Document: raw}
}
