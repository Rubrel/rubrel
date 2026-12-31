package assist

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/blocks"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// The texts of an entry, taken out for a model to rewrite and put back in the same places (ADR 0099). They
// are its title, its documents, and its title and description for search engines. The text fields of the
// collection's own model are left out: nothing tells a sentence from a code or a reference in them.

// slot is a place of the entry that holds a text.
type slot struct {
	text string
	put  func(text string) error
}

// errTexts refuses texts that do not go back where they were taken.
var errTexts = fmt.Errorf("%w: the suggestion does not match the texts of the entry", permission.ErrInvalid)

// errTerms refuses terms that are no longer there to add.
var errTerms = fmt.Errorf("%w: a suggested term is no longer available", permission.ErrInvalid)

// maxDepth is deeper than any document the editor writes.
const maxDepth = 50

// textsOf decodes an entry's data and finds its texts, leaving the fields in skip alone.
func textsOf(data json.RawMessage, registry *blocks.Registry, skip []string) (map[string]any, []slot, error) {
	var fields map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&fields); err != nil {
		return nil, nil, err
	}
	w := walker{registry: registry}
	if !slices.Contains(skip, "title") {
		w.plain(fields, "title")
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if doc, ok := fields[key].(map[string]any); ok && doc["type"] == "doc" && !slices.Contains(skip, key) {
			w.children(doc, 0)
		}
	}
	if seo, ok := fields[content.SEOField].(map[string]any); ok && !slices.Contains(skip, content.SEOField) {
		w.plain(seo, "title")
		w.plain(seo, "description")
	}
	return fields, w.slots, nil
}

type walker struct {
	registry *blocks.Registry
	slots    []slot
}

// plain adds a text that is a string.
func (w *walker) plain(in map[string]any, key string) {
	text, _ := in[key].(string)
	if strings.TrimSpace(text) == "" || ai.HasTag(text) {
		return
	}
	w.slots = append(w.slots, slot{text, func(next string) error {
		if ai.HasTag(next) {
			return errTexts
		}
		in[key] = next
		return nil
	}})
}

func (w *walker) children(node map[string]any, depth int) {
	nodes, _ := node["content"].([]any)
	if depth > maxDepth || node["type"] == "codeBlock" {
		return
	}
	if slices.ContainsFunc(nodes, isText) {
		w.inline(node, "content")
		return
	}
	for _, child := range nodes {
		if block, ok := child.(map[string]any); ok {
			w.props(block)
			w.children(block, depth+1)
		}
	}
}

// props adds the props of a block that its schema exports as text (ADR 0037), and what describes an image.
func (w *walker) props(block map[string]any) {
	attrs, _ := block["attrs"].(map[string]any)
	name, _ := block["type"].(string)
	known, _ := w.registry.Lookup(name)
	for _, prop := range known.Markdown {
		if prop.Role == blocks.RoleLinkURL {
			continue
		}
		if _, rich := attrs[prop.Name].([]any); rich {
			w.inline(attrs, prop.Name)
		} else {
			w.plain(attrs, prop.Name)
		}
	}
	if name == "image" {
		w.plain(attrs, "alt")
	}
}

func isText(node any) bool {
	n, _ := node.(map[string]any)
	return n["type"] == "text"
}

// inline adds a line of text nodes, bold or linked ones and line breaks among them, as one text with tags.
func (w *walker) inline(in map[string]any, key string) {
	nodes, _ := in[key].([]any)
	text, kept := tagged(nodes)
	if text == "" {
		return
	}
	w.slots = append(w.slots, slot{text, func(next string) error {
		back, err := untagged(next, kept)
		if err == nil {
			in[key] = back
		}
		return err
	}})
}

// tagged writes nodes as a text, with a tag for each that is more than plain text, and returns those by
// their tag. It is empty when there is no word, or a text that would be taken for one of our tags.
func tagged(nodes []any) (string, map[string]map[string]any) {
	kept := map[string]map[string]any{}
	var line, words strings.Builder
	for i, each := range nodes {
		node, _ := each.(map[string]any)
		text, _ := node["text"].(string)
		words.WriteString(text)
		tag := strconv.Itoa(i + 1)
		switch {
		case !isText(node):
			line.WriteString("<" + tag + "/>")
			kept[tag] = node
		case node["marks"] == nil:
			line.WriteString(text)
		default:
			line.WriteString("<" + tag + ">" + text + "</" + tag + ">")
			kept[tag] = node
		}
	}
	if strings.TrimSpace(words.String()) == "" || ai.HasTag(words.String()) {
		return "", nil
	}
	return line.String(), kept
}

// untagged is the reverse, for a text a model rewrote: each tag is there once.
func untagged(text string, kept map[string]map[string]any) ([]any, error) {
	pieces, err := ai.Pieces(text)
	if err != nil {
		return nil, err
	}
	left := maps.Clone(kept)
	out := make([]any, len(pieces))
	for i, piece := range pieces {
		if piece.Tag == "" {
			out[i] = map[string]any{"type": "text", "text": piece.Text}
			continue
		}
		original, ok := left[piece.Tag]
		if !ok || (piece.Text != "") != isText(original) {
			return nil, errTexts
		}
		delete(left, piece.Tag)
		node := maps.Clone(original)
		if piece.Text != "" {
			node["text"] = piece.Text
		}
		out[i] = node
	}
	if len(left) > 0 {
		return nil, errTexts
	}
	return out, nil
}

// numbered are the texts as a model gets them.
func numbered(slots []slot) ai.Texts {
	out := ai.Texts{Texts: make([]ai.TextPart, len(slots))}
	for i, s := range slots {
		out.Texts[i] = ai.TextPart{ID: strconv.Itoa(i + 1), Text: s.text}
	}
	return out
}

// putTexts writes the texts back and returns the entry's data.
func putTexts(fields map[string]any, slots []slot, next ai.Texts) (json.RawMessage, error) {
	if len(next.Texts) != len(slots) {
		return nil, errTexts
	}
	for i, s := range slots {
		if err := s.put(next.Texts[i].Text); err != nil {
			return nil, err
		}
	}
	return json.Marshal(fields)
}
