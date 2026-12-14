package media

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Security tests of the local storage (ADR 0026): keys are generated, and no key can leave the
// storage directory.

func newStorage(t *testing.T) (*LocalStorage, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := NewLocalStorage(dir)
	if err != nil {
		t.Fatalf("NewLocalStorage() = %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, dir
}

func TestLocalStorageRoundTrip(t *testing.T) {
	s, _ := newStorage(t)
	key := newKey("png")
	if !keyPattern.MatchString(key) || !strings.HasPrefix(key, "originals/") {
		t.Fatalf("newKey() = %q, does not match the key pattern", key)
	}
	if key == newKey("png") {
		t.Fatal("newKey() returned the same key twice")
	}
	if err := s.Put(t.Context(), key, strings.NewReader("content")); err != nil {
		t.Fatalf("Put() = %v", err)
	}
	r, err := s.Open(t.Context(), key)
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	got, _ := io.ReadAll(r)
	_ = r.Close()
	if string(got) != "content" {
		t.Fatalf("Open() content = %q", got)
	}
	if err := s.Delete(t.Context(), key); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
	if err := s.Delete(t.Context(), key); err != nil {
		t.Fatalf("Delete() of a missing key = %v, want nil", err)
	}
	if _, err := s.Open(t.Context(), key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open() after Delete() = %v, want ErrNotFound", err)
	}
}

func TestLocalStorageRefusesKeysOutsideItsDirectory(t *testing.T) {
	s, dir := newStorage(t)
	outside := filepath.Join(filepath.Dir(dir), "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })
	keys := []string{
		"../outside.txt", "originals/../../outside.txt", "/etc/passwd", "originals//x.png",
		"originals/./x.png", "Originals/X.png", "originals/x.png/", "", ".", "..", "originals/x..png",
		`originals\..\x.png`, "originals/x.png\x00",
	}
	for _, key := range keys {
		if err := s.Put(t.Context(), key, strings.NewReader("x")); !errors.Is(err, ErrInvalid) {
			t.Errorf("Put(%q) = %v, want ErrInvalid", key, err)
		}
		if _, err := s.Open(t.Context(), key); !errors.Is(err, ErrInvalid) {
			t.Errorf("Open(%q) = %v, want ErrInvalid", key, err)
		}
		if err := s.Delete(t.Context(), key); !errors.Is(err, ErrInvalid) {
			t.Errorf("Delete(%q) = %v, want ErrInvalid", key, err)
		}
	}
	if got, _ := fs.ReadFile(os.DirFS(filepath.Dir(dir)), "outside.txt"); string(got) != "secret" {
		t.Fatal("a file outside the storage directory changed")
	}
}

func TestLocalStorageRefusesSymlinksOutOfItsDirectory(t *testing.T) {
	s, dir := newStorage(t)
	if err := os.Symlink(filepath.Dir(dir), filepath.Join(dir, "escape")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := s.Put(t.Context(), "escape/planted.txt", strings.NewReader("x")); err == nil {
		t.Fatal("Put() through a symlink leaving the directory succeeded")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "planted.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a file was written outside the storage directory")
	}
}

func TestLocalStoragePutLeavesNothingOnFailure(t *testing.T) {
	s, dir := newStorage(t)
	boom := errors.New("connection reset")
	if err := s.Put(t.Context(), "originals/a.png", iotestErrReader{boom}); !errors.Is(err, boom) {
		t.Fatalf("Put() with a failing reader = %v, want %v", err, boom)
	}
	if files := storedFiles(t, dir); len(files) != 0 {
		t.Fatalf("Put() failure left %v", files)
	}
	// A file where the key's directory should be.
	if err := os.WriteFile(filepath.Join(dir, "blocked"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(t.Context(), "blocked/a.png", strings.NewReader("x")); err == nil {
		t.Fatal("Put() under a regular file succeeded")
	}
	if _, err := s.Open(t.Context(), "blocked/a.png"); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("Open() under a regular file = %v, want a filesystem error", err)
	}
	if err := s.Put(t.Context(), "originals/a.png", strings.NewReader("x")); err != nil {
		t.Fatalf("Put() = %v", err)
	}
	if err := s.Put(t.Context(), "originals/b.png", strings.NewReader("x")); err != nil {
		t.Fatalf("Put() = %v", err)
	}
}

func TestNewLocalStorageNeedsADirectory(t *testing.T) {
	if _, err := NewLocalStorage(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("NewLocalStorage() of a missing directory succeeded")
	}
}

func TestLocalStorageDeletesADirectory(t *testing.T) {
	s, _ := newStorage(t)
	if err := s.Put(t.Context(), "renditions/abc/one.img", strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAll(t.Context(), "renditions/abc"); err != nil {
		t.Fatalf("DeleteAll() = %v", err)
	}
	if _, err := s.Open(t.Context(), "renditions/abc/one.img"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open() after DeleteAll() = %v", err)
	}
	if err := s.DeleteAll(t.Context(), "../outside"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("DeleteAll() outside = %v, want ErrInvalid", err)
	}
}
