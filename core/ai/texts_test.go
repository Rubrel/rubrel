package ai

import (
	"encoding/json"
	"fmt"
	"testing"
)

// Spec: ADR 0099: what is not text in a text is a numbered tag, which an answer moves but neither loses nor
// makes up.
func TestTextsKeepTheirTags(t *testing.T) {
	for text, want := range map[string]string{
		"":                           "[]",
		"plain":                      "[{ plain}]",
		"a <1>b</1><2/> c":           "[{ a } {1 b} {2 } {  c}]",
		"<1>a":                       "",
		"a</1>":                      "",
		"<1></1>":                    "",
		"<1>a<2>b</2></1>":           "",
		"2 < 3 and <b>bold</b> stay": "[{ 2 < 3 and <b>bold</b> stay}]",
	} {
		got, err := Pieces(text)
		if (err != nil) != (want == "") || (err == nil && fmt.Sprint(got) != want) {
			t.Errorf("%q is %v, %v", text, got, err)
		}
	}
	task, _ := TaskNamed(EntryTranslation)
	asked := json.RawMessage(`{"language":"fr","texts":[{"id":"1","text":"a <1>b</1>"}]}`)
	for answer, fits := range map[string]bool{
		`{"texts":[{"id":"1","text":"<1>b</1> a"}]}`:                        true,
		`{"texts":[{"id":"2","text":"<1>b</1> a"}]}`:                        false,
		`{"texts":[{"id":"1","text":"</1>b<1> a"}]}`:                        false,
		`{"texts":[{"id":"1","text":"<1>b</1>"},{"id":"2","text":"more"}]}`: false,
		`{"texts":3}`: false,
	} {
		if err := task.Check(asked, json.RawMessage(answer)); (err == nil) != fits {
			t.Errorf("%s: %v", answer, err)
		}
	}
	if task.Check(json.RawMessage(`[]`), json.RawMessage(`{"texts":[]}`)) == nil {
		t.Error("a material of another form fits")
	}
	classify, _ := TaskNamed(EntryTerms)
	if classify.Check(json.RawMessage(`[]`), json.RawMessage(`{"terms":[]}`)) == nil {
		t.Error("terms fit a material of another form")
	}
}
