// Package templengine is the templ engine of ADR 0007: a Go walker turns the stored block tree
// (ADR 0037) into templ components, a theme supplies its templates and its blocks, and the result is a
// render.Page. Like every engine it is a pure function of the View (ADR 0038). The React engine is the
// reference: the cross-rendering goldens say what the output must be.
package templengine

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/rubrel/rubrel/core/render"
)

// Node is a node of the stored block tree.
type Node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []*Node        `json:"content,omitempty"`
	Marks   []Mark         `json:"marks,omitempty"`
	Text    string         `json:"text,omitempty"`
	// Classes and ID are what Go's view builder resolved from the block's style attributes (ADR 0042):
	// the engine prints them and computes nothing.
	Classes []string `json:"classes,omitempty"`
	ID      string   `json:"id,omitempty"`
	// Media is what an image or file block shows, resolved by the view builder (ADR 0049).
	Media *render.Media `json:"media,omitempty"`
	// Embed is what an embed block shows, resolved by the view builder (ADR 0102).
	Embed *render.Embed `json:"embed,omitempty"`
}

// Style is the resolved style of a block: the classes and the HTML id its element carries.
type Style struct {
	Classes []string
	ID      string
}

// Style returns the block's resolved style.
func (n *Node) Style() Style { return Style{Classes: n.Classes, ID: n.ID} }

// Class is the class attribute's value: the resolved classes, space separated.
func (s Style) Class() string { return strings.Join(s.Classes, " ") }

// ClassWith is the class attribute's value of an element that has classes of its own: its own, then the
// resolved ones, each once (Go's marker class of a block may be one the element already has).
func (s Style) ClassWith(own string) string {
	if len(s.Classes) == 0 {
		return own
	}
	names := strings.Fields(own)
	for _, class := range s.Classes {
		if !slices.Contains(names, class) {
			names = append(names, class)
		}
	}
	return strings.Join(names, " ")
}

func idOf(n *Node) string {
	id, _ := n.Attrs["id"].(string)
	return id
}

// Mark is an inline mark of a text node.
type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// Documents returns every block document among an entry's fields, in the order they are stored: a
// top-level field that is an object of type "doc". It is the rule the React engine and Go's Markdown
// follow too.
func Documents(fields json.RawMessage) ([]*Node, error) {
	if len(bytes.TrimSpace(fields)) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(fields))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("the entry's fields are not an object")
	}
	var docs []*Node
	for dec.More() {
		if _, err := dec.Token(); err != nil { // the key
			return nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		var n Node
		if !isObject(raw) || json.Unmarshal(raw, &n) != nil || n.Type != "doc" {
			continue
		}
		docs = append(docs, &n)
	}
	if _, err := dec.Token(); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return docs, nil
}

func isObject(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '{' }
