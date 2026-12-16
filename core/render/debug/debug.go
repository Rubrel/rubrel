// Package debug is a rendering engine for developers (rendering plan, milestone 6): it prints the
// resolved view as plain, escaped HTML, so that routing, templates, view data and tags can be checked
// before a real engine exists. It is pure, as every engine must be (ADR 0038), and is never a theme's
// engine: a developer selects it explicitly in development.
package debug

import (
	"bytes"
	"context"
	"encoding/json"
	"html/template"

	"github.com/rubrel/rubrel/core/render"
)

// page is a constant template: html/template escapes every value for its context.
var page = template.Must(template.New("debug").Parse(`<style nonce="{{.View.Nonce}}">
.rubrel-debug{font:16px/1.5 system-ui,sans-serif;max-width:60rem;margin:2rem auto;padding:0 1rem;color:#1c1a17}
.rubrel-debug dt{font-weight:600}.rubrel-debug pre{overflow:auto;background:#f4f1ea;padding:1rem}
</style>
<main class="rubrel-debug">
<h1>{{.Title}}</h1>
<p>Rendered by the debug engine: this page shows the data a theme template receives. It is for development only.</p>
<dl>
<dt>Theme</dt><dd>{{.View.Theme.Name}} {{.View.Theme.Version}}</dd>
<dt>Template</dt><dd>{{.View.Template}}</dd>
<dt>Mode</dt><dd>{{.View.Mode}}</dd>
<dt>Locale</dt><dd>{{.View.Locale}}</dd>
{{- with .View.Entry}}
<dt>Entry</dt><dd>{{.Collection}} / {{.Slug}} ({{.Status}}), <a href="{{.URL}}">{{.URL}}</a></dd>
{{- end}}
</dl>
<h2>View</h2>
<pre>{{.JSON}}</pre>
</main>
`))

// Engine is the debug engine.
type Engine struct{}

// Render prints the view.
func (Engine) Render(_ context.Context, v render.View) (render.Page, error) {
	view := v
	view.Nonce = "" // the nonce stays out of the printed data
	// Readable JSON: html/template, not the JSON encoder, escapes it for HTML.
	var data bytes.Buffer
	enc := json.NewEncoder(&data)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(view); err != nil {
		return render.Page{}, err
	}
	title := v.Template
	if v.Entry != nil {
		title = v.Entry.Slug
	}
	var body bytes.Buffer
	if err := page.Execute(&body, struct {
		Title string
		View  render.View
		JSON  string
	}{title, v, data.String()}); err != nil {
		return render.Page{}, err
	}
	return render.Page{Head: render.Head{Title: title}, Body: body.Bytes()}, nil
}
