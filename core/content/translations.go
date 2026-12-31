package content

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-I18N-01, F-CONT-05, ADR-0091: translation groups and shared fields.

// maxSlugTries bounds the suffixes tried for a translation whose slug is taken in its language.
const maxSlugTries = 20

// Rewrite is a translation that takes the shared values of the entry being saved: the entry as it
// is to be written, with the revision it was read at, and the audit line of that write.
type Rewrite struct {
	Entry Entry
	Event Event
}

// Translations lists an entry and its translations, as the caller may read them. A menu or a global
// has one entry per language, so all of them are its translations.
func (s *Service) Translations(ctx context.Context, collection, id string) ([]Entry, error) {
	e, err := s.entry(ctx, collection, id)
	if err != nil {
		return nil, err
	}
	return s.translationsOf(ctx, e, PublishedOnly(ctx))
}

func (s *Service) translationsOf(ctx context.Context, e Entry, published bool) ([]Entry, error) {
	c, err := s.repo.Collection(ctx, e.Collection)
	if err != nil {
		return nil, err
	}
	var found []Entry
	switch {
	case c.Kind.Single():
		var page Page
		page, err = s.entries(ctx, e.Collection, QueryParams{PageSize: MaxPageSize}, published)
		found = page.Entries
	case e.Group == "":
		found = []Entry{e}
	default:
		found, err = s.repo.Translations(ctx, []string{e.Group}, published)
	}
	if err != nil {
		return nil, err
	}
	rules := rulesOf(ctx, e.Collection)
	out := make([]Entry, 0, len(found))
	for _, other := range found {
		if readable(ctx, other.Collection, other.AuthorID) {
			out = append(out, rules.entry(other))
		}
	}
	return out, nil
}

// PublishedTranslations returns the published copies of the entries of the translation groups.
func (s *Service) PublishedTranslations(ctx context.Context, groups []string) ([]Entry, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	found, err := s.repo.Translations(ctx, groups, true)
	if err != nil {
		return nil, err
	}
	out := found[:0]
	for _, e := range found {
		if readable(ctx, e.Collection, e.AuthorID) {
			out = append(out, rulesOf(ctx, e.Collection).entry(e))
		}
	}
	return out, nil
}

// CreateTranslation makes a draft of an entry in another language of the site: a copy of its working
// copy, to be translated by hand. An empty slug takes the source's, with a number when it is taken.
// ErrConflict reports that the entry already has a translation in that language.
func (s *Service) CreateTranslation(ctx context.Context, collection, id, locale, slug string) (Entry, error) {
	author := authorOf(ctx)
	if err := permit(ctx, collection, capability.Create, author); err != nil {
		return Entry{}, err
	}
	source, err := s.entry(ctx, collection, id)
	if err != nil {
		return Entry{}, err
	}
	languages, err := s.Locales(ctx)
	if err != nil {
		return Entry{}, err
	}
	if !languages.Multiple() || !languages.Has(locale) {
		return Entry{}, fmt.Errorf("%w: %q is not another language of the site", ErrInvalid, locale)
	}
	existing, err := s.translationsOf(ctx, source, false)
	if err != nil {
		return Entry{}, err
	}
	if locale == source.Locale || slices.ContainsFunc(existing, func(e Entry) bool { return e.Locale == locale }) {
		return Entry{}, fmt.Errorf("%w: the entry already exists in %q", ErrConflict, locale)
	}
	draft := Entry{
		Collection: collection, Locale: locale, Slug: cmp.Or(slug, source.Slug), Data: source.Data,
		Group: cmp.Or(source.Group, source.ID), Status: Draft, AuthorID: author,
	}
	if err := s.nameSingle(ctx, &draft); err != nil {
		return Entry{}, err
	}
	if err := checkEntry(draft); err != nil {
		return Entry{}, err
	}
	if draft.SchemaVersion, err = s.validate(ctx, collection, draft.Data); err != nil {
		return Entry{}, rulesOf(ctx, collection).conceal(err)
	}
	created, err := s.insertTranslation(ctx, draft, source.ID, slug == "")
	return rulesOf(ctx, collection).entry(created), s.changed(ctx, err, Change{Collection: collection, EntryID: created.ID, Slug: created.Slug, Locale: created.Locale, Group: created.Group, Action: "entries.create"})
}

func (s *Service) insertTranslation(ctx context.Context, draft Entry, source string, numbered bool) (Entry, error) {
	base := draft.Slug
	for n := 2; ; n++ {
		created, err := s.repo.CreateEntry(ctx, draft, event(ctx, "entries.create", draft.Collection, "", map[string]any{"translation_of": source}))
		if !numbered || n > maxSlugTries || !errors.Is(err, ErrConflict) {
			return created, err
		}
		draft.Slug = base + "-" + strconv.Itoa(n)
	}
}

// sharedRewrites are the translations that take the shared values this save changes. It refuses the
// save when one of them cannot: nothing is then written (ADR 0091). It also notes in e whether the
// text to translate changes (ADR 0103).
func (s *Service) sharedRewrites(ctx context.Context, e *Entry, stored Entry, expect Expect) ([]Rewrite, error) {
	if stored.Group == "" {
		return nil, nil
	}
	if e.Locale != stored.Locale {
		return nil, fmt.Errorf("%w: an entry that has translations keeps its language", ErrInvalid)
	}
	next, err := propertiesOf(e.Data)
	if err != nil {
		return nil, err
	}
	before, err := propertiesOf(stored.Data)
	if err != nil {
		return nil, err
	}
	keys, err := s.sharedKeys(ctx, e.Collection, e.Data)
	if err != nil {
		return nil, err
	}
	e.TextChanged = textChanged(before, next, keys)
	keys = slices.DeleteFunc(keys, func(k string) bool { return bytes.Equal(before[k], next[k]) })
	if len(keys) == 0 {
		return nil, nil
	}
	others, err := s.repo.Translations(ctx, []string{stored.Group}, false)
	if err != nil {
		return nil, err
	}
	var out []Rewrite
	for _, other := range others {
		if other.ID == stored.ID {
			continue
		}
		rewrite, changed, err := s.rewrite(ctx, other, next, keys, expect)
		if err != nil {
			return nil, fmt.Errorf("the %q translation cannot take the shared values: %w", other.Locale, err)
		}
		if changed {
			rewrite.Event = event(ctx, "entries.update", e.Collection, other.ID, map[string]any{"shared_from": e.ID})
			out = append(out, rewrite)
		}
	}
	return out, nil
}

// notText are the properties a translator has nothing to do about: the place in a tree, the related
// entries, which are IDs, and the marks of what AI wrote.
var notText = []string{ParentField, RelatedField, AIField}

// textChanged reports whether a property that each language has for itself differs.
func textChanged(before, next map[string]json.RawMessage, shared []string) bool {
	return !maps.EqualFunc(own(before, shared), own(next, shared), func(a, b json.RawMessage) bool { return bytes.Equal(a, b) })
}

func own(values map[string]json.RawMessage, shared []string) map[string]json.RawMessage {
	out := maps.Clone(values)
	maps.DeleteFunc(out, func(k string, _ json.RawMessage) bool {
		return slices.Contains(shared, k) || slices.Contains(notText, k)
	})
	return out
}

// rewrite is a translation with the shared values, false when it has them already.
func (s *Service) rewrite(ctx context.Context, other Entry, values map[string]json.RawMessage, keys []string, expect Expect) (Rewrite, bool, error) {
	data, err := propertiesOf(other.Data)
	if err != nil {
		return Rewrite{}, false, err
	}
	changed := false
	for _, k := range keys {
		value, set := values[k]
		if bytes.Equal(data[k], value) {
			continue
		}
		changed = true
		if set {
			data[k] = value
		} else {
			delete(data, k)
		}
	}
	if !changed {
		return Rewrite{}, false, nil
	}
	if err := permit(ctx, other.Collection, capability.Update, other.AuthorID); err != nil {
		return Rewrite{}, false, err
	}
	if expect.Status != "" && other.Status != expect.Status {
		return Rewrite{}, false, fmt.Errorf("%w: it is not a %s", ErrConflict, expect.Status)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Rewrite{}, false, err
	}
	if err := checkLocks(ctx, other.Data, raw); err != nil {
		return Rewrite{}, false, err
	}
	version, err := s.validate(ctx, other.Collection, raw)
	if err != nil {
		return Rewrite{}, false, err
	}
	other.Data, other.SchemaVersion = raw, version
	return Rewrite{Entry: other}, true, nil
}

// SharedFields are the fields of an entry that all its translations hold alike, none when it has no
// translation: to change one is to change them all.
func (s *Service) SharedFields(ctx context.Context, e Entry) ([]string, error) {
	if e.Group == "" {
		return nil, nil
	}
	return s.sharedKeys(ctx, e.Collection, e.Data)
}

// sharedKeys are the top-level properties every translation of an entry holds alike.
func (s *Service) sharedKeys(ctx context.Context, collection string, data json.RawMessage) ([]string, error) {
	c, err := s.repo.Collection(ctx, collection)
	if err != nil {
		return nil, err
	}
	compiled, err := s.schema(ctx, c.Handle, c.SchemaVersion)
	if err != nil {
		return nil, err
	}
	tree := isTree(compiled.model, collection)
	keys := []string{model.BlueprintKey}
	var fields map[string]any
	_ = json.Unmarshal(data, &fields) // validated data is an object
	for _, f := range compiled.model.Blueprint(blueprintOf(fields)).Fields {
		// A parent is an entry of one language: its translation is another entry.
		treeParent := tree && f.Key == ParentField
		if f.Shared && !treeParent {
			keys = append(keys, f.Key)
		}
	}
	return keys, nil
}

// propertiesOf reads the properties of an entry's data, each re-encoded so that two equal values compare equal.
func propertiesOf(data json.RawMessage) (map[string]json.RawMessage, error) {
	var values map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&values); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	out := make(map[string]json.RawMessage, len(values))
	for k, v := range values {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out[k] = raw
	}
	return out, nil
}
