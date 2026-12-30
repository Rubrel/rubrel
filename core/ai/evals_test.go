package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	Checks  []struct {
		Field string   `json:"field"`
		Max   int      `json:"max"`
		Has   []string `json:"has"`
		Lacks []string `json:"lacks"`
	} `json:"checks"`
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
	if err := task.Check(answer.JSON); err != nil {
		return err
	}
	var fields map[string]string
	if err := json.Unmarshal(answer.JSON, &fields); err != nil {
		return err
	}
	var wrong []error
	for _, check := range c.Checks {
		said := strings.ToLower(fields[check.Field])
		if check.Max > 0 && utf8.RuneCountInString(said) > check.Max {
			wrong = append(wrong, fmt.Errorf("%s is longer than %d characters: %s", check.Field, check.Max, said))
		}
		for _, word := range check.Has {
			if !strings.Contains(said, word) {
				wrong = append(wrong, fmt.Errorf("%s does not say %q: %s", check.Field, word, said))
			}
		}
		for _, word := range check.Lacks {
			if strings.Contains(said, word) {
				wrong = append(wrong, fmt.Errorf("%s says %q: %s", check.Field, word, said))
			}
		}
	}
	return errors.Join(wrong...)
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
			sender := &fakeSender{}
			_, _ = newClient(Provider{Kind: kind.Kind, BaseURL: "https://a.example"}, Key{}, sender).Complete(t.Context(), question)
			var body any
			if err := json.Unmarshal(sender.sent[0].Body, &body); err != nil {
				t.Fatal(err)
			}
			got, _ := json.MarshalIndent(body, "", "  ")
			got = append(got, '\n')
			file := filepath.Join("testdata", c.Task+"."+string(kind.Kind)+".golden.json")
			if os.Getenv("RUBREL_GOLDEN_UPDATE") == "1" {
				if err := os.WriteFile(file, got, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if want, err := os.ReadFile(file); err != nil || string(want) != string(got) {
				t.Errorf("%s changed: read the difference, then run with RUBREL_GOLDEN_UPDATE=1 (%v)", file, err)
			}
		}
	}
}
