package styles

import (
	"encoding/json"
	"fmt"
	"testing"
)

// Spec: ADR-0042 (docs/specs/Block-styles.md sections 1 and 6): the editor's own nodes declare
// their supports like any block, and the write guard holds them to it.

func TestWriteGuardOnTextBlocks(t *testing.T) {
	c, err := parseWith(t, `"custom": {"spacing": true}, "responsive": ["spacing"]`)
	if err != nil {
		t.Fatalf("theme: %v", err)
	}
	const colour = `"color":{"text":"ink","background":"ink","link":"ink"}`
	const spacing = `"spacing":{"padding":{"left":{"base":"space-4","md":"space-8"}},"margin":{"top":"space-4"}}`
	cases := []struct {
		name, block, attrs string
		manage             bool
		invalid, deny      int
	}{
		{"paragraph presets", "paragraph", `{"id":"a","style":{` + colour + `,` + spacing + `}}`, false, 0, 0},
		{"heading presets and anchor", "heading", `{"id":"a","level":6,"anchor":"intro","style":{` + colour + `}}`, false, 0, 0},
		{"a paragraph takes no font family", "paragraph", `{"id":"a","style":{"typography":{"fontFamily":"display"}}}`, true, 1, 0},
		{"a paragraph takes no anchor", "paragraph", `{"id":"a","anchor":"intro"}`, true, 1, 0},
		{"no side margin", "heading", `{"id":"a","style":{"spacing":{"margin":{"left":"space-4"}}}}`, true, 1, 0},
		{"custom padding needs the permission", "paragraph", `{"id":"a","style":{"spacing":{"padding":{"top":"2rem"}}}}`, false, 0, 1},
		{"classes need the permission", "heading", `{"id":"a","className":"lead"}`, false, 0, 1},
		{"list presets and border", "bulletList", `{"id":"a","style":{` + colour + `,"border":{"style":"solid"}}}`, false, 0, 0},
		{"quote presets and block style", "blockquote", `{"id":"a","variant":"tinted","style":{` + spacing + `}}`, false, 0, 0},
		{"a list takes no anchor", "orderedList", `{"id":"a","anchor":"steps"}`, true, 1, 0},
		{"a quote takes no font family", "blockquote", `{"id":"a","style":{"typography":{"fontFamily":"display"}}}`, true, 1, 0},
		{"a list's classes need the permission", "bulletList", `{"id":"a","className":"lead"}`, false, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := json.RawMessage(fmt.Sprintf(`{"type":"doc","content":[{"type":%q,"attrs":%s}]}`, tc.block, tc.attrs))
			got := c.CheckWrite(nil, doc, tc.manage)
			if len(got.Invalid) != tc.invalid || len(got.Forbidden) != tc.deny {
				t.Errorf("invalid %v, forbidden %v; want %d and %d", got.Invalid, got.Forbidden, tc.invalid, tc.deny)
			}
		})
	}
}
