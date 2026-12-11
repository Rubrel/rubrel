// Package schemas embeds the JSON Schemas of the core blocks (ADR 0037), so that Go reads the same
// files the admin imports at build time.
package schemas

import "embed"

// FS holds every core block schema, named <block>.schema.json.
//
//go:embed *.schema.json
var FS embed.FS
