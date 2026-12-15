package content

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Locked blocks (F-EDIT-02, ADR 0080). A template may lock a block of its document: the block carries
// attrs.locked, and with it everything inside it. Whoever does not hold templates.manage may neither
// change a locked block, nor remove it, nor move it past another locked block, nor lock or unlock one.
// The editor does not offer any of it; this is what stands when a request does not come from the editor.
//
// Blocks are matched by what they are, not by an identifier: the locked blocks of the stored document
// must be, in document order, the locked blocks of the new one. Creating an entry is not an update: a
// template is applied by creating the entry, and brings its locks with it.

var manageTemplates = capability.Permission{Resource: "templates", Action: capability.Manage}

// canChangeLocks reports whether the caller may change locked blocks. A call that carries no principal
// is the server's own and may.
func canChangeLocks(ctx context.Context) bool {
	p, ok := auth.PrincipalFrom(ctx)
	if !ok {
		return true
	}
	scope, held := p.Scope(manageTemplates)
	return held && scope == permission.All
}

// lockedBlocks lists the locked blocks of every block document among the top-level fields, in the order
// of the fields' names and then of the documents.
func lockedBlocks(data json.RawMessage) []string {
	fields := object(data)
	var locked []string
	for _, name := range sortedKeys(fields) {
		doc, ok := decodeExact(fields[name])
		if !ok {
			continue
		}
		if node, isNode := doc.(map[string]any); isNode && node["type"] == "doc" {
			locked = collectLocked(locked, node)
		}
	}
	return locked
}

// collectLocked appends the locked nodes under node, outermost first; what is inside a locked node is
// part of it.
func collectLocked(into []string, node map[string]any) []string {
	if attrs, ok := node["attrs"].(map[string]any); ok && attrs["locked"] == true {
		raw, _ := json.Marshal(node) // decoded values always encode, with sorted keys
		return append(into, string(raw))
	}
	children, _ := node["content"].([]any)
	for _, child := range children {
		if c, ok := child.(map[string]any); ok {
			into = collectLocked(into, c)
		}
	}
	return into
}

// checkLocks refuses a write that changes the locked blocks of the stored entry.
func checkLocks(ctx context.Context, stored, next json.RawMessage) error {
	if canChangeLocks(ctx) {
		return nil
	}
	if !slices.Equal(lockedBlocks(stored), lockedBlocks(next)) {
		return fmt.Errorf("%w: a template locks blocks of this entry: they cannot be changed, moved or removed", ErrForbidden)
	}
	return nil
}
