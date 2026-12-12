package styles

import (
	"encoding/json"
	"strings"
	"testing"
)

// Spec: ADR-0042 (docs/specs/Block-styles.md sections 4 and 6): the write guard.

func guardConfig(t *testing.T) *Config {
	t.Helper()
	c, err := parseWith(t, `"custom": {"spacing": true, "maxLength": "10rem"}`)
	if err != nil {
		t.Fatalf("theme: %v", err)
	}
	return c
}

func doc(attrs string) json.RawMessage {
	return json.RawMessage(`{"type":"doc","content":[{"type":"group","attrs":` + attrs + `}]}`)
}

func TestWriteGuard(t *testing.T) {
	c := guardConfig(t)
	cases := []struct {
		name          string
		old, new      string
		manage        bool
		invalid, deny int
	}{
		{"a preset needs no permission", `{}`, `{"id":"a","style":{"spacing":{"padding":{"top":"space-4"}}}}`, false, 0, 0},
		{"a custom value needs the permission", `{}`, `{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}}}`, false, 0, 1},
		{"a manager may add it", `{}`, `{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}}}`, true, 0, 0},
		{"an unchanged custom value is tolerated", `{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}}}`, `{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}}}`, false, 0, 0},
		{"a changed custom value is not", `{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}}}`, `{"id":"a","style":{"spacing":{"padding":{"top":"3rem"}}}}`, false, 0, 1},
		{"resetting a custom value is allowed", `{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}}}`, `{"id":"a","style":{}}`, false, 0, 0},
		{"too long for the theme", `{}`, `{"id":"a","style":{"spacing":{"padding":{"top":"30rem"}}}}`, true, 1, 0},
		{"unknown token", `{}`, `{"id":"a","style":{"spacing":{"padding":{"top":"space-9"}}}}`, true, 1, 0},
		{"unsupported feature", `{}`, `{"id":"a","style":{"typography":{"fontSize":"large"}}}`, true, 1, 0},
		{"classes need the permission", `{}`, `{"id":"a","className":"promo cta"}`, false, 0, 1},
		{"a manager may add classes", `{}`, `{"id":"a","className":"promo cta"}`, true, 0, 0},
		{"reserved class prefix", `{}`, `{"id":"a","className":"rubrel-x"}`, true, 1, 0},
		{"too many classes", `{}`, `{"id":"a","className":"a b c d e"}`, true, 1, 0},
		{"a good anchor", `{}`, `{"id":"a","anchor":"intro"}`, false, 0, 0},
		{"a bad anchor", `{}`, `{"id":"a","anchor":"Intro!"}`, false, 1, 0},
		{"a bad variant name", `{}`, `{"id":"a","variant":"A B"}`, false, 1, 0},
		{"a block without id has no previous value", `{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}}}`, `{"style":{"spacing":{"padding":{"top":"2rem"}}}}`, false, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := c.CheckWrite(doc(tc.old), doc(tc.new), tc.manage)
			if len(got.Invalid) != tc.invalid || len(got.Forbidden) != tc.deny {
				t.Errorf("invalid %v, forbidden %v; want %d and %d", got.Invalid, got.Forbidden, tc.invalid, tc.deny)
			}
		})
	}
}

func TestWriteGuardAnchorsAreUnique(t *testing.T) {
	c := guardConfig(t)
	two := json.RawMessage(`{"type":"doc","content":[{"type":"group","attrs":{"id":"a","anchor":"intro"}},{"type":"group","attrs":{"id":"b","anchor":"intro"}}]}`)
	got := c.CheckWrite(nil, two, false)
	if len(got.Invalid) != 1 || !strings.Contains(got.Invalid[0].Message, "more than one") {
		t.Fatalf("got %+v, want one duplicate anchor", got)
	}
	// Duplicates already stored do not lock the editing of other things.
	if again := c.CheckWrite(two, two, false); !again.None() {
		t.Errorf("unchanged duplicates should pass, got %+v", again)
	}
}

func TestWriteGuardIgnoresWhatItCannotRead(t *testing.T) {
	c := guardConfig(t)
	for _, raw := range []string{``, `null`, `[]`, `"text"`, `{"type":1}`, `{"type":"group","attrs":[]}`, `{`} {
		if got := c.CheckWrite(nil, json.RawMessage(raw), false); !got.None() {
			t.Errorf("%q: %+v", raw, got)
		}
	}
	deep := strings.Repeat(`{"a":`, maxDocumentDepth+50) + `1` + strings.Repeat(`}`, maxDocumentDepth+50)
	_ = c.CheckWrite(nil, json.RawMessage(deep), false)
}

func FuzzCheckWrite(f *testing.F) {
	f.Add(`{}`, `{"type":"group","attrs":{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}},"className":"x","anchor":"y"}}`, false)
	f.Add(`{"type":"group","attrs":{"id":"a"}}`, `[{"type":"group","attrs":{"id":"a","style":{"x":1}}}]`, true)
	c := guardConfigForFuzz()
	f.Fuzz(func(t *testing.T, old, doc string, manage bool) {
		got := c.CheckWrite(json.RawMessage(old), json.RawMessage(doc), manage)
		if manage && len(got.Forbidden) > 0 {
			t.Fatalf("a manager was refused: %+v", got.Forbidden)
		}
	})
}

func guardConfigForFuzz() *Config {
	theme := minimal + `, "custom": {"spacing": true}}`
	c, err := Parse("styles.json", []byte(theme), map[string]Supports{
		"group": {"spacing.padding.top": true, "className": true, "anchor": true},
	})
	if err != nil {
		panic(err)
	}
	return c
}
