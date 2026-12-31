package golden

import (
	"bytes"
	gocontext "context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/rubrel/rubrel/core/render"
)

// Paths, relative to the repository root.
const (
	CorpusPath   = "testdata/render/corpus.json"
	MarkdownPath = "testdata/markdown/corpus.json"
	GoldenDir    = "testdata/render/golden"
)

// Case is one view of the corpus: every engine renders it and the results are compared.
type Case struct {
	Name string      `json:"name"`
	View render.View `json:"view"`
}

// Load reads the corpus: the views of testdata/render/corpus.json, then one entry view for each
// document of the Markdown corpus (the two outputs share their documents, so a block added to one is
// tested by the other). Case names are unique.
func Load(repo fs.FS) ([]Case, error) {
	var file struct {
		Cases []Case `json:"cases"`
	}
	if err := readJSON(repo, CorpusPath, &file, true); err != nil {
		return nil, err
	}
	var markdown struct {
		Cases []struct {
			Name string          `json:"name"`
			Doc  json.RawMessage `json:"doc"`
		} `json:"cases"`
	}
	if err := readJSON(repo, MarkdownPath, &markdown, false); err != nil {
		return nil, err
	}
	cases := file.Cases
	for _, c := range markdown.Cases {
		fields, err := json.Marshal(map[string]any{"title": c.Name, "body": json.RawMessage(c.Doc)})
		if err != nil {
			return nil, err
		}
		v := file.Cases[0].View // the home case: a view with its theme, locale and site set
		v.Template = "entry"
		v.Entry = &render.EntryView{
			ID: "00000000-0000-0000-0000-000000000001", Collection: "pages", Slug: "case", Locale: "en",
			Status: "published", SchemaVersion: 1, URL: "/case", Fields: fields,
		}
		cases = append(cases, Case{Name: "markdown corpus: " + c.Name, View: v})
	}
	if err := resolveStyles(repo, cases); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if seen[c.Name] {
			return nil, fmt.Errorf("duplicate corpus case %q", c.Name)
		}
		seen[c.Name] = true
	}
	return cases, nil
}

// resolveStyles gives the views of the corpus what the view builder gives a page: the classes and ids of
// its blocks and the page's custom rules, resolved by the same code (ADR 0042). The corpus holds stored
// documents, so a class written by hand in it would test nothing.
func resolveStyles(repo fs.FS, cases []Case) error {
	theme, err := fs.Sub(repo, "themes/demo")
	if err != nil {
		return err
	}
	manifest, err := render.LoadManifest(theme, "theme.json")
	if err != nil {
		return err
	}
	theStyles, err := render.LoadStyles(theme, manifest)
	if err != nil {
		return err
	}
	for i := range cases {
		v := &cases[i].View
		v.Styles = &render.StylesView{Stylesheet: theStyles.Sheet.URL()}
		if v.Entry == nil {
			continue
		}
		fields, custom, err := theStyles.Resolve(v.Entry.Fields)
		if err != nil {
			return fmt.Errorf("%s: %w", cases[i].Name, err)
		}
		if fields, _, err = render.ResolveMedia(gocontext.Background(), corpusMedia{}, v.Locale, fields); err != nil {
			return fmt.Errorf("%s: %w", cases[i].Name, err)
		}
		if fields, _, _, err = render.ResolveEmbeds(gocontext.Background(), corpusEmbeds{}, corpusMedia{}, fields); err != nil {
			return fmt.Errorf("%s: %w", cases[i].Name, err)
		}
		v.Entry.Fields, v.Styles.Custom = fields, custom
	}
	return nil
}

// corpusEmbeds has one provider turned on, and knows another site only as a link.
type corpusEmbeds struct{}

func (corpusEmbeds) Embeds(gocontext.Context) (func(string) (render.Embed, bool), error) {
	return func(address string) (render.Embed, bool) {
		switch address {
		case "https://video.example/1":
			return render.Embed{Page: address, Player: "https://player.video.example/1?autoplay=1&dnt=1", Provider: "Video <Example>", Origin: "https://player.video.example"}, true
		case "https://other.example/":
			return render.Embed{Page: address, Provider: "other.example"}, true
		}
		return render.Embed{}, false
	}, nil
}

// corpusMedia is the media library of the corpus: one photograph with other formats, one
// document, one video, one recording and one captions file.
type corpusMedia struct{}

func (corpusMedia) Media(_ gocontext.Context, id, ratio string) (render.Media, bool, error) {
	switch id {
	case "11111111-1111-1111-1111-111111111111":
		src := "/media/" + id + "/1280-" + ratio
		return render.Media{
			Image: true, Src: src, Srcset: src + " 640w, " + src + "&w=1280 1280w", Sizes: "100vw",
			Width: 1280, Height: 720, Alt: `The file's "own" text`,
			Sources: []render.MediaFormat{{Type: "image/avif", Srcset: src + ".avif 1280w"}},
		}, true, nil
	case "22222222-2222-2222-2222-222222222222":
		return render.Media{Type: "application/pdf", Src: "/media/" + id + "/file/r.pdf", Filename: "r<1>.pdf", Detail: "PDF, 1.2 MB"}, true, nil
	case "44444444-4444-4444-4444-444444444444":
		return render.Media{Type: "video/mp4", Src: "/media/" + id + "/file/v.mp4", Filename: "v<1>.mp4", Detail: "MP4, 9 MB"}, true, nil
	case "55555555-5555-5555-5555-555555555555":
		return render.Media{Type: "audio/mpeg", Src: "/media/" + id + "/file/a.mp3", Filename: "a.mp3", Detail: "MPEG, 3 MB"}, true, nil
	case "66666666-6666-6666-6666-666666666666":
		return render.Media{Type: "text/vtt", Src: "/media/" + id + "/file/c.vtt", Filename: "c.vtt", Detail: "VTT, 2 KB"}, true, nil
	}
	return render.Media{}, false, nil
}

// readJSON reads a file; strict refuses fields the types do not know (the corpus is ours, the Markdown
// corpus has expectations this package does not use).
func readJSON(repo fs.FS, name string, v any, strict bool) error {
	raw, err := fs.ReadFile(repo, name)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

var unsafeName = regexp.MustCompile(`[^a-z0-9]+`)

// File is the golden's path for a case, relative to the repository root.
func File(name string) string {
	slug := strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(name), "-"), "-")
	return path.Join(GoldenDir, slug+".txt")
}

// Canonical is what a golden holds and what engines are compared on: the status, the head and the
// normalized body of a page.
func Canonical(p render.Page) (string, error) {
	body, err := Normalize(p.Body)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "status: %d\ntitle: %s\n", max(p.Status, 200), p.Head.Title)
	for _, m := range p.Head.Meta {
		fmt.Fprintf(&b, "meta: %s=%s\n", m.Name, m.Content)
	}
	b.WriteString("---\n" + body)
	return b.String(), nil
}
