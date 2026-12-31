package content

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"

	"github.com/rubrel/rubrel/core/model"
)

// Spec: F-IA-02, F-CONT-06, ADR-0082, ADR-0099: the terms an entry may be classified with.

// TermField is a field of an entry that holds terms.
type TermField struct {
	Key      string
	Multiple bool
	// To are the classifications its terms come from.
	To []string
	// Terms are the IDs it holds.
	Terms []string
}

// Term is an entry of a classification, by its title.
type Term struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TermFields returns the fields of an entry's own blueprint that hold terms. The parent of a term is its
// place, not a term.
func (s *Service) TermFields(ctx context.Context, e Entry) ([]TermField, error) {
	classifications, err := s.collectionsWhere(ctx, func(c Collection) bool { return c.Classification })
	if err != nil || len(classifications) == 0 {
		return nil, err
	}
	m, err := s.currentModel(ctx, e.Collection)
	if err != nil {
		return nil, err
	}
	var data map[string]any
	_ = json.Unmarshal(e.Data, &data) // stored data is an object
	hidden := HiddenFields(ctx, e.Collection)
	var out []TermField
	for _, f := range m.Blueprint(blueprintOf(data)).Fields {
		to := slices.DeleteFunc(slices.Clone(f.To), func(c string) bool { return !slices.Contains(classifications, c) })
		if f.Type != model.Reference || len(to) == 0 || slices.Contains(hidden, f.Key) || (f.Key == ParentField && slices.Contains(to, e.Collection)) {
			continue
		}
		out = append(out, TermField{Key: f.Key, Multiple: f.Multiple, To: to, Terms: referencedBy([]Entry{e}, f.Key)})
	}
	return out, nil
}

// Terms returns the terms of a classification in a language, in its own order and one page at most, as
// the caller may read them.
func (s *Service) Terms(ctx context.Context, classification, locale string) ([]Term, error) {
	filter, _ := json.Marshal(map[string]string{"locale": locale}) // strings always encode
	page, err := s.Entries(ctx, classification, QueryParams{Filter: string(filter), PageSize: MaxPageSize})
	if err != nil {
		return nil, err
	}
	out := make([]Term, len(page.Entries))
	for i, e := range page.Entries {
		var titled struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal(e.Data, &titled) // a title that is not a string gives way to the slug
		out[i] = Term{ID: e.ID, Name: cmp.Or(titled.Title, e.Slug)}
	}
	return out, nil
}
