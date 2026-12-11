package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// Unit and security tests of the media library service (F-MED-01, F-MED-03, ADR 0026), on the
// in-memory repository and a LocalStorage in a temporary directory.

// webp1x1 is a 1×1 lossless WebP image (RIFF header, VP8L chunk).
var webp1x1 = []byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00")

// encoders write a test image in each format the tests need.
var encoders = map[string]func(io.Writer, image.Image) error{
	"png":  png.Encode,
	"jpeg": func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) },
	"gif":  func(w io.Writer, m image.Image) error { return gif.Encode(w, m, nil) },
}

func encoded(t *testing.T, format string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	if err := encoders[format](&buf, img); err != nil {
		t.Fatalf("encode: %v", err)
	}
	return buf.Bytes()
}

func pngImage(t *testing.T, w, h int) []byte { return encoded(t, "png", w, h) }

type fixture struct {
	svc  *Service
	repo *MemoryRepository
	dir  string
}

func newFixture(t *testing.T, limits Limits) fixture {
	t.Helper()
	dir := t.TempDir()
	store, err := NewLocalStorage(dir)
	if err != nil {
		t.Fatalf("NewLocalStorage() = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	repo := NewMemoryRepository()
	svc, err := NewService(repo, store, limits)
	if err != nil {
		t.Fatalf("NewService() = %v", err)
	}
	return fixture{svc: svc, repo: repo, dir: dir}
}

func upload(name string, content []byte) Upload {
	return Upload{Filename: name, Size: int64(len(content)), UploadedBy: "user-1", Open: opener(content)}
}

func opener(content []byte) func(context.Context) (io.ReadCloser, error) {
	return func(context.Context) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(content)), nil }
}

// storedFiles lists the regular files under the storage directory.
func storedFiles(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatalf("WalkDir() = %v", err)
	}
	return files
}

func TestIngestSniffsTheTypeFromTheContent(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	cases := map[string]struct {
		name          string
		content       []byte
		mimeType      string
		width, height int
	}{
		"png":                   {"photo.png", pngImage(t, 40, 30), "image/png", 40, 30},
		"jpeg named as png":     {"photo.png", encoded(t, "jpeg", 16, 8), "image/jpeg", 16, 8},
		"gif":                   {"anim.gif", encoded(t, "gif", 3, 2), "image/gif", 3, 2},
		"webp":                  {"photo.webp", webp1x1, "image/webp", 1, 1},
		"pdf named as jpeg":     {"report.jpg", []byte("%PDF-1.7\n%âãÏÓ\n1 0 obj\n"), "application/pdf", 0, 0},
		"mp4 without extension": {"clip", []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), "video/mp4", 0, 0},
	}
	for name, tc := range cases {
		a, err := f.svc.Ingest(t.Context(), upload(tc.name, tc.content))
		if err != nil {
			t.Errorf("%s: Ingest() = %v", name, err)
			continue
		}
		sum := sha256.Sum256(tc.content)
		if a.MIMEType != tc.mimeType || a.Width != tc.width || a.Height != tc.height || a.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: asset = %+v, want %s %d×%d with the content's digest", name, a, tc.mimeType, tc.width, tc.height)
		}
		if a.ID == "" || a.Library != DefaultLibrary || a.UploadedBy != "user-1" || a.Filename != tc.name {
			t.Errorf("%s: asset = %+v, want an ID, the default library, the uploader and the filename", name, a)
		}
		if want := (tc.width > 0); a.IsImage() != want || (want && a.FocalPoint != Center) {
			t.Errorf("%s: IsImage() = %v, focal point %+v", name, a.IsImage(), a.FocalPoint)
		}
		if got := original(t, f.svc, a.ID); !bytes.Equal(got, tc.content) {
			t.Errorf("%s: stored original differs from the upload", name)
		}
	}
}

func original(t *testing.T, svc *Service, id string) []byte {
	t.Helper()
	r, err := svc.Open(t.Context(), id)
	if err != nil {
		t.Fatalf("Open() = %v", err)
	}
	defer func() { _ = r.Close() }()
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll() = %v", err)
	}
	return got
}

func TestIngestRefusesFilesOutsideThePolicy(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxSize = 1 << 20
	limits.MaxPixels = 100 * 100
	f := newFixture(t, limits)
	small := pngImage(t, 2, 2)
	corrupt := append([]byte(nil), small[:20]...) // PNG signature, truncated header
	cases := map[string]struct {
		upload Upload
		want   error
	}{
		"empty":              {upload("a.png", nil), ErrInvalid},
		"announced too big":  {Upload{Filename: "a.png", Size: limits.MaxSize + 1, Open: opener(small)}, ErrTooLarge},
		"too many pixels":    {upload("big.png", pngImage(t, 101, 100)), ErrTooLarge},
		"svg":                {upload("logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`)), ErrUnsupportedType},
		"svg with prolog":    {upload("logo.png", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)), ErrUnsupportedType},
		"html named as jpeg": {upload("photo.jpg", []byte("<!DOCTYPE html><html><script>alert(1)</script></html>")), ErrUnsupportedType},
		"executable":         {upload("photo.png", []byte("\x7fELF\x02\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00")), ErrUnsupportedType},
		"corrupt png header": {upload("photo.png", corrupt), ErrInvalid},
		"longer than announced": {
			Upload{Filename: "a.png", Size: int64(len(small)) - 1, Open: opener(small)}, ErrInvalid,
		},
		"shorter than announced": {
			Upload{Filename: "a.png", Size: int64(len(small)) + 10, Open: opener(small)}, ErrInvalid,
		},
	}
	for name, tc := range cases {
		if _, err := f.svc.Ingest(t.Context(), tc.upload); !errors.Is(err, tc.want) {
			t.Errorf("%s: Ingest() = %v, want %v", name, err, tc.want)
		}
	}
	if files := storedFiles(t, f.dir); len(files) != 0 {
		t.Fatalf("refused uploads left files in the storage: %v", files)
	}
	if all, _ := f.svc.Assets(t.Context()); len(all) != 0 {
		t.Fatalf("refused uploads left records: %+v", all)
	}
}

func TestIngestReportsUnreadableContent(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	boom := errors.New("staging unavailable")
	failing := Upload{Filename: "a.png", Size: 10, Open: func(context.Context) (io.ReadCloser, error) { return nil, boom }}
	if _, err := f.svc.Ingest(t.Context(), failing); !errors.Is(err, boom) {
		t.Fatalf("Ingest() with a failing source = %v, want %v", err, boom)
	}
	broken := Upload{Filename: "a.png", Size: 10, Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(iotestErrReader{boom}), nil
	}}
	if _, err := f.svc.Ingest(t.Context(), broken); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Ingest() with an unreadable source = %v, want ErrInvalid", err)
	}
	// The second opening (the copy) fails after the sniff succeeded.
	content := pngImage(t, 2, 2)
	opened := 0
	flaky := Upload{Filename: "a.png", Size: int64(len(content)), Open: func(ctx context.Context) (io.ReadCloser, error) {
		if opened++; opened > 1 {
			return nil, boom
		}
		return opener(content)(ctx)
	}}
	if _, err := f.svc.Ingest(t.Context(), flaky); !errors.Is(err, boom) {
		t.Fatalf("Ingest() whose copy cannot open = %v, want %v", err, boom)
	}
}

type iotestErrReader struct{ err error }

func (r iotestErrReader) Read([]byte) (int, error) { return 0, r.err }

// failingRepo refuses to create records, to check that Ingest removes the stored file.
type failingRepo struct {
	*MemoryRepository
	err error
}

func (r failingRepo) Create(context.Context, Asset) (Asset, error) { return Asset{}, r.err }

func TestIngestRemovesTheFileWhenTheRecordFails(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocalStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	boom := errors.New("database down")
	svc, err := NewService(failingRepo{NewMemoryRepository(), boom}, store, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Ingest(t.Context(), upload("a.png", pngImage(t, 2, 2))); !errors.Is(err, boom) {
		t.Fatalf("Ingest() = %v, want %v", err, boom)
	}
	if files := storedFiles(t, dir); len(files) != 0 {
		t.Fatalf("Ingest() left %v without a record", files)
	}
}

func TestNewServiceRefusesUnsafeLimits(t *testing.T) {
	withTypes := func(types ...string) Limits {
		l := DefaultLimits()
		l.AllowedTypes = types
		return l
	}
	cases := map[string]Limits{
		"svg allowed without a sanitiser": withTypes("image/png", "image/svg+xml"),
		"type that cannot be sniffed":     withTypes("image/avif"),
		"no size limit":                   {MaxPixels: 1, AllowedTypes: []string{"image/png"}},
		"no pixel limit":                  {MaxSize: 1, AllowedTypes: []string{"image/png"}},
	}
	for name, limits := range cases {
		if _, err := NewService(NewMemoryRepository(), nil, limits); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: NewService() = %v, want ErrInvalid", name, err)
		}
	}
}

func TestLimitsAllowsIgnoresParameters(t *testing.T) {
	l := DefaultLimits()
	for mimeType, want := range map[string]bool{
		"image/png": true, "image/PNG": true, "image/jpeg; charset=binary": true,
		"image/svg+xml": false, "text/html": false, "": false, "not a type": false,
	} {
		if got := l.Allows(mimeType); got != want {
			t.Errorf("Allows(%q) = %v, want %v", mimeType, got, want)
		}
	}
	if svc, _ := NewService(NewMemoryRepository(), nil, l); svc.Limits().MaxSize != l.MaxSize {
		t.Fatalf("Limits() = %+v, want %+v", svc.Limits(), l)
	}
}

func ingestImage(t *testing.T, f fixture, w, h int) Asset {
	t.Helper()
	a, err := f.svc.Ingest(t.Context(), upload("photo.png", pngImage(t, w, h)))
	if err != nil {
		t.Fatalf("Ingest() = %v", err)
	}
	return a
}

func TestFocalPointStaysInsideTheImage(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	img := ingestImage(t, f, 40, 20)
	doc, err := f.svc.Ingest(t.Context(), upload("doc.pdf", []byte("%PDF-1.4\n")))
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.SetFocalPoint(t.Context(), img.ID, FocalPoint{X: 0.25, Y: 1})
	if err != nil || got.FocalPoint != (FocalPoint{X: 0.25, Y: 1}) {
		t.Fatalf("SetFocalPoint() = %+v, %v", got.FocalPoint, err)
	}
	cases := map[string]struct {
		id    string
		point FocalPoint
		want  error
	}{
		"x below 0":    {img.ID, FocalPoint{X: -0.1, Y: 0.5}, ErrInvalid},
		"y above 1":    {img.ID, FocalPoint{X: 0.5, Y: 1.01}, ErrInvalid},
		"not an image": {doc.ID, Center, ErrInvalid},
		"missing":      {"nope", Center, ErrNotFound},
	}
	for name, tc := range cases {
		if _, err := f.svc.SetFocalPoint(t.Context(), tc.id, tc.point); !errors.Is(err, tc.want) {
			t.Errorf("%s: SetFocalPoint() = %v, want %v", name, err, tc.want)
		}
	}
}

func TestCropsAreNamedAndInsideTheImage(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	img := ingestImage(t, f, 40, 20)
	hero := Rect{X: 10, Y: 0, Width: 30, Height: 20}
	got, err := f.svc.SetCrop(t.Context(), img.ID, "hero", hero)
	if err != nil || got.Crops["hero"] != hero {
		t.Fatalf("SetCrop() = %+v, %v", got.Crops, err)
	}
	cases := map[string]struct {
		name string
		rect Rect
	}{
		"name with capitals":   {"Hero", hero},
		"name with a slash":    {"a/b", hero},
		"empty name":           {"", hero},
		"negative origin":      {"c", Rect{X: -1, Y: 0, Width: 5, Height: 5}},
		"zero width":           {"c", Rect{Width: 0, Height: 5}},
		"past the right edge":  {"c", Rect{X: 30, Y: 0, Width: 11, Height: 5}},
		"past the bottom edge": {"c", Rect{X: 0, Y: 10, Width: 5, Height: 11}},
	}
	for name, tc := range cases {
		if _, err := f.svc.SetCrop(t.Context(), img.ID, tc.name, tc.rect); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: SetCrop() = %v, want ErrInvalid", name, err)
		}
	}
	doc, _ := f.svc.Ingest(t.Context(), upload("doc.pdf", []byte("%PDF-1.4\n")))
	if _, err := f.svc.SetCrop(t.Context(), doc.ID, "hero", Rect{Width: 1, Height: 1}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("SetCrop() on a PDF = %v, want ErrInvalid", err)
	}
	if got, err := f.svc.RemoveCrop(t.Context(), img.ID, "hero"); err != nil || len(got.Crops) != 0 {
		t.Fatalf("RemoveCrop() = %+v, %v", got.Crops, err)
	}
	if _, err := f.svc.RemoveCrop(t.Context(), img.ID, "hero"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RemoveCrop() twice = %v, want ErrNotFound", err)
	}
}

func TestAltText(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	img := ingestImage(t, f, 2, 2)
	if got, err := f.svc.SetAlt(t.Context(), img.ID, "A red pixel on white"); err != nil || got.Alt != "A red pixel on white" {
		t.Fatalf("SetAlt() = %q, %v", got.Alt, err)
	}
	for name, alt := range map[string]string{"too long": string(bytes.Repeat([]byte("é"), maxAltLength+1)), "invalid UTF-8": "\xff"} {
		if _, err := f.svc.SetAlt(t.Context(), img.ID, alt); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: SetAlt() = %v, want ErrInvalid", name, err)
		}
	}
}

func TestAssetsAndDelete(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	first := ingestImage(t, f, 2, 2)
	second := ingestImage(t, f, 3, 3)
	all, err := f.svc.Assets(t.Context())
	if err != nil || len(all) != 2 || all[0].ID != second.ID || all[1].ID != first.ID {
		t.Fatalf("Assets() = %+v, %v; want newest first", all, err)
	}
	if err := f.svc.Delete(t.Context(), first.ID); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
	if _, err := f.svc.Asset(t.Context(), first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Asset() after Delete() = %v, want ErrNotFound", err)
	}
	if files := storedFiles(t, f.dir); len(files) != 1 {
		t.Fatalf("storage after Delete() = %v, want only the second original", files)
	}
	if err := f.svc.Delete(t.Context(), first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete() twice = %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Open(t.Context(), first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open() after Delete() = %v, want ErrNotFound", err)
	}
}

func TestDeleteReportsARepositoryFailure(t *testing.T) {
	boom := errors.New("database down")
	repo := deleteFailingRepo{NewMemoryRepository(), boom}
	svc, _ := NewService(repo, nil, DefaultLimits())
	a, _ := repo.Create(t.Context(), Asset{StorageKey: "originals/x.png"})
	if err := svc.Delete(t.Context(), a.ID); !errors.Is(err, boom) {
		t.Fatalf("Delete() = %v, want %v", err, boom)
	}
}

type deleteFailingRepo struct {
	*MemoryRepository
	err error
}

func (r deleteFailingRepo) Delete(context.Context, string) error { return r.err }

func TestMemoryRepositoryDoesNotShareMaps(t *testing.T) {
	repo := NewMemoryRepository()
	crops := map[string]Rect{"a": {Width: 1, Height: 1}}
	a, _ := repo.Create(t.Context(), Asset{Crops: crops})
	crops["b"] = Rect{}
	a.Crops["c"] = Rect{}
	stored, _ := repo.Asset(t.Context(), a.ID)
	if len(stored.Crops) != 1 {
		t.Fatalf("stored crops = %v, want the caller's later changes ignored", stored.Crops)
	}
	if _, err := repo.Update(t.Context(), Asset{ID: "missing"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update() of a missing asset = %v, want ErrNotFound", err)
	}
}

func TestSanitizeFilename(t *testing.T) {
	long := string(bytes.Repeat([]byte("é"), 200)) // 400 bytes
	cases := map[string]string{
		"photo.jpg":                   "photo.jpg",
		"../../etc/passwd":            "passwd",
		`C:\Users\me\photo.jpg`:       "photo.jpg",
		"/absolute/path/x.png":        "x.png",
		"..":                          "untitled",
		"":                            "untitled",
		"  .hidden.  ":                "hidden",
		"invoice\u202egpj.exe":        "invoicegpj.exe",
		"line\nbreak\x00.png":         "linebreak.png",
		"bad\xffutf8.png":             "badutf8.png",
		"Été 2026 — plage.jpg":        "Été 2026 — plage.jpg",
		long:                          string(bytes.Repeat([]byte("é"), 127)),
		"dir/":                        "untitled",
		"name with spaces inside.pdf": "name with spaces inside.pdf",
	}
	for in, want := range cases {
		if got := SanitizeFilename(in); got != want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}
