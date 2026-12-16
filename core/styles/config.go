package styles

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// FormatVersion is the only styles.json format this core reads.
const FormatVersion = 1

// DefaultBreakpoints apply when a theme declares none (decided on 2026-12-11).
var DefaultBreakpoints = []Breakpoint{
	{Name: "md", Title: "Tablet", MinWidth: "48rem"},
	{Name: "lg", Title: "Desktop", MinWidth: "64rem"},
}

// Config is a theme's styles.json, checked.
type Config struct {
	Version     int                    `json:"version"`
	Breakpoints []Breakpoint           `json:"breakpoints"`
	Layout      Layout                 `json:"layout"`
	Tokens      Tokens                 `json:"tokens"`
	Custom      Custom                 `json:"custom"`
	Responsive  []string               `json:"responsive"`
	Panels      map[string][]string    `json:"panels"`
	Blocks      map[string]BlockConfig `json:"blocks"`
	Renamed     Renamed                `json:"renamed"`

	// supports is the effective supports of every registered block, after the theme narrowed them.
	supports map[string]Supports
}

// Breakpoint is a named minimum width, mobile first. "base" is implicit and has none.
type Breakpoint struct {
	Name     string `json:"name"`
	Title    string `json:"title,omitempty"`
	MinWidth string `json:"minWidth"`
}

// Layout holds the content and wide widths used by block alignment.
type Layout struct {
	Content string `json:"content"`
	Wide    string `json:"wide"`
}

// Custom says which features accept custom values; all are off by default.
type Custom struct {
	Spacing    bool   `json:"spacing"`
	Dimensions bool   `json:"dimensions"`
	Typography bool   `json:"typography"`
	Color      bool   `json:"color"`
	Border     bool   `json:"border"`
	MaxLength  string `json:"maxLength,omitempty"`
}

// BlockConfig narrows a block's supports, sets its default style and declares its block styles.
type BlockConfig struct {
	Supports json.RawMessage `json:"supports,omitempty"`
	Style    *Style          `json:"style,omitempty"`
	Styles   []Variant       `json:"styles,omitempty"`
}

// Variant is a named block style ("Outline"), one active per block.
type Variant struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Default bool   `json:"default,omitempty"`
	Style   *Style `json:"style,omitempty"`
}

// Renamed maps old breakpoint and token names to new ones.
type Renamed struct {
	Breakpoints map[string]string `json:"breakpoints,omitempty"`
	Tokens      map[string]string `json:"tokens,omitempty"`
}

// Tokens are the theme's presets, by scale, in the order the file gives them.
type Tokens struct {
	Spacing     Scale `json:"spacing"`
	FontSize    Scale `json:"fontSize,omitempty"`
	LineHeight  Scale `json:"lineHeight,omitempty"`
	FontFamily  Scale `json:"fontFamily,omitempty"`
	Color       Scale `json:"color"`
	Radius      Scale `json:"radius,omitempty"`
	BorderWidth Scale `json:"borderWidth,omitempty"`
	Shadow      Scale `json:"shadow,omitempty"`
}

// scales lists the scales with their key in the file, in a fixed order.
func (t *Tokens) scales() []namedScale {
	return []namedScale{
		{"spacing", &t.Spacing}, {"fontSize", &t.FontSize}, {"lineHeight", &t.LineHeight},
		{"fontFamily", &t.FontFamily}, {"color", &t.Color}, {"radius", &t.Radius},
		{"borderWidth", &t.BorderWidth}, {"shadow", &t.Shadow},
	}
}

type namedScale struct {
	key   string
	scale *Scale
}

// Keys lists the names of the scales the theme fills, in the order the file format fixes.
func (t *Tokens) Keys() []string {
	var keys []string
	for _, s := range t.scales() {
		if len(*s.scale) > 0 {
			keys = append(keys, s.key)
		}
	}
	return keys
}

// Scale returns the scale stored under a file key ("spacing", "fontSize"…), or nil.
func (t *Tokens) Scale(key string) Scale {
	for _, s := range t.scales() {
		if s.key == key {
			return *s.scale
		}
	}
	return nil
}

// TokenEntry is one preset: a name, its CSS value and an optional title for the inspector.
type TokenEntry struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Title string `json:"title,omitempty"`
}

// Scale is an ordered list of presets. In the file it is an object; its order is the slider's.
type Scale []TokenEntry

// Has reports whether the scale holds a token.
func (s Scale) Has(name string) bool {
	for _, t := range s {
		if t.Name == name {
			return true
		}
	}
	return false
}

// UnmarshalJSON reads the object while keeping the order of its keys.
func (s *Scale) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		return err
	}
	*s = nil
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		entry := TokenEntry{Name: fmt.Sprint(key)}
		if json.Unmarshal(raw, &entry.Value) != nil {
			var long struct {
				Value string `json:"value"`
				Title string `json:"title"`
			}
			if err := json.Unmarshal(raw, &long); err != nil {
				return fmt.Errorf("token %s: %w", entry.Name, err)
			}
			entry.Value, entry.Title = long.Value, long.Title
		}
		*s = append(*s, entry)
	}
	return nil
}

// MarshalJSON writes the scale back as an object in its order, with titles when present.
func (s Scale) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, t := range s {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, _ := json.Marshal(t.Name)
		var value []byte
		if t.Title == "" {
			value, _ = json.Marshal(t.Value)
		} else {
			value, _ = json.Marshal(struct {
				Value string `json:"value"`
				Title string `json:"title"`
			}{t.Value, t.Title})
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// SupportsOf returns a block's effective supports for this theme, or nil for an unknown block.
func (c *Config) SupportsOf(block string) Supports { return c.supports[block] }

// IsResponsive reports whether a feature may take a value per breakpoint in this theme.
func (c *Config) IsResponsive(f Feature) bool {
	for _, r := range c.Responsive {
		if r == string(f) || len(f) > len(r) && string(f[:len(r)+1]) == r+"." {
			return true
		}
	}
	return false
}

// Breakpoint returns a breakpoint by name.
func (c *Config) Breakpoint(name string) (Breakpoint, bool) {
	for _, b := range c.Breakpoints {
		if b.Name == name {
			return b, true
		}
	}
	return Breakpoint{}, false
}
