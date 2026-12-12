package styles

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// The write guard of ADR 0042 (docs/specs/Block-styles.md sections 4 and 6): what a save may change in
// the style attributes of the blocks of a document. It checks only what the request changes, so a
// theme that dropped a token does not lock the editing of old content, and it separates two kinds of
// refusal: a value the theme does not allow (invalid) and a value that needs the `styles.manage`
// permission the actor lacks (forbidden).

var (
	anchorPattern    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,59}$`)
	classPattern     = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	variantPattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	maxClassNames    = 4
	maxDocumentDepth = 200
)

// reservedClassPrefix is the prefix of the classes Rubrel generates; an author's class never uses it.
const reservedClassPrefix = "rubrel-"

// WriteProblems is what the guard found, by kind.
type WriteProblems struct {
	// Invalid lists values the theme or the grammar refuses, whoever writes them.
	Invalid []Problem
	// Forbidden lists values only an actor with `styles.manage` may add or change.
	Forbidden []Problem
}

// None reports whether the write is allowed.
func (w WriteProblems) None() bool { return len(w.Invalid) == 0 && len(w.Forbidden) == 0 }

// block holds the attributes of one block node that the guard reads.
type block struct {
	typ, id   string
	style     Style
	hasStyle  bool
	variant   string
	className string
	anchor    string
	path      string
}

// CheckWrite compares the blocks of the new document with those of the stored one (old may be empty
// for a creation) and reports what the change breaks. A block is matched with its previous version by
// its `id`; a block without a stored counterpart counts as entirely new. An unreadable document is the
// schema's business, not the guard's: it reports nothing.
func (c *Config) CheckWrite(old, doc json.RawMessage, canManage bool) WriteProblems {
	var w WriteProblems
	blocks := blocksOf(doc)
	previous := map[string]block{}
	for _, b := range blocksOf(old) {
		if b.id != "" {
			previous[b.id] = b
		}
	}
	anchors := map[string][]int{}
	for i, b := range blocks {
		prev, had := previous[b.id]
		if b.id == "" {
			had = false
		}
		c.checkBlockStyle(&w, b, prev, had, canManage)
		c.checkVariant(&w, b, prev, had)
		c.checkClassName(&w, b, prev, had, canManage)
		if b.anchor != "" {
			anchors[b.anchor] = append(anchors[b.anchor], i)
		}
		c.checkAnchor(&w, b, prev, had)
	}
	for anchor, at := range anchors {
		if len(at) > 1 && anyAnchorChanged(blocks, at, previous) {
			w.Invalid = append(w.Invalid, Problem{blocks[at[1]].path + "/anchor", fmt.Sprintf("anchor %q is used by more than one block", anchor)})
		}
	}
	return w
}

func anyAnchorChanged(blocks []block, at []int, previous map[string]block) bool {
	for _, i := range at {
		if prev, ok := previous[blocks[i].id]; !ok || blocks[i].id == "" || prev.anchor != blocks[i].anchor {
			return true
		}
	}
	return false
}

func (c *Config) checkBlockStyle(w *WriteProblems, b, prev block, had, canManage bool) {
	if !b.hasStyle {
		return
	}
	changed := changedValues(prev.style, b.style, had)
	for _, p := range c.Check(b.typ, changed, FromContent) {
		w.Invalid = append(w.Invalid, Problem{b.path + "/style" + p.Path, p.Message})
	}
	if canManage {
		return
	}
	for _, f := range Features {
		for bp, raw := range changed[f] {
			if v, err := ParseValue(raw); err == nil && v.IsCustom() {
				path := b.path + "/style/" + strings.ReplaceAll(string(f), ".", "/") + "/" + bp
				w.Forbidden = append(w.Forbidden, Problem{path, "custom values need the styles.manage permission"})
			}
		}
	}
}

// changedValues keeps the values of cur that prev does not hold identically.
func changedValues(prev, cur Style, had bool) Style {
	out := Style{}
	for f, values := range cur {
		for bp, raw := range values {
			if had && prev[f][bp] == raw {
				continue
			}
			if out[f] == nil {
				out[f] = map[string]string{}
			}
			out[f][bp] = raw
		}
	}
	return out
}

func (c *Config) checkVariant(w *WriteProblems, b, prev block, had bool) {
	if b.variant == "" || (had && prev.variant == b.variant) {
		return
	}
	// A variant the theme no longer has stays valid: it renders as the default style.
	if !variantPattern.MatchString(b.variant) {
		w.Invalid = append(w.Invalid, Problem{b.path + "/variant", fmt.Sprintf("%q is not a style name", b.variant)})
	}
}

func (c *Config) checkClassName(w *WriteProblems, b, prev block, had, canManage bool) {
	if b.className == "" || (had && prev.className == b.className) {
		return
	}
	if !c.SupportsOf(b.typ).Has("className") {
		w.Invalid = append(w.Invalid, Problem{b.path + "/className", fmt.Sprintf("block %s does not take additional classes", b.typ)})
		return
	}
	names := strings.Fields(b.className)
	if len(names) > maxClassNames {
		w.Invalid = append(w.Invalid, Problem{b.path + "/className", fmt.Sprintf("use at most %d classes", maxClassNames)})
	}
	for _, name := range names {
		if !classPattern.MatchString(name) || strings.HasPrefix(name, reservedClassPrefix) {
			w.Invalid = append(w.Invalid, Problem{b.path + "/className", fmt.Sprintf("%q is not a valid class name", name)})
		}
	}
	if !canManage {
		w.Forbidden = append(w.Forbidden, Problem{b.path + "/className", "additional classes need the styles.manage permission"})
	}
}

func (c *Config) checkAnchor(w *WriteProblems, b, prev block, had bool) {
	if b.anchor == "" || (had && prev.anchor == b.anchor) {
		return
	}
	if !c.SupportsOf(b.typ).Has("anchor") {
		w.Invalid = append(w.Invalid, Problem{b.path + "/anchor", fmt.Sprintf("block %s does not take an anchor", b.typ)})
	} else if !anchorPattern.MatchString(b.anchor) {
		w.Invalid = append(w.Invalid, Problem{b.path + "/anchor", fmt.Sprintf("%q is not a valid anchor", b.anchor)})
	}
}

// blocksOf lists the block nodes of a document: every JSON object with a string "type" and an object
// "attrs", wherever it sits. The depth is bounded, so a hostile document cannot exhaust the stack.
func blocksOf(doc json.RawMessage) []block {
	if len(doc) == 0 {
		return nil
	}
	var root any
	if err := json.Unmarshal(doc, &root); err != nil {
		return nil
	}
	var out []block
	walk(root, "", 0, &out)
	return out
}

func walk(node any, path string, depth int, out *[]block) {
	if depth > maxDocumentDepth {
		return
	}
	switch n := node.(type) {
	case []any:
		for i, child := range n {
			walk(child, fmt.Sprintf("%s/%d", path, i), depth+1, out)
		}
	case map[string]any:
		if b, ok := blockOf(n, path); ok {
			*out = append(*out, b)
		}
		for key, child := range n {
			walk(child, path+"/"+key, depth+1, out)
		}
	}
}

func blockOf(n map[string]any, path string) (block, bool) {
	typ, isString := n["type"].(string)
	attrs, isObject := n["attrs"].(map[string]any)
	if !isString || !isObject {
		return block{}, false
	}
	b := block{typ: typ, path: path}
	b.id, _ = attrs["id"].(string)
	b.variant, _ = attrs["variant"].(string)
	b.className, _ = attrs["className"].(string)
	b.anchor, _ = attrs["anchor"].(string)
	if raw, ok := attrs["style"]; ok && raw != nil {
		if encoded, err := json.Marshal(raw); err == nil && json.Unmarshal(encoded, &b.style) == nil {
			b.hasStyle = true
		}
	}
	return b, true
}
