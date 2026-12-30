package render

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/validation"
)

// Engines a theme may declare (ADR 0038).
const (
	EngineReact    = "react"
	EngineTempl    = "templ"
	EngineHeadless = "headless"
)

var templateName = regexp.MustCompile(`^(home|404|search|(entry|term|index)(/[a-z0-9]+(-[a-z0-9]+)*)?)$`)

//go:embed theme.schema.json
var manifestSchemaJSON []byte

// manifestSchema ships in the binary: a schema that does not compile fails every test of this package.
var manifestSchema = func() *validation.Schema {
	s, err := validation.Compile(manifestSchemaJSON)
	if err != nil {
		panic(err)
	}
	return s
}()

// DefaultServer is where a React theme's server bundle is, relative to the theme folder.
const DefaultServer = "server/renderer.cjs"

// ServerBundle is the path of the server bundle, relative to the theme folder.
func (m *Manifest) ServerBundle() string {
	if m.Server == "" {
		return DefaultServer
	}
	return m.Server
}

// Manifest is a theme's theme.json: its engine, its blocks, its style file and its templates.
type Manifest struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Engine  string `json:"engine"`
	// Blocks is the folder of the theme's block schemas.
	Blocks string `json:"blocks,omitempty"`
	// Styles is the theme's style file (ADR 0043). Only its shape is checked here; core/styles loads
	// it once the two branch lines meet.
	Styles string `json:"styles,omitempty"`
	// Stylesheets are the theme's CSS files, linked by every page in this order, and Fonts the files
	// they name (ADR 0047). Nothing else of the theme folder is served.
	Stylesheets []string `json:"stylesheets,omitempty"`
	Fonts       []string `json:"fonts,omitempty"`
	// Server is the React theme's server bundle (ADR 0039); empty means DefaultServer.
	Server string `json:"server,omitempty"`
	// Preview is the preview URL of a headless front end, with {token} and {path}.
	Preview   string              `json:"preview,omitempty"`
	Templates map[string]Template `json:"templates,omitempty"`
}

// Template states what a template needs: the menus and global content to load, by collection handle
// (F-CONT-07). Includes do not exist yet, so a manifest that asks for them is refused rather than
// silently given nothing.
type Template struct {
	Include []string `json:"include,omitempty"`
	Menus   []string `json:"menus,omitempty"`
	Globals []string `json:"globals,omitempty"`
}

// ManifestError lists every problem of a theme.json, each at its JSON Pointer.
type ManifestError struct {
	File     string
	Problems []validation.FieldError
}

func (e *ManifestError) Error() string {
	lines := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		at := p.Path
		if at == "" {
			at = "/"
		}
		lines[i] = fmt.Sprintf("%s: %s: %s", e.File, at, p.Message)
	}
	return strings.Join(lines, "\n")
}

// LoadManifest reads and checks name in fsys. A theme with an invalid manifest must not start.
func LoadManifest(fsys fs.FS, name string) (*Manifest, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("theme manifest: %w", err)
	}
	return ParseManifest(name, raw)
}

// ParseManifest checks a manifest's content; name is used in error messages only.
func ParseManifest(name string, raw []byte) (*Manifest, error) {
	if err := manifestSchema.Validate(raw); err != nil {
		var invalid *validation.Error
		if errors.As(err, &invalid) {
			return nil, &ManifestError{File: name, Problems: invalid.Fields}
		}
		return nil, err
	}
	var m Manifest
	// The schema accepted the document, so it decodes.
	_ = json.Unmarshal(raw, &m)
	if problems := m.check(); len(problems) > 0 {
		return nil, &ManifestError{File: name, Problems: problems}
	}
	return &m, nil
}

func (m *Manifest) check() []validation.FieldError {
	var problems []validation.FieldError
	add := func(at, code, message string) {
		problems = append(problems, validation.FieldError{Path: at, Code: code, Message: message})
	}
	m.checkFiles(add)
	m.checkTemplates(add)
	return problems
}

// adder records one problem at a JSON Pointer.
type adder func(at, code, message string)

func (m *Manifest) checkFiles(add adder) {
	for _, p := range []struct{ at, value string }{{"/blocks", m.Blocks}, {"/styles", m.Styles}, {"/server", m.Server}} {
		if p.value != "" && !insideTheme(p.value) {
			add(p.at, "path", "must stay inside the theme folder")
		}
	}
	m.checkAssets(add)
	if m.Server != "" && m.Engine != EngineReact {
		add("/server", "server", "only a react theme has a server bundle")
	}
	switch {
	case m.Preview != "" && m.Engine != EngineHeadless:
		add("/preview", "preview", "only a headless theme declares a preview URL; other engines preview themselves")
	case m.Preview != "" && !strings.Contains(m.Preview, "{token}"):
		add("/preview", "preview", "the preview URL must carry {token}")
	}
}

func (m *Manifest) checkAssets(add adder) {
	for _, list := range []struct {
		at    string
		files []string
	}{{"/stylesheets/", m.Stylesheets}, {"/fonts/", m.Fonts}} {
		for i, file := range list.files {
			if !insideTheme(file) {
				add(list.at+strconv.Itoa(i), "path", "must stay inside the theme folder")
			}
		}
	}
}

func (m *Manifest) checkTemplates(add adder) {
	for _, name := range sortedKeys(m.Templates) {
		t := m.Templates[name]
		if !templateName.MatchString(name) {
			// Checked here rather than with propertyNames, whose errors do not point at the name.
			add("/templates/"+escapePointer(name), "template", "unknown template "+name+": home, 404, search, entry, term, index, entry/<collection>, term/<collection> or index/<collection>")
		}
		if len(t.Include) > 0 {
			add("/templates/"+escapePointer(name)+"/include", "unavailable",
				"include are not available yet: the content model has no include to load")
		}
	}
}

// insideTheme reports whether a relative path stays inside the theme folder.
func insideTheme(p string) bool {
	clean := path.Clean(p)
	return clean == strings.TrimSuffix(p, "/") && clean != ".." && !strings.HasPrefix(clean, "../") && !path.IsAbs(clean)
}

// EntryTemplate is the template of an entry page: entry/<collection>, then entry. The page of a term
// (F-CONT-06) has templates of its own, term/<collection> and term, each before the entry's.
func (m *Manifest) EntryTemplate(c content.Collection) (string, bool) {
	names := []string{"entry/" + c.Handle, "entry"}
	if c.Classification {
		names = []string{"term/" + c.Handle, "entry/" + c.Handle, "term", "entry"}
	}
	for _, name := range names {
		if _, ok := m.Templates[name]; ok {
			return name, true
		}
	}
	return "", false
}

// HasTemplate reports whether the theme declares a template.
func (m *Manifest) HasTemplate(name string) bool {
	_, ok := m.Templates[name]
	return ok
}

// Ref names the theme for views and cache keys.
func (m *Manifest) Ref() ThemeRef { return ThemeRef{Name: m.Name, Version: m.Version} }

func escapePointer(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}
