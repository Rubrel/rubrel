package tus

import (
	"errors"
	"io/fs"
	"os"
	"time"
)

// Sweep removes what unfinished uploads left in a staging directory: files not written to since
// before. A client that comes back later starts again from the beginning.
func Sweep(stagingDir string, before time.Time) error {
	root, err := os.OpenRoot(stagingDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	var failed []error
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && info.Mode().IsRegular() && info.ModTime().Before(before) {
			failed = append(failed, root.Remove(e.Name()))
		}
	}
	return errors.Join(failed...)
}
