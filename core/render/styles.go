package render

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"slices"

	"github.com/rubrel/rubrel/core/styles"
)

// Styles is a theme's block style configuration ready to render with (ADR 0042): the checked
// styles.json, its generated stylesheet, and the version that names both in cache keys.
type Styles struct {
	Config *styles.Config
	Sheet  styles.Stylesheet
	// Version changes whenever the configuration does, even where the stylesheet does not (a custom
	// value switched off, a renamed token): a page cached under another version is never served.
	Version string
}

// NewStyles generates the stylesheet of a checked configuration.
func NewStyles(c *styles.Config) *Styles {
	// The configuration is plain data: it always encodes.
	raw, _ := json.Marshal(c)
	sum := sha256.Sum256(raw)
	return &Styles{Config: c, Sheet: styles.Generate(c), Version: hex.EncodeToString(sum[:6])}
}

// LoadStyles reads the theme's style file named by its manifest and checks it against the block
// schemas of the core and of the theme. A manifest without a style file has no styles: nil, nil. An
// invalid file is an error that names the file and every offending path, so a theme with a mistake
// does not start.
func LoadStyles(themeDir fs.FS, m *Manifest) (*Styles, error) {
	if m.Styles == "" {
		return nil, nil
	}
	supports := map[string]styles.Supports{}
	if err := styles.ReadCoreBlocks(supports); err != nil {
		return nil, err
	}
	if m.Blocks != "" {
		if err := styles.ReadBlocks(themeDir, path.Clean(m.Blocks), supports); err != nil {
			return nil, fmt.Errorf("theme %s: %w", m.Name, err)
		}
	}
	config, err := styles.Load(themeDir, path.Clean(m.Styles), supports)
	if err != nil {
		return nil, fmt.Errorf("theme %s: %w", m.Name, err)
	}
	return NewStyles(config), nil
}

// StylesView is what a page needs of the styles beyond its blocks' classes: the theme's stylesheet
// and the rules of the custom values its blocks use. Go writes both into the document's head, so
// engines never print them.
type StylesView struct {
	Stylesheet string `json:"stylesheet,omitempty"`
	// Custom are the CSS rules of the page's custom values, each once, sorted.
	Custom []string `json:"custom,omitempty"`
}

// Serve answers a request for the stylesheet: immutable, because its URL carries its hash.
func (s *Styles) serve(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/css; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(s.Sheet.CSS)
}

// serves reports whether the request is for this stylesheet: its exact URL, and a method that reads.
func (s *Styles) serves(r *http.Request) bool {
	return s != nil && r.URL.Path == s.Sheet.URL() && (r.Method == http.MethodGet || r.Method == http.MethodHead)
}

// Resolve annotates the block documents among an entry's fields with the classes and ids this theme
// resolves for them, and lists the page's custom rules: what the view builder does for every entry
// page, for the cross-rendering corpus to do the same. A nil Styles only strips what is stored.
func (s *Styles) Resolve(fields json.RawMessage) (json.RawMessage, []string, error) {
	if s == nil {
		return resolveStyles(nil, fields)
	}
	return resolveStyles(s.Config, fields)
}

// styleState collects what annotating a document resolves: the HTML ids taken, which are unique in
// an entry, and the custom rules, which a page carries once.
type styleState struct {
	cfg   *styles.Config
	ids   map[string]bool
	rules map[string]string
}

// maxStyleDepth is how deep annotation goes: the engines leave deeper nodes out, so they are never
// printed and need no classes.
const maxStyleDepth = 64

// resolveStyles annotates the block documents among an entry's fields: every block node gets the
// classes and the HTML id Go resolved for it (ADR 0042), under the keys "classes" and "id" that only
// this function writes. A stored node's own "classes" and "id" are always removed first, so content
// cannot print a class or an id that the style guard never saw. Fields that are not documents pass
// through as stored, in their order. cfg may be nil (a theme without styles): the keys are still
// stripped.
func resolveStyles(cfg *styles.Config, fields json.RawMessage) (json.RawMessage, []string, error) {
	if len(bytes.TrimSpace(fields)) == 0 {
		return fields, nil, nil
	}
	state := &styleState{cfg: cfg, ids: map[string]bool{}, rules: map[string]string{}}
	out, err := mapFields(fields, state.document)
	if err != nil {
		return nil, nil, err
	}
	return out, state.css(), nil
}

// mapFields rewrites an entry's fields one by one, keeping their order.
func mapFields(fields json.RawMessage, f func(json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(fields))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("the entry's fields are not an object")
	}
	var out bytes.Buffer
	out.WriteByte('{')
	for first := true; dec.More(); first = false {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if raw, err = f(raw); err != nil {
			return nil, err
		}
		name, _ := json.Marshal(key)
		if !first {
			out.WriteByte(',')
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(raw)
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// document annotates a value when it is a block document and returns anything else as it is.
func (s *styleState) document(raw json.RawMessage) (json.RawMessage, error) {
	return mapDocument(raw, s.children)
}

// mapDocument walks the nodes of a value that is a block document and returns anything else as it is.
func mapDocument(raw json.RawMessage, walk func(content any, depth int)) (json.RawMessage, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return raw, nil
	}
	var probe struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &probe) != nil || probe.Type != "doc" {
		return raw, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // numbers go back out as they came in
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	walk(doc["content"], 0)
	return json.Marshal(doc)
}

// children annotates a list of nodes at a depth, counted as the engines count it.
func (s *styleState) children(content any, depth int) {
	nodes, _ := content.([]any)
	if depth > maxStyleDepth {
		return
	}
	for _, n := range nodes {
		node, ok := n.(map[string]any)
		if !ok {
			continue
		}
		s.node(node)
		s.children(node["content"], depth+1)
	}
}

func (s *styleState) node(n map[string]any) {
	delete(n, "classes")
	delete(n, "id")
	delete(n, "media") // written by ResolveMedia only
	delete(n, "embed") // written by ResolveEmbeds only
	kind, _ := n["type"].(string)
	if kind == "" || kind == "text" || s.cfg == nil {
		return
	}
	attrs, _ := n["attrs"].(map[string]any)
	resolved := s.cfg.Resolve(kind, attrs)
	classes := resolved.Classes
	if marker := s.cfg.BlockClass(kind); marker != "" {
		classes = append([]string{marker}, classes...)
	}
	if len(classes) > 0 {
		n["classes"] = classes
	}
	if resolved.ID != "" && !s.ids[resolved.ID] {
		s.ids[resolved.ID] = true // the first block with an anchor keeps it
		n["id"] = resolved.ID
	}
	for _, rule := range resolved.Rules {
		s.rules[rule.Class] = rule.CSS
	}
}

// css lists the custom rules once each, sorted by class.
func (s *styleState) css() []string {
	if len(s.rules) == 0 {
		return nil
	}
	classes := make([]string, 0, len(s.rules))
	for class := range s.rules {
		classes = append(classes, class)
	}
	slices.Sort(classes)
	out := make([]string, len(classes))
	for i, class := range classes {
		out[i] = s.rules[class]
	}
	return out
}
