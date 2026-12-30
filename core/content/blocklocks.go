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
// Blocks are matched by what they say, not by an identifier or by how they were written: the locked blocks
// of the stored document must be, in document order, the locked blocks of the new one. Two writings of one
// block are the same block: the editor writes every attribute of a node, with a null or false for the ones
// that hold nothing, and an empty block without its content; hand-written JSON leaves them out; and the
// editor gives a block an id the first time it opens it. (A default that is neither empty nor false, left out
// of hand-written JSON, would differ: the shipped templates are written in the editor's form, and a test holds
// them to it.) Creating an entry is not an update: a template is applied by creating the entry, and brings
// its locks with it.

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

// lockedBlocks lists the locked blocks of every block document of an entry's data, those inside groups and
// repeaters included, in the order of the fields' names, of the rows and then of the documents.
func lockedBlocks(data json.RawMessage) []string {
	value, _ := decodeExact(data)
	return lockedWithin(nil, value)
}

// lockedWithin appends the locked blocks of the documents under a value. The other keys of an object that
// says it is a document are looked at too: a group may have a field named "type" that says "doc".
func lockedWithin(into []string, value any) []string {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			into = lockedWithin(into, item)
		}
	case map[string]any:
		if v["type"] == "doc" {
			into = collectLocked(into, v)
		}
		for _, key := range sortedKeys(v) {
			if v["type"] != "doc" || key != "content" {
				into = lockedWithin(into, v[key])
			}
		}
	}
	return into
}

// collectLocked appends the locked nodes under node, outermost first; what is inside a locked node is
// part of it.
func collectLocked(into []string, node map[string]any) []string {
	if attrs, ok := node["attrs"].(map[string]any); ok && attrs["locked"] == true {
		raw, _ := json.Marshal(said(node, false)) // decoded values always encode, with sorted keys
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

// said is a decoded value without what it does not say: the id of a block, and every key that holds
// nothing (null, false, an empty text, object or list).
func said(v any, attrs bool) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, child := range x {
			if attrs && key == "id" {
				continue
			}
			if kept := said(child, key == "attrs"); !nothing(kept) {
				out[key] = kept
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, child := range x {
			out[i] = said(child, false)
		}
		return out
	}
	return v
}

func nothing(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case string:
		return x == ""
	case map[string]any:
		return len(x) == 0
	case []any:
		return len(x) == 0
	}
	return false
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
