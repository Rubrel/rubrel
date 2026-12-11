package debug

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/render"
)

// The debug engine prints the resolved view as escaped HTML (rendering plan, milestone 6).

func TestDebugPrintsTheViewEscaped(t *testing.T) {
	v := render.View{Theme: render.ThemeRef{Name: "demo", Version: "0.1.0"}, Template: "entry", Mode: render.Preview, Locale: "en", Nonce: "abc",
		Entry: &render.EntryView{Collection: "articles", Slug: "hello", Status: "draft", URL: "javascript:alert(1)",
			Fields: json.RawMessage(`{"title": "<script>alert(1)</script>"}`)}}
	page, err := Engine{}.Render(t.Context(), v)
	if err != nil {
		t.Fatal(err)
	}
	body := string(page.Body)
	if page.Head.Title != "hello" || !strings.Contains(body, `<style nonce="abc">`) || !strings.Contains(body, "articles / hello (draft)") {
		t.Errorf("%s", body)
	}
	if strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("entry data is escaped: %s", body)
	}
	if strings.Contains(body, `href="javascript:`) {
		t.Error("unsafe URLs are neutralized")
	}
	if strings.Contains(body, `"nonce": "abc"`) {
		t.Error("the nonce stays out of the printed data")
	}
	home, err := Engine{}.Render(t.Context(), render.View{Template: "home"})
	if err != nil || home.Head.Title != "home" {
		t.Errorf("%+v, %v", home, err)
	}
}

func TestDebugRefusesAViewThatIsNotJSON(t *testing.T) {
	v := render.View{Entry: &render.EntryView{Fields: json.RawMessage(`{`)}}
	if _, err := (Engine{}).Render(t.Context(), v); err == nil {
		t.Error("invalid entry data is an error")
	}
}
