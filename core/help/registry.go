package help

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
)

// Declarer is what a module sees of the registry: it declares the help of what it adds, once, when it
// starts. The core uses it the same way, so a module's help is no second-class citizen.
type Declarer interface {
	Declare(module, locale string, entries map[string]Entry) error
}

// Registry holds the help that code declares, by locale and key. It is safe for concurrent use; the
// zero value is not, use NewRegistry.
type Registry struct {
	mu      sync.RWMutex
	entries map[string]map[string]declared // locale -> key -> entry
}

type declared struct {
	module string
	entry  Entry
}

var _ Declarer = (*Registry)(nil)

// NewRegistry returns a registry that holds nothing.
func NewRegistry() *Registry { return &Registry{entries: map[string]map[string]declared{}} }

// Declare adds the help a module writes for a locale. Nothing is added when one entry is refused: a key
// that does not follow the grammar, an entry that does not pass Check, or a key another module (or the
// core) declared already in this locale.
func (r *Registry) Declare(module, locale string, entries map[string]Entry) error {
	locale, err := NormalizeLocale(locale)
	if err != nil {
		return fmt.Errorf("help of %s: %w", module, err)
	}
	if module == "" {
		return invalid("a module must give its name to declare help")
	}
	checked := make(map[string]Entry, len(entries))
	for key, e := range entries {
		if !ValidKey(key) {
			return invalid("help of %s: %q is not a help key", module, key)
		}
		if checked[key], err = e.Check(); err != nil {
			return fmt.Errorf("help of %s, %s: %w", module, key, err)
		}
		if checked[key].Empty() {
			return invalid("help of %s, %s: it says nothing", module, key)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for key := range checked {
		if had, ok := r.entries[locale][key]; ok {
			return fmt.Errorf("help of %s: %s (%s) is declared by %s already: %w", module, key, locale, had.module, ErrDuplicate)
		}
	}
	if r.entries[locale] == nil {
		r.entries[locale] = map[string]declared{}
	}
	for key, e := range checked {
		r.entries[locale][key] = declared{module, e}
	}
	return nil
}

// Declared returns what a module declared for a key, trying the locale, then its language, then
// English, and the module that wrote it.
func (r *Registry) Declared(locale, key string) (Entry, string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, l := range append(Chain(locale), DefaultLocale) {
		if d, ok := r.entries[l][key]; ok {
			return d.entry, d.module, true
		}
	}
	return Entry{}, "", false
}

// Module returns the module that declared a key, in whichever locale.
func (r *Registry) Module(key string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, locale := range slices.Sorted(maps.Keys(r.entries)) {
		if d, ok := r.entries[locale][key]; ok {
			return d.module
		}
	}
	return ""
}

// Keys returns every key declared in any locale, sorted.
func (r *Registry) Keys() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	seen := map[string]bool{}
	for _, byKey := range r.entries {
		for key := range byKey {
			seen[key] = true
		}
	}
	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

//go:embed catalog/*.json
var shipped embed.FS

// CoreModule is the name the product's own help is declared under.
const CoreModule = "core"

// DeclareCore declares the help the product ships: one file per locale in catalog/, named by the
// locale and holding the entries by key.
func DeclareCore(into Declarer) error { return declareFrom(into, shipped) }

func declareFrom(into Declarer, files fs.FS) error {
	found, err := fs.ReadDir(files, "catalog")
	if err != nil {
		return err
	}
	for _, file := range found {
		name := path.Join("catalog", file.Name())
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		var entries map[string]Entry
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&entries); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := into.Declare(CoreModule, strings.TrimSuffix(file.Name(), ".json"), entries); err != nil {
			return err
		}
	}
	return nil
}

// NewCoreRegistry returns a registry holding the help the product ships. The catalog is embedded and
// a test reads it, so a catalog that does not load is a programming error, not a runtime one.
func NewCoreRegistry() *Registry {
	r := NewRegistry()
	if err := DeclareCore(r); err != nil {
		panic(err)
	}
	return r
}
