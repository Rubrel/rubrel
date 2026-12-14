package templengine

import (
	"bytes"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/render"
)

// Spec: F-MED-03, ADR-0049: what the media blocks print. The goldens compare this engine with React.
func TestMediaBlocks(t *testing.T) {
	photo := &render.Media{Image: true, Src: "/media/i", Srcset: "/media/i 640w", Sizes: "100vw", Width: 640, Height: 480,
		Alt: "From the file", Sources: []render.MediaFormat{{Type: "image/avif", Srcset: "/media/i.avif 640w"}}}
	doc := &Node{Type: "doc", Content: []*Node{
		{Type: "gallery", Content: []*Node{
			{Type: "image", Media: photo, Attrs: map[string]any{"alt": "Mine", "caption": "C <1>"}},
			{Type: "image", Media: photo, Attrs: map[string]any{"alt": "Mine", "decorative": true}},
			{Type: "image", Media: &render.Media{Image: true, Src: "/media/j", Alt: "From the file"}},
			{Type: "image"},
		}},
		{Type: "file", Media: &render.Media{Src: "/media/f", Filename: "r.pdf", Detail: "PDF, 1 KB"}},
		{Type: "file", Media: &render.Media{Src: "/media/f", Filename: "r.pdf"}, Attrs: map[string]any{"label": "Report"}},
		{Type: "file"},
	}}
	engine, err := New(Theme{Name: "t", Version: "1"})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := engine.walker.Blocks(doc).Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{`rubrel-block-gallery`, `<source type="image/avif"`, `alt="Mine"`, `alt=""`,
		`alt="From the file"`, `width="640" height="480"`, `<figcaption>C &lt;1&gt;</figcaption>`,
		`<a href="/media/f" download>r.pdf</a> <span>PDF, 1 KB</span>`, `>Report</a>`} {
		if !strings.Contains(strings.ReplaceAll(html, "</a><span>", "</a> <span>"), want) {
			t.Errorf("missing %s in %s", want, html)
		}
	}
	if strings.Count(html, "<img") != 3 || strings.Count(html, "<a ") != 2 {
		t.Errorf("a block without a file prints nothing: %s", html)
	}
}

// A theme may render them as any other block instead, from the generated props.
func TestMediaBlocksAsGenericElements(t *testing.T) {
	engine, err := New(Theme{Name: "t", Version: "1", Blocks: []Block{ImageBlock, FileBlock, GalleryBlock}})
	if err != nil {
		t.Fatal(err)
	}
	doc := &Node{Type: "doc", Content: []*Node{{Type: "image"}, {Type: "file"}, {Type: "gallery"}}}
	var out bytes.Buffer
	if err := engine.walker.Blocks(doc).Render(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-ratio="original"`, `data-block="file"`, `data-block="gallery"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
}
