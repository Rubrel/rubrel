package ai

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/validation"
)

// Instructions and schemas are files of the repository, reviewed like code: tasks/<name>.md and .json. A
// golden test pins the whole request each task sends, so no change to them goes unseen.
//
//go:embed tasks/*.md tasks/*.json
var files embed.FS

// Task is one thing a model is asked to do. It has no tool and its answer is JSON that fits a schema:
// whatever the content of the site says, that is all a model can give back.
type Task struct {
	Name string
	// Classes are the kinds of data it sends.
	Classes []Class
	// Generates tells text a model wrote, which carries the public mark of ADR 0099, from routine help.
	Generates bool
	// MaxTokens bounds the answer, reasoning included, unless the profile says otherwise.
	MaxTokens int
	// MaxData bounds the material, in bytes, when an answer as long as the material must fit.
	MaxData int

	system string
	raw    json.RawMessage
	schema *validation.Schema
	// fits checks an answer of the right form against the material, nil when the form says it all.
	fits func(material, answer json.RawMessage) error
}

// The tasks.
const (
	ImageAlt     = "image.alt"
	EntrySummary = "entry.summary"
	EntryTitle   = "entry.title"
	EntryTerms   = "entry.terms"
	// EntryTranslation and EntryProofreading rewrite the texts of an entry one by one, see Texts.
	EntryTranslation  = "entry.translation"
	EntryProofreading = "entry.proofreading"
)

// Tasks lists the tasks in the order the admin shows them.
var Tasks = []Task{
	load(Task{Name: ImageAlt, Classes: []Class{Media}, Generates: true, MaxTokens: 2000}),
	load(Task{Name: EntrySummary, Classes: []Class{Text}, Generates: true, MaxTokens: 2000}),
	load(Task{Name: EntryTitle, Classes: []Class{Text}, Generates: true, MaxTokens: 2000}),
	load(Task{Name: EntryTerms, Classes: []Class{Text}, MaxTokens: 2000, fits: knownTerms}),
	load(Task{Name: EntryTranslation, Classes: []Class{Text}, MaxTokens: textTokens, MaxData: maxTexts, fits: sameTexts}),
	load(Task{Name: EntryProofreading, Classes: []Class{Text}, MaxTokens: textTokens, MaxData: maxTexts, fits: sameTexts}),
}

func load(t Task) Task {
	system, err := files.ReadFile("tasks/" + t.Name + ".md")
	schema, missing := files.ReadFile("tasks/" + t.Name + ".json")
	compiled, broken := validation.Compile(schema)
	if err := errors.Join(err, missing, broken); err != nil {
		panic(fmt.Sprintf("the AI task %s: %v", t.Name, err)) // embedded files: a test loads them all
	}
	t.system, t.raw, t.schema = string(system), schema, compiled
	return t
}

// TaskNamed returns a task by its name.
func TaskNamed(name string) (Task, bool) {
	i := slices.IndexFunc(Tasks, func(t Task) bool { return t.Name == name })
	if i < 0 {
		return Task{}, false
	}
	return Tasks[i], true
}

// Material is what a task works on: a JSON object with the texts, and an image of the library by its ID.
// Being JSON, the texts cannot end the place they are quoted in.
type Material struct {
	Data  json.RawMessage `json:"data"`
	Image string          `json:"image,omitempty"`
}

// Completion is the question a task asks a model.
func (t Task) Completion(data json.RawMessage, image *Image, p Profile) Completion {
	c := Completion{
		Model: p.Model, System: t.system, Text: string(data), Image: image, Schema: t.raw,
		MaxTokens: t.MaxTokens, Temperature: p.Temperature, Effort: p.Effort,
	}
	if p.MaxTokens > 0 {
		c.MaxTokens = p.MaxTokens
	}
	return c
}

// Check refuses an answer that does not fit the task's schema, or what it was asked about.
func (t Task) Check(material, answer json.RawMessage) error {
	if t.schema.Validate(answer) != nil {
		return errAnswer
	}
	if t.fits != nil {
		return t.fits(material, answer)
	}
	return nil
}

// imageTokens is more than any provider we know of counts for an image of the size we send.
const imageTokens = 30_000

// overhead is what a protocol adds around the texts.
const overhead = 500

// worst is the most a question can use: no tokenizer makes more tokens than there are bytes.
func (c Completion) worst() Usage {
	u := Usage{Input: len(c.System) + len(c.Text) + len(c.Schema) + overhead, Output: c.MaxTokens}
	if c.Image != nil {
		u.Input += imageTokens
	}
	return u
}
