package markdown_test

import (
	"testing"

	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/render/markdown"
)

// Spec: F-IA-02, ADR-0049: agents read a page's images and downloads in its Markdown.
func TestMediaBlocksInMarkdown(t *testing.T) {
	registry, err := blocks.Core()
	if err != nil {
		t.Fatal(err)
	}
	got, err := markdown.Writer{Blocks: registry}.Fields([]byte(`{"body":{"type":"doc","content":[
		{"type":"image","attrs":{"alt":"A [boat]","caption":"Cap"},"media":{"src":"/media/i","alt":"file"}},
		{"type":"image","attrs":{"decorative":true},"media":{"src":"/media/j","alt":"file"}},
		{"type":"image","media":{"src":"javascript:x","alt":"file"}},
		{"type":"file","media":{"src":"/media/f","filename":"r.pdf"}},
		{"type":"file","attrs":{"label":"Report"},"media":{"src":"/media/f","filename":"r.pdf"}},
		{"type":"video","attrs":{"label":"Tour","caption":"Cap"},"media":{"src":"/media/v","filename":"v.mp4"}},
		{"type":"audio","media":{"src":"/media/a","filename":"a.mp3"}},
		{"type":"embed","attrs":{"title":"x"},"embed":{"page":"https://video.example/1","label":"Tour (Example)"}},
		{"type":"image","attrs":{"caption":"No file"}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := "![A \\[boat\\]](/media/i)\n\nCap\n\n![](/media/j)\n\n![file]()\n\n[r.pdf](/media/f)\n\n[Report](/media/f)\n\n[Tour](/media/v)\n\nCap\n\n[a.mp3](/media/a)\n\n[Tour (Example)](https://video.example/1)\n\nNo file"
	if got != want {
		t.Errorf("got %q", got)
	}
}
