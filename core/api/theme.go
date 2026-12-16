package api

import (
	"context"

	"github.com/rubrel/rubrel/core/problem"
)

// ThemeStyles is the theme's style vocabulary for headless clients (ADR 0042): what a front end needs
// to reuse Rubrel's CSS, or to map the resolved values into its own.
type ThemeStyles struct {
	Stylesheet  string                  `json:"stylesheet" doc:"The generated stylesheet, at a content-hashed URL on this server, served immutable."`
	Breakpoints []ThemeBreakpoint       `json:"breakpoints" doc:"Minimum widths, mobile first. Values at 'base' apply below the first."`
	Layout      ThemeLayout             `json:"layout"`
	Tokens      map[string][]ThemeToken `json:"tokens" doc:"The presets of each scale (spacing, fontSize, lineHeight, fontFamily, color, radius, borderWidth, shadow), in the theme's order. Each is also the CSS custom property --rubrel-<scale>-<name>."`
	Responsive  []string                `json:"responsive" doc:"The features that take a value per breakpoint."`
	Custom      ThemeCustom             `json:"custom" doc:"Which features accept custom values in this theme."`
}

// ThemeBreakpoint is a named minimum width.
type ThemeBreakpoint struct {
	Name     string `json:"name"`
	Title    string `json:"title,omitempty"`
	MinWidth string `json:"min_width"`
}

// ThemeLayout holds the content and wide widths of block alignment.
type ThemeLayout struct {
	Content string `json:"content"`
	Wide    string `json:"wide"`
}

// ThemeToken is one preset of a scale.
type ThemeToken struct {
	Name  string `json:"name"`
	Value string `json:"value" doc:"The CSS value the token stands for."`
	Title string `json:"title,omitempty"`
}

// ThemeCustom says which features take custom values.
type ThemeCustom struct {
	Spacing    bool   `json:"spacing"`
	Dimensions bool   `json:"dimensions"`
	Typography bool   `json:"typography"`
	Color      bool   `json:"color"`
	Border     bool   `json:"border"`
	MaxLength  string `json:"max_length,omitempty"`
}

// ThemeStylesInput has no parameter.
type ThemeStylesInput struct{}

// ThemeStylesOutput returns the theme's styles.
type ThemeStylesOutput struct {
	Body ThemeStyles
}

// GetThemeStyles describes the theme's styles. Like the list of collections, it describes the site's
// structure, so it needs the same permission; the stylesheet it names is public.
func (h *Handlers) GetThemeStyles(ctx context.Context, _ *ThemeStylesInput) (*ThemeStylesOutput, error) {
	if err := h.authorize(ctx, readSchema); err != nil {
		return nil, err
	}
	if h.styles == nil {
		return nil, Problem(ctx, problem.New(problem.NotFound, "this site has no theme styles"))
	}
	c := h.styles
	out := &ThemeStylesOutput{Body: ThemeStyles{
		Stylesheet: h.sheet.URL(), Layout: ThemeLayout{Content: c.Layout.Content, Wide: c.Layout.Wide},
		Breakpoints: make([]ThemeBreakpoint, 0, len(c.Breakpoints)), Tokens: map[string][]ThemeToken{},
		Responsive: append([]string{}, c.Responsive...),
		Custom: ThemeCustom{Spacing: c.Custom.Spacing, Dimensions: c.Custom.Dimensions, Typography: c.Custom.Typography,
			Color: c.Custom.Color, Border: c.Custom.Border, MaxLength: c.Custom.MaxLength},
	}}
	for _, b := range c.Breakpoints {
		out.Body.Breakpoints = append(out.Body.Breakpoints, ThemeBreakpoint{Name: b.Name, Title: b.Title, MinWidth: b.MinWidth})
	}
	for _, scale := range c.Tokens.Keys() {
		for _, t := range c.Tokens.Scale(scale) {
			out.Body.Tokens[scale] = append(out.Body.Tokens[scale], ThemeToken{Name: t.Name, Value: t.Value, Title: t.Title})
		}
	}
	return out, nil
}
