package help

import (
	"context"
	"slices"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/model"
)

// FromContent derives the help of collections and fields from the content service: the collections the
// caller may read, with the fields of their current schema.
func FromContent(c *content.Service) Schema { return fromContent{c} }

type fromContent struct{ c *content.Service }

func (f fromContent) Collections(ctx context.Context, by auth.Session) ([]Collection, error) {
	all, err := f.c.Collections(ctx)
	if err != nil {
		return nil, err
	}
	var out []Collection
	for _, c := range all {
		if !by.Principal.Allows(capability.Permission{Resource: "entries", Qualifier: c.Handle, Action: capability.Read}) {
			continue
		}
		schema, err := f.c.CurrentSchema(ctx, c.Handle)
		if err != nil {
			return nil, err
		}
		col := Collection{Handle: c.Handle}
		seen := map[string]bool{}
		for _, b := range model.Expanded(schema.Schema).Blueprints {
			col.Fields = appendFields(col.Fields, seen, "", b.Fields)
		}
		out = append(out, col)
	}
	return out, nil
}

// appendFields lists fields and the fields inside groups and repeaters, once each across blueprints.
func appendFields(into []Field, seen map[string]bool, prefix string, fields []model.Field) []Field {
	for _, field := range fields {
		if field.Key == "" {
			continue
		}
		path := prefix + field.Key
		if !seen[path] {
			seen[path] = true
			into = append(into, Field{Path: path, Help: field.Help})
		}
		into = appendFields(into, seen, path+".", field.Fields)
	}
	return slices.Clip(into)
}
