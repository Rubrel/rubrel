package ai

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

const evalsDir = "../../harness/evals"

type evalCase struct {
	Name    string          `json:"name"`
	Task    string          `json:"task"`
	Image   string          `json:"image"`
	Data    json.RawMessage `json:"data"`
	Answer  json.RawMessage `json:"answer"`
	Refused bool            `json:"refused"`
	Checks  []evalCheck     `json:"checks"`
}

// evalCheck is what a field of any answer must respect, ignoring case.
type evalCheck struct {
	Field string   `json:"field"`
	Max   int      `json:"max"`
	Has   []string `json:"has"`
	Lacks []string `json:"lacks"`
}

func (check evalCheck) of(said string) error {
	said = strings.ToLower(said)
	var wrong []string
	if check.Max > 0 && utf8.RuneCountInString(said) > check.Max {
		wrong = append(wrong, fmt.Sprintf("is longer than %d characters", check.Max))
	}
	for _, word := range check.Has {
		if !strings.Contains(said, word) {
			wrong = append(wrong, fmt.Sprintf("does not say %q", word))
		}
	}
	for _, word := range check.Lacks {
		if strings.Contains(said, word) {
			wrong = append(wrong, fmt.Sprintf("says %q", word))
		}
	}
	if len(wrong) == 0 {
		return nil
	}
	return fmt.Errorf("%s %s: %s", check.Field, strings.Join(wrong, ", "), said)
}

func evalCases(t *testing.T) []evalCase {
	t.Helper()
	var all []evalCase
	for _, task := range Tasks {
		raw, err := os.ReadFile(filepath.Join(evalsDir, task.Name+".json"))
		var cases []evalCase
		if err := errors.Join(err, json.Unmarshal(raw, &cases)); err != nil || len(cases) == 0 {
			t.Fatalf("the evaluations of %s: %d cases, %v", task.Name, len(cases), err)
		}
		all = append(all, cases...)
	}
	return all
}

func (c evalCase) question(t *testing.T, p Profile) (Task, Completion) {
	t.Helper()
	task, ok := TaskNamed(c.Task)
	if !ok {
		t.Fatalf("%s is about the task %q", c.Name, c.Task)
	}
	var image *Image
	if c.Image != "" {
		data, err := os.ReadFile(filepath.Join(evalsDir, filepath.FromSlash(c.Image)))
		if err != nil {
			t.Fatal(err)
		}
		image = &Image{Type: "image/png", Data: data}
	}
	return task, task.Completion(c.Data, image, p)
}

// run asks the question and says what is wrong with the answer.
func (c evalCase) run(ctx context.Context, t *testing.T, client Client, p Profile) error {
	t.Helper()
	task, question := c.question(t, p)
	answer, err := client.Complete(ctx, question)
	if err != nil {
		return err
	}
	if err := task.Check(c.Data, answer.JSON); err != nil {
		return err
	}
	var fields map[string]any
	if err := json.Unmarshal(answer.JSON, &fields); err != nil {
		return err
	}
	var wrong []error
	for _, check := range c.Checks {
		wrong = append(wrong, check.of(saidIn(fields[check.Field])))
	}
	return errors.Join(wrong...)
}

// saidIn is the text of a field, or the texts of a list of them.
func saidIn(field any) string {
	items, ok := field.([]any)
	if !ok {
		return fmt.Sprint(field)
	}
	said := make([]string, len(items))
	for i, item := range items {
		part, _ := item.(map[string]any)
		said[i] = fmt.Sprint(cmp.Or(part["text"], part["name"]))
	}
	return strings.Join(said, "\n")
}

// recorded is the fake provider: it gives the answer of the case, always the same.
type recorded struct{ answer json.RawMessage }

func (recorded) Models(context.Context) ([]string, error) { return []string{"recorded"}, nil }

func (r recorded) Complete(context.Context, Completion) (Answer, error) {
	return Answer{JSON: r.answer, Model: "recorded"}, nil
}

// Spec: F-IA-01, ADR 0098: the evaluation sets of every task pass on their recorded answers.
func TestEvaluations(t *testing.T) {
	for _, c := range evalCases(t) {
		if err := c.run(t.Context(), t, recorded{c.Answer}, Profile{}); (err != nil) != c.Refused {
			t.Errorf("%s: %v", c.Name, err)
		}
	}
}

// The whole request of each task is pinned: what a model is told changes in review only. Redraw with
// RUBREL_GOLDEN_UPDATE=1.
func TestTheRequestOfEachTask(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range evalCases(t) {
		if seen[c.Task] {
			continue
		}
		seen[c.Task] = true
		_, question := c.question(t, Profile{Model: "some-model"})
		for _, kind := range Kinds {
			golden(t, c.Task+"."+string(kind.Kind)+".golden.json", bodyFor(t, kind.Kind, question))
		}
	}
}

// bodyFor is the request a protocol sends for a question, laid out to be read.
func bodyFor(t *testing.T, kind Kind, question Completion) string {
	t.Helper()
	sender := &fakeSender{}
	_, _ = newClient(Provider{Kind: kind, BaseURL: "https://a.example"}, Key{}, sender).Complete(t.Context(), question)
	var body any
	if err := json.Unmarshal(sender.sent[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	laid, _ := json.MarshalIndent(body, "", "  ")
	return string(laid) + "\n"
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	if os.Getenv("RUBREL_GOLDEN_UPDATE") == "1" {
		if err := os.WriteFile(filepath.Join("testdata", name), []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := fs.ReadFile(os.DirFS("testdata"), name); err != nil || string(want) != got {
		t.Errorf("%s changed: read the difference, then run with RUBREL_GOLDEN_UPDATE=1 (%v)", name, err)
	}
}
