package styles

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Stored style values follow one grammar in every layer (ADR 0042); testdata/styles/values.json is
// the shared corpus for the Go and TypeScript implementations.

type valueCorpus struct {
	Valid []struct {
		In        string `json:"in"`
		Kind      string `json:"kind"`
		Canonical string `json:"canonical"`
	} `json:"valid"`
	Invalid []string `json:"invalid"`
}

func readCorpus(t testing.TB) valueCorpus {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/styles/values.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus valueCorpus
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	return corpus
}

var kindNames = map[Kind]string{Token: "token", Length: "length", Color: "color"}

func TestParseValueFollowsTheSharedCorpus(t *testing.T) {
	corpus := readCorpus(t)
	for _, c := range corpus.Valid {
		v, err := ParseValue(c.In)
		if err != nil {
			t.Errorf("%q: %v", c.In, err)
			continue
		}
		if kindNames[v.Kind] != c.Kind || v.String() != c.Canonical {
			t.Errorf("%q: got %s %q, want %s %q", c.In, kindNames[v.Kind], v.String(), c.Kind, c.Canonical)
		}
	}
	for _, in := range corpus.Invalid {
		if v, err := ParseValue(in); err == nil {
			t.Errorf("%q was accepted as %v", in, v)
		}
	}
}

func TestValueCSSWritesOnlyCustomValues(t *testing.T) {
	for in, want := range map[string]string{"space-4": "", "24rem": "24rem", "#ABC": "#abc", "-0": "0"} {
		v, err := ParseValue(in)
		if err != nil {
			t.Fatal(err)
		}
		if got := v.CSS(); got != want {
			t.Errorf("%q: CSS() = %q, want %q", in, got, want)
		}
		if v.IsCustom() != (want != "") {
			t.Errorf("%q: IsCustom() = %v", in, v.IsCustom())
		}
	}
	if (Value{}).String() != "" {
		t.Error("the zero value has no stored form")
	}
}

func TestPixelsConvertsAbsoluteLengthsOnly(t *testing.T) {
	cases := map[string]struct {
		px float64
		ok bool
	}{"16px": {16, true}, "2rem": {32, true}, "1.5em": {24, true}, "0": {0, true}, "50%": {0, false}, "10vh": {0, false}, "ink": {0, false}}
	for in, want := range cases {
		v, _ := ParseValue(in)
		px, ok := v.Pixels()
		if px != want.px || ok != want.ok {
			t.Errorf("%q: Pixels() = %v, %v; want %v, %v", in, px, ok, want.px, want.ok)
		}
	}
}

// The schemas repeat the grammar as patterns; they must say exactly what the Go constants say.
func TestSchemasRepeatTheGoGrammar(t *testing.T) {
	var block struct {
		Defs map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(BlockStyleSchema(), &block); err != nil {
		t.Fatal(err)
	}
	inner := func(p string) string { return strings.TrimSuffix(strings.TrimPrefix(p, "^"), "$") }
	want := "^(?:" + inner(NamePattern) + "|" + inner(LengthPattern) + "|" + inner(ColorPattern) + ")$"
	if got := block.Defs["single"].Pattern; got != want {
		t.Errorf("block-style single value pattern\n got %s\nwant %s", got, want)
	}
	var theme struct {
		Defs map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(ThemeStylesSchema(), &theme); err != nil {
		t.Fatal(err)
	}
	if got := theme.Defs["name"].Pattern; got != NamePattern {
		t.Errorf("theme-styles name pattern %s, want %s", got, NamePattern)
	}
}

// FuzzParseValue: whatever is accepted can never close a rule, open a string, a comment or a
// function, and writes back to a form that parses to the same value.
func FuzzParseValue(f *testing.F) {
	corpus := readCorpus(f)
	for _, c := range corpus.Valid {
		f.Add(c.In)
	}
	for _, in := range corpus.Invalid {
		f.Add(in)
	}
	f.Fuzz(func(t *testing.T, in string) {
		v, err := ParseValue(in)
		if err != nil {
			return
		}
		out := v.String()
		if strings.ContainsAny(out, ";{}()<>\"'\\/*: \t\n,!@") {
			t.Fatalf("%q writes unsafe CSS %q", in, out)
		}
		again, err := ParseValue(out)
		if err != nil || again != v {
			t.Fatalf("%q: canonical form %q parses to %v, %v", in, out, again, err)
		}
	})
}

// BenchmarkParseValue is compared with the base branch by `make bench-check`.
func BenchmarkParseValue(b *testing.B) {
	corpus := readCorpus(b)
	for b.Loop() {
		for _, c := range corpus.Valid {
			if _, err := ParseValue(c.In); err != nil {
				b.Fatal(err)
			}
		}
	}
}
