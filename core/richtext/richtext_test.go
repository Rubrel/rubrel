package richtext_test

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/rubrel/rubrel/core/richtext"
)

// Spec: ADR-0040, ADR-0022. The corpus is shared with admin/src/theme/rich.test.ts.
type corpus struct {
	Cases []struct {
		Name       string `json:"name"`
		Value      any    `json:"value"`
		Plain      string `json:"plain"`
		Markdown   string `json:"markdown"`
		Normalized any    `json:"normalized"`
	} `json:"cases"`
	URLs [][2]any `json:"urls"`
}

func load(t testing.TB) corpus {
	t.Helper()
	raw, err := os.ReadFile("testdata/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var c corpus
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// decoded gives a value the shape encoding/json would give it back.
func decoded(t testing.TB, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCorpus(t *testing.T) {
	for _, c := range load(t).Cases {
		t.Run(c.Name, func(t *testing.T) {
			nodes := richtext.Read(c.Value)
			if nodes == nil {
				nodes = []richtext.Node{}
			}
			if got := decoded(t, nodes); !reflect.DeepEqual(got, c.Normalized) {
				t.Errorf("Read() = %v, want %v", got, c.Normalized)
			}
			if got := richtext.PlainText(c.Value); got != c.Plain {
				t.Errorf("PlainText() = %q, want %q", got, c.Plain)
			}
			if got := richtext.Markdown(c.Value); got != c.Markdown {
				t.Errorf("Markdown() = %q, want %q", got, c.Markdown)
			}
		})
	}
}

func TestSafeURL(t *testing.T) {
	for _, c := range load(t).URLs {
		url, want := c[0].(string), c[1].(bool)
		if _, got := richtext.SafeURL(url); got != want {
			t.Errorf("SafeURL(%q) = %v, want %v", url, got, want)
		}
	}
}

func onlySafeLinks(t *testing.T, nodes []richtext.Node) {
	t.Helper()
	for _, node := range nodes {
		for _, mark := range node.Marks {
			if mark.Attrs == nil {
				continue
			}
			if _, ok := richtext.SafeURL(mark.Attrs.Href); !ok {
				t.Fatalf("unsafe link kept: %q", mark.Attrs.Href)
			}
		}
	}
}

// Whatever comes in, reading it is stable and keeps only safe links.
func FuzzRead(f *testing.F) {
	for _, c := range load(f).Cases {
		raw, err := json.Marshal(c.Value)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		var value any
		if json.Unmarshal(raw, &value) != nil {
			return
		}
		nodes := richtext.Read(value)
		onlySafeLinks(t, nodes)
		if again := richtext.Read(decoded(t, nodes)); !reflect.DeepEqual(again, nodes) {
			t.Fatalf("Read is not stable: %v then %v", nodes, again)
		}
		richtext.Markdown(value)
	})
}

func FuzzSafeURL(f *testing.F) {
	for _, c := range load(f).URLs {
		f.Add(c[0].(string))
	}
	f.Fuzz(func(t *testing.T, value string) {
		url, ok := richtext.SafeURL(value)
		if !ok {
			return
		}
		if again, still := richtext.SafeURL(url); !still || again != url {
			t.Fatalf("SafeURL(%q) is not stable", value)
		}
	})
}

// BenchmarkRead is compared with the base branch by `make bench-check`.
func BenchmarkRead(b *testing.B) {
	var values []any
	for _, c := range load(b).Cases {
		values = append(values, c.Value)
	}
	for b.Loop() {
		for _, v := range values {
			richtext.Read(v)
		}
	}
}
