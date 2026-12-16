package wpimport

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/model"
	"github.com/rubrel/rubrel/core/richtext"
)

func sortedGapKeys(m map[string]int) []string { return slices.Sorted(maps.Keys(m)) }

func sortedKeysOf[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// convertField makes the value of a WordPress custom field fit the field of a collection. A value that
// does not fit comes back with the reason, and is not written: the entry keeps its other fields.
func (j *job) convertField(f model.Field, value any) (any, string) {
	switch f.Type {
	case model.Text, model.Textarea:
		s := scalarString(value)
		if s == "" && value != "" {
			return nil, "a list or an object does not fit a text field"
		}
		if f.MaxLength != nil && len([]rune(s)) > *f.MaxLength {
			return nil, fmt.Sprintf("the text is longer than the %d characters allowed", *f.MaxLength)
		}
		return s, ""
	case model.Number:
		n, err := toNumber(value)
		if err != nil || f.Integer && n != float64(int64(n)) {
			return nil, "it is not a number the field accepts"
		}
		return n, ""
	case model.Boolean:
		return boolValue(value)
	case model.Date:
		return dayValue(value, time.DateOnly)
	case model.DateTime:
		return dayValue(value, "2006-01-02T15:04:05Z")
	case model.Select:
		s := scalarString(value)
		if f.Multiple || !slices.ContainsFunc(f.Options, func(o model.Option) bool { return o.Value == s }) {
			return nil, "it is not one of the choices of the field"
		}
		return s, ""
	case model.Media:
		return j.mediaField(f, value)
	case model.Link:
		return linkValue(value)
	case model.JSON, model.Custom:
		return jsonValue(value), ""
	}
	return nil, fmt.Sprintf("a %s field has no equivalent for what WordPress held", f.Type)
}

func boolValue(value any) (any, string) {
	switch v := value.(type) {
	case bool:
		return v, ""
	case float64:
		return v != 0, ""
	case string:
		return slices.Contains([]string{"1", "true", "on", "yes"}, strings.ToLower(v)), ""
	}
	return nil, "it is not a yes or no"
}

func dayValue(value any, layout string) (any, string) {
	t, ok := parseDay(scalarString(value))
	if !ok {
		return nil, "it is not a date"
	}
	return t.Format(layout), ""
}

// jsonValue reads a text that holds JSON; anything else stays as it is.
func jsonValue(value any) any {
	if s, ok := value.(string); ok && (strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")) {
		var parsed any
		if json.Unmarshal([]byte(s), &parsed) == nil {
			return parsed
		}
	}
	return value
}

func scalarString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

func toNumber(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case string:
		return strconv.ParseFloat(strings.TrimSpace(x), 64)
	}
	return 0, fmt.Errorf("not a number")
}

// parseDay reads the dates ACF writes: 20240131, 2024-01-31, 2024-01-31 10:00:00.
func parseDay(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"20060102", time.DateOnly, "2006-01-02 15:04:05", "2006-01-02T15:04:05", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// mediaField turns the ID of an attachment, or the list of them, into the asset of the library.
func (j *job) mediaField(f model.Field, value any) (any, string) {
	list, isList := value.([]any)
	switch {
	case isList && f.Multiple:
		var ids []string
		for _, v := range list {
			id, why := j.oneFile(v)
			if why != "" {
				return nil, why
			}
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		return ids, ""
	case f.Multiple:
		return nil, "a list of files is expected"
	}
	id, why := j.oneFile(value)
	if why != "" {
		return nil, why
	}
	return id, ""
}

// oneFile brings in the file a value names and gives its asset.
func (j *job) oneFile(v any) (string, string) {
	ref := mediaRefOf(v)
	if ref.ID == "" && ref.URL == "" {
		return "", "it does not name a file"
	}
	a, ok := j.resolveMedia(ref)
	if !ok {
		return "", "the file was not imported"
	}
	return a.ID, ""
}

// mediaRefOf reads the file an ACF value names: an ID, an address or ACF's image array.
func mediaRefOf(v any) MediaRef {
	var ref MediaRef
	switch x := v.(type) {
	case map[string]any: // {"ID": 12, "url": "..."}
		if id, ok := x["ID"].(float64); ok {
			ref.ID = strconv.Itoa(int(id))
		}
		ref.URL, _ = x["url"].(string)
	case float64:
		ref.ID = strconv.Itoa(int(x))
	case string:
		if _, err := strconv.Atoi(x); err == nil {
			ref.ID = x
		} else {
			ref.URL = x
		}
	}
	return ref
}

// linkValue reads ACF's link, {"url", "title"}, or a bare address.
func linkValue(value any) (any, string) {
	var address, label string
	switch x := value.(type) {
	case string:
		address = x
	case map[string]any:
		address, _ = x["url"].(string)
		label, _ = x["title"].(string)
	}
	href, ok := richtext.SafeURL(address)
	if !ok || strings.HasPrefix(href, "//") {
		return nil, "the address is not one a link may point to"
	}
	out := map[string]any{"url": href}
	if label != "" {
		out["label"] = truncate(label, 200)
	}
	return out, ""
}
