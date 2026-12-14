package validation

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// Alternatives refuses entry data holding an image with neither an alternative text nor the mark that
// it is decorative (F-MED-03, WCAG 1.1.1, ADR 0049): what publication checks, on every surface. The
// error is an *Error pointing at each such image under /data, or nil.
func Alternatives(data json.RawMessage) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return nil // not an object: nothing that holds a document
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	slices.Sort(names)
	var missing []FieldError
	for _, name := range names {
		var doc imageNode
		if json.Unmarshal(fields[name], &doc) == nil && doc.Type == "doc" {
			pointer := "/data/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(name)
			doc.check(pointer, &missing)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return &Error{Fields: missing}
}

type imageNode struct {
	Type    string      `json:"type"`
	Attrs   imageAttrs  `json:"attrs"`
	Content []imageNode `json:"content"`
}

// imageAttrs reads any value: a prop of the wrong type is no alternative.
type imageAttrs struct {
	Asset      any `json:"asset"`
	Alt        any `json:"alt"`
	Decorative any `json:"decorative"`
}

func (n imageNode) check(pointer string, missing *[]FieldError) {
	if n.Type == "image" {
		asset, _ := n.Attrs.Asset.(string)
		alt, _ := n.Attrs.Alt.(string)
		if asset != "" && strings.TrimSpace(alt) == "" && n.Attrs.Decorative != true {
			*missing = append(*missing, FieldError{
				Path: pointer + "/attrs/alt", Code: "required",
				Message: "an image needs an alternative text, or to be marked decorative",
			})
		}
	}
	for i, child := range n.Content {
		child.check(pointer+"/content/"+strconv.Itoa(i), missing)
	}
}
