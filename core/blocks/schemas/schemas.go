// Package schemas embeds the JSON Schemas of the core blocks (ADR 0037), so that Go reads the same
// files the admin imports at build time.
package schemas

import "embed"

// FS holds every core block schema, named <block>.schema.json. The "native" folder holds what the
// editor's own nodes (paragraph, heading, lists, quote) declare for block styles: they have no props
// and no node derived from them, only "x-rubrel.supports".
//
//go:embed *.schema.json native/*.schema.json
var FS embed.FS
