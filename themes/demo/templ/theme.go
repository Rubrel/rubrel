// Package demotempl is the demo theme in templ (ADR 0007): the same pages as the React version in
// admin/src/demo-theme, rendered without Node. Its output is checked against the React goldens.
package demotempl

//go:generate go tool templ generate
//go:generate go test -count=1 -run ^TestGenerateProps$ . -args -generate

import (
	"github.com/a-h/templ"

	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/templengine"
)

// Name and Version are the theme's, as in themes/demo/theme.json.
const (
	Name    = "demo"
	Version = "0.1.0"
)

// Theme returns the demo theme for the templ engine.
func Theme() templengine.Theme {
	return templengine.Theme{
		Name:    Name,
		Version: Version,
		Blocks: []templengine.Block{{Name: "hero", Title: "Hero", Render: func(in templengine.Input) templ.Component {
			return Hero(DecodeHeroProps(in.Attrs), in.Style, templengine.DecodeString(in.Attrs, "variant", ""))
		}}},
		Templates: map[string]templengine.Template{
			"entry": {Body: Entry},
			"term":  {Body: Term},
			"index": {Body: Index, Head: func(v render.View) render.Head {
				if v.List == nil {
					return render.Head{}
				}
				return render.Head{Title: v.List.Title}
			}},
			"home": {Body: Home, Head: func(render.View) render.Head { return render.Head{Title: "Rubrel"} }},
			"search": {Body: Search, Head: func(v render.View) render.Head {
				if v.Search == nil || v.Search.Query == "" {
					return render.Head{Title: "Search"}
				}
				return render.Head{Title: "Search: " + v.Search.Query}
			}},
			"404": {Body: NotFound, Head: func(render.View) render.Head { return render.Head{Title: "Page not found"} }},
		},
	}
}
