package golden

import (
	"bytes"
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
	seen := map[string]bool{}
	for _, c := range cases {
		if seen[c.Name] {
			return nil, fmt.Errorf("duplicate corpus case %q", c.Name)
		}
		seen[c.Name] = true
	}
	return cases, nil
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
