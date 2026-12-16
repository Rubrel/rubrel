package s3store_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/media/s3store"
	"github.com/rubrel/rubrel/core/media/s3store/s3test"
)

// Spec: F-MED-01, ADR 0083, ADR 0049: the originals and the renditions are in a bucket that no one reaches
// but the server, and the server reads them as it reads the disk.

func open(t *testing.T, change func(*s3store.Config)) *s3store.Store {
	t.Helper()
	cfg := s3test.Config(t)
	if change != nil {
		change(&cfg)
	}
	s, err := s3store.New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func read(t *testing.T, s *s3store.Store, key string) []byte {
	t.Helper()
	r, err := s.Open(t.Context(), key)
	if err != nil {
		t.Fatalf("Open(%s) = %v", key, err)
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Both stores keep the contract of media.Storage: the same keys, the same absences.
var (
	_ media.Storage = (*s3store.Store)(nil)
	_ media.Cache   = (*s3store.Store)(nil)
	_ media.Cache   = (*media.LocalStorage)(nil)
)

func TestRoundTripWithAPrefix(t *testing.T) {
	s := open(t, func(c *s3store.Config) { c.Prefix = "site-a/" })
	ctx := t.Context()
	for name, body := range map[string]io.Reader{
		"originals/bytes.png": bytes.NewReader([]byte("from bytes")), "originals/string.png": strings.NewReader("from a string"),
		"originals/stream.png": io.MultiReader(strings.NewReader("from "), strings.NewReader("a stream")),
	} {
		if err := s.Put(ctx, name, body); err != nil {
			t.Fatalf("Put(%s) = %v", name, err)
		}
	}
	f, err := os.CreateTemp(t.TempDir(), "f")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("from a file"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, "originals/file.png", f); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"originals/bytes.png": "from bytes", "originals/string.png": "from a string",
		"originals/stream.png": "from a stream", "originals/file.png": "from a file"} {
		if got := string(read(t, s, key)); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if err := s.Delete(ctx, "originals/bytes.png"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "originals/bytes.png"); err != nil {
		t.Fatalf("deleting a missing key = %v, want nil", err)
	}
	if _, err := s.Open(ctx, "originals/bytes.png"); !errors.Is(err, media.ErrNotFound) {
		t.Fatalf("Open() of a deleted key = %v, want ErrNotFound", err)
	}
	// What lives under another prefix of the same bucket is not this store's.
	other := open(t, nil)
	if _, err := other.Open(ctx, "originals/string.png"); !errors.Is(err, media.ErrNotFound) {
		t.Fatalf("another bucket serves the file: %v", err)
	}
}

func TestAFileIsReadInRanges(t *testing.T) {
	s := open(t, nil)
	data := make([]byte, 300_000)
	_, _ = rand.Read(data)
	if err := s.Put(t.Context(), "originals/video.mp4", bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	r, err := s.Open(t.Context(), "originals/video.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	seeker, ok := r.(io.ReadSeeker)
	if !ok {
		t.Fatal("a file that cannot seek cannot be served in ranges")
	}
	if size, err := seeker.Seek(0, io.SeekEnd); err != nil || size != int64(len(data)) {
		t.Fatalf("size = %d, %v", size, err)
	}
	if _, err := seeker.Seek(200_000, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 1000)
	if _, err := io.ReadFull(seeker, got); err != nil || !bytes.Equal(got, data[200_000:201_000]) {
		t.Fatalf("a range read = %v", err)
	}
}

// An upload larger than one part goes through the multipart path, and a reader that is no file is taken
// in parts.
func TestALargeFileOfUnknownSize(t *testing.T) {
	s := open(t, nil)
	data := make([]byte, 20<<20+123)
	_, _ = rand.Read(data)
	if err := s.Put(t.Context(), "originals/big.mp4", io.MultiReader(bytes.NewReader(data))); err != nil {
		t.Fatal(err)
	}
	if got := read(t, s, "originals/big.mp4"); !bytes.Equal(got, data) {
		t.Fatalf("read %d bytes back, want %d", len(got), len(data))
	}
}

func TestDeleteAllRemovesAPrefix(t *testing.T) {
	s := open(t, func(c *s3store.Config) { c.Prefix = "p/" })
	ctx := t.Context()
	for _, key := range []string{"renditions/aaa/one.img", "renditions/aaa/two.img", "renditions/aab/three.img"} {
		if err := s.Put(ctx, key, strings.NewReader("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteAll(ctx, "renditions/aaa"); err != nil {
		t.Fatal(err)
	}
	for key, gone := range map[string]bool{"renditions/aaa/one.img": true, "renditions/aaa/two.img": true, "renditions/aab/three.img": false} {
		if _, err := s.Open(ctx, key); errors.Is(err, media.ErrNotFound) != gone {
			t.Errorf("%s: %v, want gone = %v", key, err, gone)
		}
	}
	if err := s.DeleteAll(ctx, "renditions/nothing"); err != nil {
		t.Fatalf("an empty prefix = %v", err)
	}
}

// No key, however crafted, reaches an object the service did not name.
func TestKeysAreChecked(t *testing.T) {
	s := open(t, nil)
	for _, key := range []string{"", "../x", "originals/../x", "/originals/x", "originals//x", "originals/X.png", "originals/a b.png", "originals/x\n.png"} {
		if err := s.Put(t.Context(), key, strings.NewReader("x")); !errors.Is(err, media.ErrInvalid) {
			t.Errorf("Put(%q) = %v", key, err)
		}
		if _, err := s.Open(t.Context(), key); !errors.Is(err, media.ErrInvalid) {
			t.Errorf("Open(%q) = %v", key, err)
		}
		if err := s.Delete(t.Context(), key); !errors.Is(err, media.ErrInvalid) {
			t.Errorf("Delete(%q) = %v", key, err)
		}
		if err := s.DeleteAll(t.Context(), key); !errors.Is(err, media.ErrInvalid) {
			t.Errorf("DeleteAll(%q) = %v", key, err)
		}
	}
}

// The mistakes of an operator are told at start, by what they are, and the keys never appear in an error.
func TestTheConfigurationIsCheckedAtStart(t *testing.T) {
	good := s3test.Config(t)
	s, err := s3store.New(t.Context(), good)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*s3store.Config){
		"no scheme":               func(c *s3store.Config) { c.Endpoint = "localhost:9000" },
		"a path":                  func(c *s3store.Config) { c.Endpoint += "/bucket" },
		"a user":                  func(c *s3store.Config) { c.Endpoint = "http://user:url-password-marker@localhost:9000" },
		"no bucket":               func(c *s3store.Config) { c.Bucket = "" },
		"no secret":               func(c *s3store.Config) { c.SecretKey = "" },
		"no access key":           func(c *s3store.Config) { c.AccessKey = "" },
		"a bad prefix":            func(c *s3store.Config) { c.Prefix = "/x" },
		"a prefix with-out slash": func(c *s3store.Config) { c.Prefix = "x" },
		"bucket missing":          func(c *s3store.Config) { c.Bucket = "rubrel-nope-" + strings.ToLower(rand.Text())[:12] },
		"wrong secret":            func(c *s3store.Config) { c.SecretKey = "not-the-secret-at-all" },
		"nobody there":            func(c *s3store.Config) { c.Endpoint = "http://127.0.0.1:1" },
	} {
		cfg := good
		change(&cfg)
		_, err := s3store.New(t.Context(), cfg)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		for _, secret := range []string{good.SecretKey, "not-the-secret-at-all", "url-password-marker"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: the error shows a secret: %v", name, err)
			}
		}
	}
}

func TestAnotherRegionIsSigned(t *testing.T) {
	s := open(t, func(c *s3store.Config) { c.Region = "eu-west-3" })
	if err := s.Put(t.Context(), "originals/x.png", strings.NewReader("x")); err != nil {
		t.Fatal(err)
	}
}

// A bucket that goes away under a running server makes every call fail by what it is, not panic nor
// report a missing file.
func TestFailuresOfTheServiceAreReported(t *testing.T) {
	cfg := s3test.Config(t)
	s, err := s3store.New(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := minio.New(strings.TrimPrefix(cfg.Endpoint, "http://"), &minio.Options{Creds: credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, "")})
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.RemoveBucket(t.Context(), cfg.Bucket); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := s.Put(ctx, "originals/x.png", strings.NewReader("x")); err == nil || errors.Is(err, media.ErrNotFound) {
		t.Errorf("Put() = %v", err)
	}
	if _, err := s.Open(ctx, "originals/x.png"); err == nil || errors.Is(err, media.ErrNotFound) {
		t.Errorf("Open() = %v: a missing bucket is not a missing file", err)
	}
	if err := s.Delete(ctx, "originals/x.png"); err == nil {
		t.Error("Delete() succeeded")
	}
	if err := s.DeleteAll(ctx, "renditions/x"); err == nil {
		t.Error("DeleteAll() succeeded")
	}
	if err := s.Ping(ctx); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("Ping() = %v", err)
	}
}
