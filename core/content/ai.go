package content

import (
	_ "embed"
	"encoding/json"
	"slices"
	"time"
)

// Spec: F-IA-04, F-IA-09, ADR-0099: what a model wrote in an entry, and which write brought it.

// AIField is the entry field that holds the marks of what AI wrote. Being in the data, a mark is revised
// and published with the text it is about. Its name starts with an underscore, which no field of a model can.
const AIField = "_ai"

//go:embed ai.schema.json
var aiSchemaJSON []byte

var aiSchema = mustCompile(aiSchemaJSON)

// AIMark says that a model wrote a field or a block of an entry.
type AIMark struct {
	// On is a field, such as "seo.description", or "block:" and a block's ID.
	On         string    `json:"on"`
	At         time.Time `json:"at"`
	Model      string    `json:"model,omitempty"`
	Suggestion string    `json:"suggestion,omitempty"`
}

type aiMarks struct {
	Marks []AIMark `json:"marks"`
}

// AIMarksOf reads the marks in an entry's data; data without any, or malformed, gives none.
func AIMarksOf(data json.RawMessage) []AIMark {
	return coreValue[aiMarks](data, AIField, aiSchema).Marks
}

// WithAIMark returns data with a mark, in place of the one on the same field or block.
func WithAIMark(data json.RawMessage, mark AIMark) (json.RawMessage, error) {
	marks := slices.DeleteFunc(AIMarksOf(data), func(m AIMark) bool { return m.On == mark.On })
	return withField(data, AIField, aiMarks{append(marks, mark)})
}

func withField(data json.RawMessage, name string, value any) (json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	fields[name] = raw
	return json.Marshal(fields)
}

// WithTitle returns data with a title.
func WithTitle(data json.RawMessage, title string) (json.RawMessage, error) {
	return withField(data, "title", title)
}

// WithSEODescription returns data whose SEO field has this description, the rest of it unchanged.
func WithSEODescription(data json.RawMessage, description string) (json.RawMessage, error) {
	var stored struct {
		SEO map[string]any `json:"seo"`
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, err
	}
	seo := stored.SEO
	if seo == nil {
		seo = map[string]any{}
	}
	seo["description"] = description
	return withField(data, SEOField, seo)
}

// keepAIMarks brings the stored marks along when a write does not speak of them: a program that sends the
// fields it knows does not take a mark away by silence. Sending the field, even empty, decides.
func keepAIMarks(stored, next json.RawMessage) json.RawMessage {
	marks := AIMarksOf(stored)
	var fields map[string]json.RawMessage
	if len(marks) == 0 || json.Unmarshal(next, &fields) != nil || fields == nil {
		return next
	}
	if _, given := fields[AIField]; given {
		return next
	}
	kept, _ := withField(next, AIField, aiMarks{marks}) // decoded just above, and marks always encode
	return kept
}
