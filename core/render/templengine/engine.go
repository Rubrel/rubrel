package templengine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/a-h/templ"

	"github.com/rubrel/rubrel/core/render"
)

// Theme is what a templ theme gives the engine, compiled into the binary.
type Theme struct {
	Name    string
	Version string
	// Blocks are the theme's own blocks; the core blocks are always there.
	Blocks    []Block
	Templates map[string]Template
}

// Template renders one page of a theme: its body, and optionally its head (by default the entry's
// title).
type Template struct {
	Body func(w *Walker, v render.View) templ.Component
	Head func(v render.View) render.Head
}

// Engine is a render.Engine over a templ theme.
type Engine struct {
	theme  Theme
	walker *Walker
}

// New checks a theme and makes its engine.
func New(t Theme) (*Engine, error) {
	blocks := map[string]Block{}
	for _, b := range append(CoreBlocks(), t.Blocks...) {
		if b.Name == "" || b.Render == nil {
			return nil, errors.New("a block needs a name and a Render function")
		}
		blocks[b.Name] = b // a theme block replaces a core block of the same name
	}
	return &Engine{theme: t, walker: &Walker{blocks: blocks}}, nil
}

// Render implements render.Engine.
func (e *Engine) Render(ctx context.Context, v render.View) (render.Page, error) {
	t, ok := e.theme.Templates[v.Template]
	if !ok {
		return render.Page{}, fmt.Errorf("%w: the theme has no template %q", render.ErrNoTemplate, v.Template)
	}
	var body bytes.Buffer
	if err := t.Body(e.walker, v).Render(ctx, &body); err != nil {
		return render.Page{}, err
	}
	head := render.Head{Title: Title(v)}
	if t.Head != nil {
		head = t.Head(v)
	}
	return render.Page{Head: head, Body: body.Bytes()}, nil
}

// Title is the entry's "title" field when it is a string, "" otherwise.
func Title(v render.View) string {
	if v.Entry == nil {
		return ""
	}
	var fields struct {
		Title string `json:"title"`
	}
	// A title that is not a string leaves the field empty, as it does in the React engine.
	_ = json.Unmarshal(v.Entry.Fields, &fields)
	return fields.Title
}

// DocumentsOf returns the block documents of the view's entry, in stored order.
func DocumentsOf(v render.View) []*Node {
	if v.Entry == nil {
		return nil
	}
	docs, _ := Documents(v.Entry.Fields)
	return docs
}
