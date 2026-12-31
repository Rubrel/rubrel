package assist

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

const manyTexts = `{"title":"Title","code":"kept","n":12345678901234567890,"shared":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Shared"}]}]},
	"body":{"type":"doc","content":[
		{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Heading"}]},
		{"type":"paragraph","content":[{"type":"text","text":"See "},{"type":"text","text":"this","marks":[{"type":"link","attrs":{"href":"/x"}}]},{"type":"hardBreak"},{"type":"text","text":"now"}]},
		{"type":"paragraph"},{"type":"paragraph","content":[{"type":"text","text":" "}]},{"type":"paragraph","content":[{"type":"text","text":"a <1> of its own"}]},
		{"type":"codeBlock","content":[{"type":"text","text":"x := 1"}]},
		{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"Item"}]}]}]},
		{"type":"image","attrs":{"asset":"7","alt":"Alt","caption":"Caption"}},
		{"type":"details","attrs":{"summary":[{"type":"text","text":"More"}]},"content":[]},
		{"type":"button","attrs":{"href":"/y"},"content":[{"type":"text","text":"Go"}]},
		{"type":"gone"}, 3]},
	"seo":{"description":"Found"}}`

func (f *fixture) suggest(task string, before, after ai.Texts) {
	f.Helper()
	b, err := json.Marshal(before)
	if err != nil {
		f.Fatal(err)
	}
	a, err := json.Marshal(after)
	if err != nil {
		f.Fatal(err)
	}
	f.suggestions = []ai.Suggestion{{ID: "s", Task: task, Target: page, Status: ai.Pending, By: "ada", Before: b, After: a}}
}

// Spec: F-IA-02, ADR 0099: a translation puts each text back in its place, with its formatting, and touches
// nothing else. It carries no mark of generated text.
func TestTheTextsOfAnEntryAreTranslatedInPlace(t *testing.T) {
	f := newFixture(t)
	ada := person("ada", permission.All)
	f.entry.Data, f.shared = json.RawMessage(manyTexts), []string{"shared"}
	f.want(f.Service.Ask(ada, page, ai.EntryTranslation), permission.ErrInvalid) // it is not a translation
	f.entry.Group = "source"
	f.want(f.Service.Ask(ada, page, ai.EntryTranslation), nil)
	var asked struct {
		Language string `json:"language"`
		ai.Texts
	}
	if err := json.Unmarshal(f.asked[0].Data, &asked); err != nil {
		t.Fatal(err)
	}
	said := make([]string, len(asked.Texts.Texts))
	next := ai.Texts{Texts: make([]ai.TextPart, len(said))}
	for i, text := range asked.Texts.Texts {
		said[i] = text.Text
		next.Texts[i] = ai.TextPart{ID: text.ID, Text: "~" + text.Text}
	}
	if got := strings.Join(said, "|"); asked.Language != "de" || got != "Title|Heading|See <2>this</2><3/>now|Item|Caption|Alt|More|Go|Found" {
		t.Fatalf("asked %s: %s", asked.Language, got)
	}
	next.Texts[2].Text = "~<2>dies</2> jetzt<3/>"
	f.suggest(ai.EntryTranslation, asked.Texts, next)
	f.want(f.Approve(ada, "s"), nil)
	got := string(f.entry.Data)
	for _, want := range []string{
		`"title":"~Title"`, `"code":"kept"`, `12345678901234567890`, `"text":"Shared"`, `"text":"x := 1"`, `"text":"a \u003c1\u003e of its own"`,
		`[{"text":"~","type":"text"},{"marks":[{"attrs":{"href":"/x"},"type":"link"}],"text":"dies","type":"text"},{"text":" jetzt","type":"text"},{"type":"hardBreak"}]`,
		`"alt":"~Alt","asset":"7","caption":"~Caption"`, `"summary":[{"text":"~More","type":"text"}]`, `"href":"/y"`, `"description":"~Found"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%s is not in %s", want, got)
		}
	}
	if len(content.AIMarksOf(f.entry.Data)) != 0 {
		t.Error("a translation is marked as generated")
	}
}

func TestTextsThatDoNotFitAreRefused(t *testing.T) {
	ada := person("ada", permission.All)
	for name, texts := range map[string][]string{
		"too few":            {"a"},
		"a tag in a title":   {"<1>a</1>", "b", "c", "d"},
		"a broken tag":       {"a", "<2>b", "c", "d"},
		"a lost tag":         {"a", "b", "c", "d"},
		"an unknown tag":     {"a", "<9>b</9>", "c", "d"},
		"a tag without text": {"a", "<2/>", "c", "d"},
	} {
		f := newFixture(t)
		f.entry.Data = json.RawMessage(`{"title":"a","body":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"b "},{"type":"text","text":"bold","marks":[{"type":"bold"}]}]}]},"seo":{"title":"c","description":"d"}}`)
		_, slots, err := textsOf(f.entry.Data, f.Markdown.Blocks, nil)
		if err != nil || len(slots) != 4 {
			t.Fatalf("%d texts, %v", len(slots), err)
		}
		after := ai.Texts{}
		for _, text := range texts {
			after.Texts = append(after.Texts, ai.TextPart{Text: text})
		}
		f.suggest(ai.EntryProofreading, numbered(slots), after)
		if err := f.Approve(ada, "s"); err == nil || f.suggestions[0].Status != ai.Pending {
			t.Errorf("%s: %v, %s", name, err, f.suggestions[0].Status)
		}
	}
}

func TestATitleIsMarked(t *testing.T) {
	f := newFixture(t)
	ada := person("ada", permission.All)
	f.want(f.Service.Ask(ada, page, ai.EntryTitle), nil)
	f.suggestions[0].Task = ai.EntryTitle
	f.suggestions[0].Before, f.suggestions[0].After = json.RawMessage(`{"title":"Hallo"}`), json.RawMessage(`{"title":"Neu"}`)
	f.want(f.Approve(ada, "s1"), nil)
	if marks := content.AIMarksOf(f.entry.Data); !strings.Contains(string(f.entry.Data), `"title":"Neu"`) || len(marks) != 1 || marks[0].On != "title" {
		t.Errorf("entry = %s", f.entry.Data)
	}
	locked := permission.FieldRule{Collection: "pages", Field: "title", Access: permission.ReadOnly}
	f.want(f.Service.Ask(person("ada", permission.All, locked), page, ai.EntryTitle), permission.ErrInvalid)
	f.want(f.Service.Ask(person("ada", permission.All, locked), page, ai.EntryProofreading), permission.ErrInvalid)
}
