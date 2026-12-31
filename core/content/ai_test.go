package content

import (
	"encoding/json"
	"testing"
	"time"
)

// Spec: F-IA-04, F-IA-09, ADR-0099.
func TestMarksOfWhatAIWrote(t *testing.T) {
	at := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	data := json.RawMessage(`{"title":"A","seo":{"title":"T"}}`)
	must := func(next json.RawMessage, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		data = next
	}
	must(WithSEODescription(data, "First"))
	must(WithAIMark(data, AIMark{On: "seo.description", At: at, Model: "a", Suggestion: "1"}))
	must(WithAIMark(data, AIMark{On: "block:b1", At: at}))
	must(WithAIMark(data, AIMark{On: "seo.description", At: at, Model: "b"}))
	marks := AIMarksOf(data)
	if len(marks) != 2 || marks[1].Model != "b" || !marks[1].At.Equal(at) || SEOOf(data) != (SEO{Title: "T", Description: "First"}) {
		t.Fatalf("data = %s", data)
	}
	if got, _ := WithSEODescription(json.RawMessage(`{}`), "x"); string(got) != `{"seo":{"description":"x"}}` {
		t.Errorf("data = %s", got)
	}
	for _, broken := range []string{`[]`, `{"seo":3}`} {
		if _, err := WithSEODescription(json.RawMessage(broken), "x"); err == nil {
			t.Errorf("%s took a description", broken)
		}
	}
	if _, err := WithAIMark(json.RawMessage(`[]`), AIMark{}); err == nil {
		t.Error("data that is no object took a mark")
	}
	if _, err := withField(json.RawMessage(`{}`), "x", func() {}); err == nil {
		t.Error("a function was stored")
	}

	// A write that does not speak of the marks keeps them; one that does decides.
	for next, want := range map[string]int{`{"title":"B"}`: 2, `{"title":"B","_ai":{}}`: 0, `[]`: 0, `null`: 0} {
		if got := keepAIMarks(data, json.RawMessage(next)); len(AIMarksOf(got)) != want {
			t.Errorf("%s became %s", next, got)
		}
	}
	if got := keepAIMarks(json.RawMessage(`{}`), json.RawMessage(`{"title":"B"}`)); string(got) != `{"title":"B"}` {
		t.Errorf("an entry without marks became %s", got)
	}
}
