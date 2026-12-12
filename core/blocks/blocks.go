// Package blocks reads what Go needs to know about block types from their JSON Schemas (ADR 0037):
// whether a block holds other blocks, and the Markdown role of each prop. The schemas stay the single
// source: nothing here is written per block.
package blocks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/rubrel/rubrel/core/blocks/schemas"
)

// The Markdown roles a prop may take (x-rubrel-markdown); unmarked props are not exported.
const (
	RoleHeading   = "heading"
	RoleParagraph = "paragraph"
	RoleLinkLabel = "linkLabel"
	RoleLinkURL   = "linkUrl"
	RoleStrong    = "strong"
)

var roles = []string{RoleHeading, RoleParagraph, RoleStrong, RoleLinkLabel, RoleLinkURL}

// The kinds of content a block holds (x-rubrel.content).
const (
	ContentNone   = "none"   // a leaf: all its data is in props
	ContentText   = "text"   // plain text typed in the block (a button label)
	ContentTable  = "table"  // rows of cells of inline text
	ContentBlocks = "blocks" // other blocks, any or only some
)

// Block is one block type.
type Block struct {
	Name string
	// Content is what the block holds: ContentNone, ContentText, ContentTable or ContentBlocks.
	Content string
	// Markdown lists the props that have a Markdown role, in the schema's order.
	Markdown []Prop
}

// Prop is a prop with its Markdown role.
type Prop struct {
	Name string
	Role string
}

// Registry holds the block types of a site: the core blocks and the active theme's.
type Registry struct{ blocks map[string]Block }

// Core returns a registry with the core blocks only.
func Core() (*Registry, error) {
	r := &Registry{blocks: map[string]Block{}}
	if err := r.Add(schemas.FS, "."); err != nil {
		return nil, err
	}
	return r, nil
}

// Lookup returns the block type with this name.
func (r *Registry) Lookup(name string) (Block, bool) {
	b, ok := r.blocks[name]
	return b, ok
}

// Add reads every *.schema.json in a directory of fsys. A name declared twice is an error: two blocks
// cannot share a node type.
func (r *Registry) Add(fsys fs.FS, dir string) error {
	files, err := fs.Glob(fsys, path.Join(dir, "*.schema.json"))
	if err != nil {
		return err
	}
	for _, file := range files {
		raw, err := fs.ReadFile(fsys, file)
		if err != nil {
			return err
		}
		b, err := Parse(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if _, taken := r.blocks[b.Name]; taken {
			return fmt.Errorf("%s: block %q is declared twice", file, b.Name)
		}
		r.blocks[b.Name] = b
	}
	return nil
}

var errNoName = errors.New("x-rubrel.name is missing")

// Parse reads one block schema.
func Parse(raw []byte) (Block, error) {
	var s struct {
		Rubrel struct {
			Name    string          `json:"name"`
			Content json.RawMessage `json:"content"`
		} `json:"x-rubrel"`
		Properties json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return Block{}, err
	}
	if s.Rubrel.Name == "" {
		return Block{}, errNoName
	}
	// "none", or absent, is a leaf; "blocks" and {"only": [...]} hold children.
	b := Block{Name: s.Rubrel.Name, Content: contentKind(bytes.TrimSpace(s.Rubrel.Content))}
	props, err := markdownProps(s.Properties)
	if err != nil {
		return Block{}, err
	}
	b.Markdown = props
	return b, nil
}

func contentKind(raw []byte) string {
	switch string(raw) {
	case "", "null", `"none"`:
		return ContentNone
	case `"text"`:
		return ContentText
	case `"table"`:
		return ContentTable
	}
	return ContentBlocks
}

// markdownProps reads the properties object in its written order: a block's Markdown lists its heading
// before its paragraph because the schema does.
func markdownProps(raw json.RawMessage) ([]Prop, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("properties must be an object")
	}
	var props []Prop
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var p struct {
			Markdown *string `json:"x-rubrel-markdown"`
		}
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("properties/%v: %w", key, err)
		}
		if p.Markdown == nil {
			continue
		}
		if !slices.Contains(roles, *p.Markdown) {
			return nil, fmt.Errorf("properties/%v: unknown x-rubrel-markdown role %q", key, *p.Markdown)
		}
		props = append(props, Prop{Name: key.(string), Role: *p.Markdown})
	}
	return props, nil
}
