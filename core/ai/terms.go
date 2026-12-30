package ai

import (
	"encoding/json"
	"slices"
)

// Term is a term of the site, with its name so that a person reads what they approve.
type Term struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Terms are the terms a model chose, among those it was given.
type Terms struct {
	Terms []Term `json:"terms"`
}

// TermGroups are the terms a model may choose from. A term is in one group only.
type TermGroups struct {
	Groups []TermGroup `json:"groups"`
}

// TermGroup is what a field of the entry may take, one term at most when OnlyOne.
type TermGroup struct {
	OnlyOne bool   `json:"only_one"`
	Terms   []Term `json:"terms"`
}

// knownTerms refuses a term that was not offered, under that name, or that comes twice, and more than one
// where only one fits.
func knownTerms(material, answer json.RawMessage) error {
	var offered TermGroups
	var chosen Terms
	if json.Unmarshal(material, &offered) != nil || json.Unmarshal(answer, &chosen) != nil {
		return errAnswer
	}
	left := chosen.Terms
	for _, group := range offered.Groups {
		before := len(left)
		for _, term := range group.Terms {
			if i := slices.Index(left, term); i >= 0 {
				left = slices.Delete(slices.Clone(left), i, i+1)
			}
		}
		if group.OnlyOne && before-len(left) > 1 {
			return errAnswer
		}
	}
	if len(left) > 0 {
		return errAnswer
	}
	return nil
}
