package styles

import (
	"fmt"
	"io/fs"
	"path"

	"github.com/rubrel/rubrel/core/blocks/schemas"
)

// ReadCoreBlocks reads the supports of every block of the core into the map: the core block schemas
// and the editor's own text nodes. Everything that loads a theme's styles starts with it.
func ReadCoreBlocks(into map[string]Supports) error {
	if err := ReadBlocks(schemas.FS, ".", into); err != nil {
		return err
	}
	return ReadBlocks(schemas.FS, "native", into)
}

// ReadBlocks reads the supports of every block schema (*.schema.json) in a directory of fsys, keyed by
// block name. A name declared twice is an error, as two blocks cannot share a node type.
func ReadBlocks(fsys fs.FS, dir string, into map[string]Supports) error {
	names, err := fs.Glob(fsys, path.Join(dir, "*.schema.json"))
	if err != nil {
		return err
	}
	for _, file := range names {
		raw, err := fs.ReadFile(fsys, file)
		if err != nil {
			return err
		}
		name, supports, err := BlockSupports(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if _, taken := into[name]; taken {
			return fmt.Errorf("%s: block %q is declared twice", file, name)
		}
		into[name] = supports
	}
	return nil
}
