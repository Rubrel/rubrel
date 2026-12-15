package wpimport

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Uploads keeps the export files people send until their runs are done. Files live in one directory the
// server owns, under a random name made here: a name from a request never reaches the file system.
type Uploads struct {
	Dir string
	// Max is the largest file kept, in bytes.
	Max int64
	// Now is the clock of Sweep; tests replace it.
	Now func() time.Time
}

var uploadID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ErrTooLarge is a file over the limit.
var ErrTooLarge = errors.New("wpimport: the file is too large")

// Save stores what r holds and returns the name to give back to Open. It reads no more than Max bytes.
func (u *Uploads) Save(r io.Reader) (id string, size int64, err error) {
	if err := os.MkdirAll(u.Dir, 0o700); err != nil {
		return "", 0, err
	}
	raw := make([]byte, 16)
	_, _ = rand.Read(raw) // it never fails
	id = hex.EncodeToString(raw)
	f, err := os.OpenFile(u.path(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // G304: the name is made here from random bytes
	if err != nil {
		return "", 0, err
	}
	size, err = io.Copy(f, io.LimitReader(r, u.Max+1))
	err = errors.Join(err, f.Close())
	switch {
	case err == nil && size > u.Max:
		err = fmt.Errorf("%w: it may hold %d bytes", ErrTooLarge, u.Max)
	case err == nil && size == 0:
		err = fmt.Errorf("%w: the file is empty", ErrInvalid)
	}
	if err != nil {
		return "", 0, errors.Join(err, os.Remove(u.path(id)))
	}
	return id, size, nil
}

func (u *Uploads) path(id string) string { return filepath.Join(u.Dir, id+".xml") }

// Open returns the file saved under id.
func (u *Uploads) Open(id string) (io.ReadCloser, error) {
	if !uploadID.MatchString(id) {
		return nil, fmt.Errorf("%w: there is no such file", ErrInvalid)
	}
	f, err := os.Open(u.path(id)) //nolint:gosec // G304: id is 32 hexadecimal characters, checked above
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: the file is no longer there; send it again", ErrInvalid)
	}
	return f, err
}

// Sweep removes the files older than age, which no run will ask for.
func (u *Uploads) Sweep(age time.Duration) {
	now := time.Now
	if u.Now != nil {
		now = u.Now
	}
	entries, _ := os.ReadDir(u.Dir) // no directory, nothing to sweep
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() && now().Sub(info.ModTime()) > age {
			_ = os.Remove(filepath.Join(u.Dir, e.Name()))
		}
	}
}
