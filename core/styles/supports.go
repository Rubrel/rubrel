package styles

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Feature is one style control a block may support, written as a dotted path
// ("spacing.padding.top", "color.background", "anchor").
type Feature string

// Features lists every feature in the inspector's order (ADR 0042, spec section 1).
var Features = []Feature{
	"spacing.padding.top", "spacing.padding.right", "spacing.padding.bottom", "spacing.padding.left",
	"spacing.margin.top", "spacing.margin.right", "spacing.margin.bottom", "spacing.margin.left",
	"spacing.blockGap",
	"dimensions.minHeight", "dimensions.width",
	"typography.fontSize", "typography.lineHeight", "typography.fontFamily", "typography.letterCase",
	"textAlign",
	"color.text", "color.background", "color.link",
	"border.width", "border.style", "border.color", "border.radius",
	"shadow",
	"align.wide", "align.full",
	"anchor",
	"className",
}

// groups gives, for each key that may be written as true, false or a list, the features it covers.
var groups = map[string][]Feature{}

func init() {
	for _, f := range Features {
		parts := strings.Split(string(f), ".")
		for i := 1; i <= len(parts); i++ {
			key := strings.Join(parts[:i], ".")
			groups[key] = append(groups[key], f)
		}
	}
}

// Supports is the set of features a block takes.
type Supports map[Feature]bool

// Has reports whether the block takes the feature.
func (s Supports) Has(f Feature) bool { return s[f] }

// List returns the supported features in the inspector's order.
func (s Supports) List() []Feature {
	var out []Feature
	for _, f := range Features {
		if s[f] {
			out = append(out, f)
		}
	}
	return out
}

// ParseSupports reads the "x-rubrel.supports" object of a block schema. Every block takes
// additional CSS classes unless it says "className": false; every other feature is off unless declared.
func ParseSupports(raw json.RawMessage) (Supports, error) {
	settings, err := readSupports(raw)
	if err != nil {
		return nil, err
	}
	supports := Supports{"className": true}
	for f, on := range settings {
		supports[f] = on
	}
	for f, on := range supports {
		if !on {
			delete(supports, f)
		}
	}
	return supports, nil
}

// Narrow applies a theme's "blocks.<name>.supports" object: it may turn features off, never on.
func (s Supports) Narrow(raw json.RawMessage) (Supports, error) {
	settings, err := readSupports(raw)
	if err != nil {
		return nil, err
	}
	out := Supports{}
	for f := range s {
		out[f] = true
	}
	var widened []string
	for f, on := range settings {
		switch {
		case on && !s[f]:
			widened = append(widened, string(f))
		case !on:
			delete(out, f)
		}
	}
	if len(widened) > 0 {
		sort.Strings(widened)
		return nil, fmt.Errorf("a theme may only turn features off; the block does not support %s", strings.Join(widened, ", "))
	}
	return out, nil
}

// readSupports flattens a supports object into explicit feature settings. A key is true, false, a
// list of its sub-keys ("margin": ["top", "bottom"]) or an object of sub-keys.
func readSupports(raw json.RawMessage) (map[Feature]bool, error) {
	settings := map[Feature]bool{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return settings, nil
	}
	return settings, readSupportsKey("", raw, settings)
}

func readSupportsKey(prefix string, raw json.RawMessage, settings map[Feature]bool) error {
	where := prefix
	if where == "" {
		where = "supports"
	}
	var on bool
	if json.Unmarshal(raw, &on) == nil {
		return setGroup(prefix, on, settings)
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		if err := setGroup(prefix, false, settings); err != nil {
			return err
		}
		for _, item := range list {
			if err := setGroup(join(prefix, item), true, settings); err != nil {
				return err
			}
		}
		return nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return fmt.Errorf("%s must be true, false, a list or an object", where)
	}
	for _, key := range sortedKeys(object) {
		if err := readSupportsKey(join(prefix, key), object[key], settings); err != nil {
			return err
		}
	}
	return nil
}

func setGroup(key string, on bool, settings map[Feature]bool) error {
	features, ok := groups[key]
	if !ok {
		return fmt.Errorf("unknown style feature %q", key)
	}
	for _, f := range features {
		settings[f] = on
	}
	return nil
}

func join(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// scaleKeys are the scales a prop may take its choices from (x-rubrel-token).
var scaleKeys = []string{"spacing", "fontSize", "lineHeight", "fontFamily", "color", "radius", "borderWidth", "shadow"}

// checkTokenProps verifies the "x-rubrel-token" keyword of a block's props: it names a scale of the
// theme's styles.json, on a string prop that has no enum of its own (the scale is the enum).
func checkTokenProps(block string, properties map[string]json.RawMessage) error {
	for _, name := range sortedKeys(properties) {
		var prop struct {
			Type  string          `json:"type"`
			Enum  json.RawMessage `json:"enum"`
			Token *string         `json:"x-rubrel-token"`
		}
		if err := json.Unmarshal(properties[name], &prop); err != nil || prop.Token == nil {
			continue
		}
		switch {
		case !slices.Contains(scaleKeys, *prop.Token):
			return fmt.Errorf("block %s: property %s: x-rubrel-token %q is not a scale (%s)", block, name, *prop.Token, strings.Join(scaleKeys, ", "))
		case prop.Type != "string":
			return fmt.Errorf("block %s: property %s: x-rubrel-token needs a string property", block, name)
		case len(prop.Enum) > 0:
			return fmt.Errorf("block %s: property %s: x-rubrel-token replaces the enum, it cannot have both", block, name)
		}
	}
	return nil
}

// BlockSupports reads a block schema and returns its name and supports. A schema without
// "x-rubrel.supports" takes additional CSS classes only.
func BlockSupports(schema []byte) (string, Supports, error) {
	var doc struct {
		Meta struct {
			Name     string          `json:"name"`
			Supports json.RawMessage `json:"supports"`
		} `json:"x-rubrel"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(schema, &doc); err != nil {
		return "", nil, fmt.Errorf("block schema: %w", err)
	}
	if doc.Meta.Name == "" {
		return "", nil, fmt.Errorf("block schema: x-rubrel.name is missing")
	}
	supports, err := ParseSupports(doc.Meta.Supports)
	if err != nil {
		return "", nil, fmt.Errorf("block %s: x-rubrel.supports: %w", doc.Meta.Name, err)
	}
	if err := checkTokenProps(doc.Meta.Name, doc.Properties); err != nil {
		return "", nil, err
	}
	return doc.Meta.Name, supports, nil
}
