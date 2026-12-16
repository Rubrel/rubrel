package styles

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// BlockStyle is the resolved style of one block of an entry, for headless clients (resolve=styles).
type BlockStyle struct {
	// Path is the JSON Pointer of the block node in the entry's data.
	Path string `json:"path" doc:"JSON Pointer of the block in the entry's data."`
	// Block is the block type and BlockID the block's own id attribute, when it has one.
	Block   string `json:"block"`
	BlockID string `json:"block_id,omitempty"`
	// Classes are the classes the block's element carries; the theme's stylesheet and the page's rules
	// give them their CSS.
	Classes []string `json:"classes,omitempty"`
	// HTMLID is the block's anchor, when valid and the first of the entry to take it.
	HTMLID string `json:"html_id,omitempty" doc:"The id attribute of the block's element (its anchor)."`
	// Values are the CSS values in force, per property and breakpoint, for front ends that map them into
	// their own styling instead of reusing the theme's classes.
	Values map[string]map[string]string `json:"values,omitempty" doc:"CSS property to breakpoint ('base', then the theme's names) to its value."`
}

// ResolvedDocument is the resolved style of every styled block of an entry's data.
type ResolvedDocument struct {
	Blocks []BlockStyle
	// CSS holds the rules of the entry's custom values, each once: what the page would carry in its head.
	CSS string
}

// ResolveData resolves the style of every block in the block documents among an entry's fields, in
// the order they are stored. Only blocks with something to say are listed. It reads the same way the
// view builder does, so a headless client receives the classes Rubrel's own pages print. Anything the
// data holds that is not a block document is ignored.
func (c *Config) ResolveData(data json.RawMessage) ResolvedDocument {
	var out ResolvedDocument
	if len(bytes.TrimSpace(data)) == 0 {
		return out
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return out
	}
	w := &dataWalk{c: c, ids: map[string]bool{}, rules: map[string]string{}}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			break
		}
		var raw json.RawMessage
		if dec.Decode(&raw) != nil {
			break
		}
		var doc struct {
			Type    string `json:"type"`
			Content []any  `json:"content"`
		}
		if json.Unmarshal(raw, &doc) == nil && doc.Type == "doc" {
			w.list(doc.Content, "/"+escapePointer(key.(string))+"/content", 0)
		}
	}
	out.Blocks = w.blocks
	classes := make([]string, 0, len(w.rules))
	for class := range w.rules {
		classes = append(classes, class)
	}
	slices.Sort(classes)
	var css strings.Builder
	for _, class := range classes {
		css.WriteString(w.rules[class])
	}
	out.CSS = css.String()
	return out
}

type dataWalk struct {
	c      *Config
	ids    map[string]bool
	rules  map[string]string
	blocks []BlockStyle
}

// maxDataDepth bounds the walk, as the engines bound theirs.
const maxDataDepth = 64

func (w *dataWalk) list(nodes []any, path string, depth int) {
	if depth > maxDataDepth {
		return
	}
	for i, n := range nodes {
		node, ok := n.(map[string]any)
		if !ok {
			continue
		}
		at := path + "/" + strconv.Itoa(i)
		w.node(node, at)
		children, _ := node["content"].([]any)
		w.list(children, at+"/content", depth+1)
	}
}

func (w *dataWalk) node(n map[string]any, path string) {
	kind, _ := n["type"].(string)
	if kind == "" || kind == "text" {
		return
	}
	attrs, _ := n["attrs"].(map[string]any)
	r := w.c.Resolve(kind, attrs)
	classes := r.Classes
	if marker := w.c.BlockClass(kind); marker != "" {
		classes = append([]string{marker}, classes...)
	}
	b := BlockStyle{Path: path, Block: kind, Classes: classes, Values: w.c.Values(attrs["style"])}
	b.BlockID, _ = attrs["id"].(string)
	if r.ID != "" && !w.ids[r.ID] {
		w.ids[r.ID] = true
		b.HTMLID = r.ID
	}
	for _, rule := range r.Rules {
		w.rules[rule.Class] = rule.CSS
	}
	if len(b.Values) == 0 {
		b.Values = nil
	}
	if len(r.Classes) > 0 || b.HTMLID != "" || b.Values != nil {
		w.blocks = append(w.blocks, b)
	}
}

func escapePointer(token string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(token)
}
