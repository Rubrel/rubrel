package styles

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Spec: ADR-0042 (milestone 11), docs/specs/Block-styles.md section 5 ("Headless").
func TestResolveDataListsTheStyledBlocksOfAnEntry(t *testing.T) {
	c := loadDemo(t)
	data := json.RawMessage(`{"title": "T", "intro": {"type": "other"}, "body": {"type": "doc", "content": [
		{"type": "paragraph", "content": [{"type": "text", "text": "plain"}]},
		{"type": "section", "attrs": {"id": "b7", "anchor": "offer", "style": {"spacing": {"padding": {"top": {"base": "space-4", "md": "space-8"}}}}},
		 "content": [{"type": "group", "attrs": {"anchor": "offer", "style": {"dimensions": {"minHeight": "24rem"}}}}, "junk"]},
		{"type": "hero", "attrs": {"variant": "ink"}}]}, "a/b": {"type": "doc", "content": [{"type": "group", "attrs": {"className": "x"}}]}}`)
	got := c.ResolveData(data)
	if len(got.Blocks) != 4 {
		t.Fatalf("%+v", got.Blocks)
	}
	section := got.Blocks[0]
	if section.Path != "/body/content/1" || section.Block != "section" || section.BlockID != "b7" || section.HTMLID != "offer" ||
		!reflect.DeepEqual(section.Classes, []string{"rubrel-block-section", "rubrel-padding-top-space-4", "rubrel-md-padding-top-space-8"}) ||
		section.Values["padding-block-start"]["md"] != "3rem" {
		t.Errorf("%+v", section)
	}
	group := got.Blocks[1]
	if group.Path != "/body/content/1/content/0" || group.HTMLID != "" || group.Values["min-block-size"]["base"] != "24rem" {
		t.Errorf("a repeated anchor is dropped: %+v", group)
	}
	if hero := got.Blocks[2]; hero.Path != "/body/content/2" || !reflect.DeepEqual(hero.Classes, []string{"rubrel-block-hero", "rubrel-style-ink"}) {
		t.Errorf("%+v", hero)
	}
	if last := got.Blocks[3]; last.Path != "/a~1b/content/0" {
		t.Errorf("a field name is escaped in the pointer: %s", last.Path)
	}
	if strings.Count(got.CSS, "min-block-size:24rem") != 1 || !strings.HasPrefix(got.CSS, "@layer rubrel.custom{") {
		t.Errorf("the custom rules: %s", got.CSS)
	}
}

func TestResolveDataIgnoresWhatIsNotADocument(t *testing.T) {
	c := loadDemo(t)
	for _, raw := range []string{``, `  `, `[]`, `3`, `{"a": }`, `{"a": 1, "b": {"type": "doc"}, "c": "doc"}`, `{"a": {"type": "doc", "content": 3}}`} {
		if got := c.ResolveData(json.RawMessage(raw)); len(got.Blocks) != 0 || got.CSS != "" {
			t.Errorf("%q: %+v", raw, got)
		}
	}
	deep := `{"type": "group", "attrs": {"className": "x"}}`
	for range maxDataDepth + 2 {
		deep = `{"type": "group", "content": [` + deep + `]}`
	}
	if got := c.ResolveData(json.RawMessage(`{"a": {"type": "doc", "content": [` + deep + `]}}`)); len(got.Blocks) != 0 {
		t.Errorf("a document deeper than the engines read is not resolved: %d blocks", len(got.Blocks))
	}
}
