package styles

import (
	"encoding/json"
	"errors"
	"testing"
	"testing/fstest"
)

// Edge cases of the theme style file readers (ADR 0043).

func TestScaleKeepsOrderAndTitlesThroughJSON(t *testing.T) {
	var s Scale
	if err := json.Unmarshal([]byte(`{"b": "2rem", "a": {"value": "1rem", "title": "Small"}}`), &s); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(s)
	if err != nil || string(out) != `{"b":"2rem","a":{"value":"1rem","title":"Small"}}` {
		t.Errorf("round trip %s, %v", out, err)
	}
	if !s.Has("a") || s.Has("c") {
		t.Error("Has")
	}
	for _, bad := range []string{`{"x": 3}`, `{"x": {"value": 3}}`, `{"x": `, `{3: "1rem"}`, `[`} {
		var s Scale
		if err := s.UnmarshalJSON([]byte(bad)); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestReadBlocksReportsUnreadableFiles(t *testing.T) {
	if err := ReadBlocks(fstest.MapFS{}, "[", map[string]Supports{}); err == nil {
		t.Error("a malformed directory pattern is an error")
	}
	dir := fstest.MapFS{"blocks/x.schema.json/inner": {Data: []byte("{}")}}
	if err := ReadBlocks(dir, "blocks", map[string]Supports{}); err == nil {
		t.Error("an unreadable schema file is an error")
	}
	bad := fstest.MapFS{"blocks/x.schema.json": {Data: []byte(`{"x-rubrel": {"name": "x", "supports": {"glow": true}}}`)}}
	if err := ReadBlocks(bad, "blocks", map[string]Supports{}); err == nil {
		t.Error("an unknown feature is an error")
	}
}

func TestSchemaProblemsKeepsOtherErrors(t *testing.T) {
	problems := schemaProblems("/blocks/x", errors.New("boom"))
	if len(problems) != 1 || problems[0].Path != "/blocks/x" || problems[0].Message != "boom" {
		t.Errorf("got %v", problems)
	}
}

func TestLengthExpressionEdges(t *testing.T) {
	for _, ok := range []string{"1rem", "calc(100% - 2rem)", "min(1rem, 2vw)", ".5rem"} {
		if err := checkLength(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", " ", ")(", "calc(1rem", "1rem)", "url(x)", "1rem */"} {
		if checkLength(bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if checkLineHeight("1.5") != nil || checkLineHeight("x") == nil {
		t.Error("line heights")
	}
	if checkShadow("0 1px 2px 3px 4px") == nil || checkShadow("inset 0 1px #000") != nil {
		t.Error("shadows take two to four lengths")
	}
}

func TestNarrowRefusesMalformedSettings(t *testing.T) {
	s := Supports{"shadow": true}
	if _, err := s.Narrow(json.RawMessage(`{"shadow": 3}`)); err == nil {
		t.Error("a malformed setting is refused")
	}
	narrowed, err := s.Narrow(nil)
	if err != nil || !narrowed.Has("shadow") {
		t.Errorf("no narrowing keeps everything: %v, %v", narrowed, err)
	}
}

func TestStyleReadRefusesAGroupThatIsNotAnObject(t *testing.T) {
	var s Style
	if err := json.Unmarshal([]byte(`{"spacing": {"padding": "space-4"}}`), &s); err == nil {
		t.Error("padding is per side")
	}
}
