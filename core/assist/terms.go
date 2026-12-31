package assist

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/content"
)

// Terms proposed for an entry are added to those it has (ADR 0099). A field that takes one term is left to
// the editors once it has one.

type heldTerms struct {
	Terms []string `json:"terms"`
}

// openTo returns the fields that take one more term.
func openTo(fields []content.TermField) []content.TermField {
	return slices.DeleteFunc(slices.Clone(fields), func(f content.TermField) bool { return !f.Multiple && len(f.Terms) > 0 })
}

func held(fields []content.TermField) heldTerms {
	out := heldTerms{Terms: []string{}}
	for _, f := range fields {
		out.Terms = append(out.Terms, f.Terms...)
	}
	return out
}

// choices calls take with each term a field may take and does not hold, a field after the other.
func (e entry) choices(ctx context.Context, take func(content.TermField, content.Term)) error {
	taken := held(e.terms).Terms
	for _, f := range openTo(e.terms) {
		terms, err := e.termsFor(ctx, f)
		if err != nil {
			return err
		}
		for _, term := range terms {
			if !slices.Contains(taken, term.ID) {
				taken = append(taken, term.ID)
				take(f, term)
			}
		}
	}
	return nil
}

// termsFor lists the terms of the classifications of a field that the person may read.
func (e entry) termsFor(ctx context.Context, f content.TermField) ([]content.Term, error) {
	var out []content.Term
	for _, classification := range f.To {
		terms, err := e.s.Entries.Terms(ctx, classification, e.e.Locale)
		if err != nil && !errors.Is(err, content.ErrNotFound) && !errors.Is(err, content.ErrForbidden) {
			return nil, err
		}
		out = append(out, terms...)
	}
	return out, nil
}

// offeredTerms groups the terms to choose from by the field that takes them.
func (e entry) offeredTerms(ctx context.Context) ([]ai.TermGroup, error) {
	var out []ai.TermGroup
	last := ""
	err := e.choices(ctx, func(f content.TermField, term content.Term) {
		if f.Key != last {
			last = f.Key
			out = append(out, ai.TermGroup{OnlyOne: !f.Multiple})
		}
		group := &out[len(out)-1]
		group.Terms = append(group.Terms, ai.Term(term))
	})
	return out, err
}

// withTerms is the entry's data with the terms of an answer. One that is gone is refused.
func (e entry) withTerms(ctx context.Context, proposed []ai.Term) (json.RawMessage, error) {
	left := slices.Clone(proposed)
	err := e.choices(ctx, func(f content.TermField, term content.Term) {
		i := slices.IndexFunc(left, func(t ai.Term) bool { return t.ID == term.ID })
		if i < 0 {
			return
		}
		if f.Multiple {
			now, _ := e.fields[f.Key].([]any)
			e.fields[f.Key] = append(now, term.ID)
		} else if e.fields[f.Key] == nil {
			e.fields[f.Key] = term.ID
		} else {
			return // the field took another term of the same answer
		}
		left = slices.Delete(left, i, i+1)
	})
	if err != nil {
		return nil, err
	}
	if len(left) > 0 {
		return nil, errTerms
	}
	return json.Marshal(e.fields)
}
