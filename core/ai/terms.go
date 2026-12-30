package ai

import (
	"encoding/json"
	"slices"
)

// Terms are the terms a model chose, among those it was given.
type Terms struct {
	Terms []Term `json:"terms"`
}

// Term is a term of the site, with its name so that a person reads what they approve.
type Term struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// knownTerms refuses a term that was not offered, under that name, or that comes twice.
func knownTerms(material, answer json.RawMessage) error {
	var offered, chosen Terms
	if json.Unmarshal(material, &offered) != nil || json.Unmarshal(answer, &chosen) != nil {
		return errAnswer
	}
	for i, term := range chosen.Terms {
		if !slices.Contains(offered.Terms, term) || slices.Contains(chosen.Terms[:i], term) {
			return errAnswer
		}
	}
	return nil
}
