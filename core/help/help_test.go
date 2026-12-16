package help

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/permission"
)

// F-AIDE-01: a key has a kind and a name; the builders write them the way the grammar reads them.
func TestKeys(t *testing.T) {
	for key, want := range map[string]bool{
		ScreenKey("entries"):                  true,
		CollectionKey("articles"):             true,
		FieldKey("articles", "seo.title"):     true,
		ActionKey("entries:articles.publish"): true,
		TourKey("first-article"):              true,
		"page.about":                          false,
		"screen.":                             false,
		"screen":                              false,
		"field.articles title":                false,
		"screen." + strings.Repeat("a", 201):  false,
		"screen./etc":                         false,
	} {
		if got := ValidKey(key); got != want {
			t.Errorf("ValidKey(%q) = %v", key, got)
		}
	}
	if KindOf(FieldKey("a", "b")) != KindField || KindOf(TourKey("x")) != KindTour {
		t.Error("KindOf")
	}
}

func TestLocales(t *testing.T) {
	for in, want := range map[string]string{"en": "en", " FR_ca ": "fr-ca", "pt-BR": "pt-br"} {
		if got, err := NormalizeLocale(in); err != nil || got != want {
			t.Errorf("NormalizeLocale(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "english", "e", "en--us", "../en"} {
		if _, err := NormalizeLocale(bad); !errors.Is(err, permission.ErrInvalid) {
			t.Errorf("NormalizeLocale(%q) = %v", bad, err)
		}
	}
	if got := Chain("zh-hans-cn"); !slices.Equal(got, []string{"zh-hans-cn", "zh-hans", "zh"}) {
		t.Errorf("Chain = %v", got)
	}
}

// F-AIDE-02: help is plain text with limits; what the admin could not show well is refused in words.
func TestAnEntryIsChecked(t *testing.T) {
	good := Entry{Hint: " Short. ", Panel: "One.\r\n\r\nTwo.", Steps: []Step{{Target: "entry.title", Title: "Title", Body: "Text."}}}
	got, err := good.Check()
	if err != nil || got.Hint != "Short." || got.Panel != "One.\n\nTwo." {
		t.Fatalf("Check() = %+v, %v", got, err)
	}
	steps := func(n int) []Step { return slices.Repeat([]Step{{Title: "T", Body: "B"}}, n) }
	for name, e := range map[string]Entry{
		"long hint":     {Hint: strings.Repeat("a", MaxHint+1)},
		"long tooltip":  {Tooltip: strings.Repeat("a", MaxTooltip+1)},
		"long panel":    {Panel: strings.Repeat("a", MaxPanel+1)},
		"newline hint":  {Hint: "a\nb"},
		"control":       {Tooltip: "a\x00b"},
		"markup":        {Panel: "<script>alert(1)</script>"},
		"many steps":    {Steps: steps(MaxSteps + 1)},
		"bad target":    {Steps: []Step{{Target: "Entry Title", Title: "T", Body: "B"}}},
		"no step title": {Steps: []Step{{Body: "B"}}},
		"no step text":  {Steps: []Step{{Title: "T"}}},
		"long title":    {Steps: []Step{{Title: strings.Repeat("a", MaxTitle+1), Body: "B"}}},
		"long text":     {Steps: []Step{{Title: "T", Body: strings.Repeat("a", MaxBody+1)}}},
	} {
		if _, err := e.Check(); !errors.Is(err, permission.ErrInvalid) {
			t.Errorf("%s: Check() = %v", name, err)
		}
	}
	if _, err := (Entry{Panel: "a\nb"}).Check(); err != nil {
		t.Errorf("a panel has paragraphs: %v", err)
	}
}

func TestEntriesLayer(t *testing.T) {
	shipped := Entry{Hint: "h", Tooltip: "t", Panel: "p", Steps: []Step{{Title: "a", Body: "b"}}}
	if got := shipped.Over(Entry{}); got.Hint != "h" || got.Tooltip != "t" || got.Panel != "p" || len(got.Steps) != 1 {
		t.Errorf("an empty override changed %+v", got)
	}
	got := shipped.Over(Entry{Hint: "H", Tooltip: "T", Panel: "P", Steps: []Step{{Title: "c", Body: "d"}, {Title: "e", Body: "f"}}})
	if got.Hint != "H" || got.Tooltip != "T" || got.Panel != "P" || len(got.Steps) != 2 {
		t.Errorf("Over() = %+v", got)
	}
	if !(Entry{}).Empty() || shipped.Empty() {
		t.Error("Empty")
	}
	if got := shipped.Levels(); !slices.Equal(got, []string{"hint", "tooltip", "panel", "steps"}) {
		t.Errorf("Levels() = %v", got)
	}
}
