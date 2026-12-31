package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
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

// oggPage is the first page of an Ogg file whose stream opens with these bytes.
func oggPage(stream string) []byte {
	return append(append([]byte("OggS\x00\x02"), make([]byte, 22)...), stream+"\x01\x02"...)
}

// mp3 is two layer III frames of a length, with this header.
func mp3(version, rate byte, length int) []byte {
	frame := append([]byte{0xFF, version, rate, 0}, make([]byte, length-4)...)
	return append(frame, frame...)
}

// What only looks like audio or captions is refused (ADR 0102).
func TestIngestRefusesWhatIsNearlyAudioOrCaptions(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	for name, content := range map[string][]byte{
		"one mp3 frame":            mp3(0xFB, 0x90, 417)[:417],
		"frames of a wrong length": append([]byte{0}, mp3(0xFB, 0x90, 417)...),
		"a reserved version":       mp3(0xEB, 0x90, 417),
		"no bit rate":              mp3(0xFB, 0x00, 417),
		"a header cut short":       append(mp3(0xFB, 0x90, 417)[:417], 0xFF, 0xFB),
		"ogg video":                oggPage("\x80theora"),
		"another word":             []byte("WEBVTTX\n"),
		"captions with a NUL":      []byte("WEBVTT\n\x00<script>"),
		"plain text":               []byte("Hello"),
	} {
		if a, err := f.svc.Ingest(t.Context(), upload("x", content)); !errors.Is(err, ErrUnsupportedType) {
			t.Errorf("%s: Ingest() = %+v, %v", name, a.MIMEType, err)
		}
	}
}

func TestAssetsNarrowToWhatAPlayerTakes(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	ids := map[string]string{}
	for kind, content := range map[string][]byte{
		KindVideo: []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"), KindAudio: mp3(0xFB, 0x90, 417), KindCaptions: []byte("WEBVTT\n"),
	} {
		a, err := f.svc.Ingest(t.Context(), upload(kind, content))
		if err != nil {
			t.Fatal(err)
		}
		ids[kind] = a.ID
	}
	for kind, id := range ids {
		page, err := f.svc.Assets(t.Context(), Query{Kind: kind})
		if err != nil || len(page.Assets) != 1 || page.Assets[0].ID != id {
			t.Errorf("%s: %+v, %v", kind, page.Assets, err)
		}
	}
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
		"m4a":                   {"talk.mp4", []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x00\x00mp42isom"), "audio/mp4", 0, 0},
		"opus":                  {"talk.ogg", oggPage("OpusHead"), "audio/ogg", 0, 0},
		"vorbis":                {"talk.ogg", oggPage("\x01vorbis"), "audio/ogg", 0, 0},
		"mp3 with a tag":        {"talk.mp3", []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), "audio/mpeg", 0, 0},
		"mp3 without a tag":     {"talk.mp3", mp3(0xFB, 0x90, 417), "audio/mpeg", 0, 0},
		"mp3 of MPEG 2":         {"talk.mp3", mp3(0xF3, 0x80, 208), "audio/mpeg", 0, 0},
		"mp3 of MPEG 2.5":       {"talk.mp3", mp3(0xE3, 0x80, 417), "audio/mpeg", 0, 0},
		"captions":              {"talk.txt", []byte("WEBVTT\n\n00:00.000 --> 00:01.000\nHello"), "text/vtt", 0, 0},
		"captions with a mark":  {"talk.vtt", []byte("\xEF\xBB\xBFWEBVTT - Talk\n"), "text/vtt", 0, 0},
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
	if all, _ := f.svc.Assets(t.Context(), Query{}); len(all.Assets) != 0 {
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

func (r failingRepo) Create(context.Context, Asset, audit.Event) (Asset, error) {
	return Asset{}, r.err
}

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

func TestDescribeChangesOnlyWhatIsSent(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	img := ingestImage(t, f, 2, 2)
	text := func(v string) *string { return &v }
	got, err := f.svc.Describe(t.Context(), img.ID, Description{Alt: text(" A red pixel on white "), Credit: text("Ada"), License: text("CC BY 4.0"), ExpiresOn: text("2027-01-31")})
	if err != nil || got.Alt != "A red pixel on white" || got.Credit != "Ada" || got.License != "CC BY 4.0" || got.ExpiresOn.Format(time.DateOnly) != "2027-01-31" {
		t.Fatalf("Describe() = %+v, %v", got, err)
	}
	got, err = f.svc.Describe(t.Context(), img.ID, Description{ExpiresOn: text("")})
	if err != nil || got.ExpiresOn != nil || got.Alt != "A red pixel on white" || got.Credit != "Ada" {
		t.Fatalf("Describe() = %+v, %v; want only the expiry cleared", got, err)
	}
	for name, d := range map[string]Description{
		"alt too long":  {Alt: text(strings.Repeat("é", maxAltLength+1))},
		"alt not UTF-8": {Alt: text("\xff")},
		"long credit":   {Credit: text(strings.Repeat("a", maxRightsLength+1))},
		"long license":  {License: text(strings.Repeat("a", maxRightsLength+1))},
		"not a day":     {ExpiresOn: text("next week")},
	} {
		if _, err := f.svc.Describe(t.Context(), img.ID, d); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Describe() = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := f.svc.Describe(t.Context(), "nope", Description{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Describe() of a missing asset = %v", err)
	}
}

func TestAssetsSearchFiltersAndPages(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	first := ingestImage(t, f, 2, 2)
	second := ingestImage(t, f, 3, 3)
	doc, err := f.svc.Ingest(t.Context(), upload("Annual report.pdf", []byte("%PDF-1.4\n")))
	if err != nil {
		t.Fatal(err)
	}
	soon, agency := "2027-01-01", "Agence Mistral"
	if _, err := f.svc.Describe(t.Context(), first.ID, Description{ExpiresOn: &soon, Credit: &agency}); err != nil {
		t.Fatal(err)
	}
	before := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		q    Query
		want []string
	}{
		"everything, newest first": {Query{}, []string{doc.ID, second.ID, first.ID}},
		"by name":                  {Query{Search: "annual"}, []string{doc.ID}},
		"by credit":                {Query{Search: "mistral"}, []string{first.ID}},
		"images":                   {Query{Kind: KindImage}, []string{second.ID, first.ID}},
		"files":                    {Query{Kind: KindFile}, []string{doc.ID}},
		"expiring":                 {Query{ExpiringBefore: &before}, []string{first.ID}},
	}
	ids := func(p Page) []string {
		out := []string{}
		for _, a := range p.Assets {
			out = append(out, a.ID)
		}
		return out
	}
	for name, tc := range cases {
		page, err := f.svc.Assets(t.Context(), tc.q)
		if err != nil || !slices.Equal(ids(page), tc.want) || page.Next != "" {
			t.Errorf("%s: Assets() = %v %q, %v; want %v", name, ids(page), page.Next, err, tc.want)
		}
	}
	page, err := f.svc.Assets(t.Context(), Query{Limit: 2})
	if err != nil || len(page.Assets) != 2 || page.Next == "" {
		t.Fatalf("first page = %v, %v", ids(page), err)
	}
	page, err = f.svc.Assets(t.Context(), Query{Limit: 2, After: page.Next})
	if err != nil || !slices.Equal(ids(page), []string{first.ID}) || page.Next != "" {
		t.Fatalf("second page = %v %q, %v", ids(page), page.Next, err)
	}
	for name, q := range map[string]Query{
		"unknown kind": {Kind: "font"}, "long search": {Search: strings.Repeat("a", maxSearchLength+1)},
		"huge page": {Limit: MaxPageSize + 1}, "negative page": {Limit: -1}, "bad cursor": {After: "%%%"},
		"cursor without an id":  {After: base64.RawURLEncoding.EncodeToString([]byte("2027-01-01T00:00:00Z|"))},
		"cursor without a date": {After: base64.RawURLEncoding.EncodeToString([]byte("yesterday|x"))},
	} {
		if _, err := f.svc.Assets(t.Context(), q); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Assets() = %v, want ErrInvalid", name, err)
		}
	}
}

// ADR 0077: webhooks hear of every file created, changed and deleted, once it is committed.
func TestTheLibraryTellsWhatItDid(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	var did []string
	f.svc.OnAction(func(action, id string) { did = append(did, action+" "+id) })
	a := ingestImage(t, f, 4, 4)
	if _, err := f.svc.SetFocalPoint(t.Context(), a.ID, FocalPoint{X: 0.5, Y: 0.5}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	want := []string{"assets.create " + a.ID, "assets.update " + a.ID, "assets.delete " + a.ID}
	if !slices.Equal(did, want) {
		t.Errorf("told %v, want %v", did, want)
	}
}

func TestDeleteChecksWhereAFileIsUsed(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	var changed []string
	f.svc.OnChange(func(id string) { changed = append(changed, id) })
	first := ingestImage(t, f, 2, 2)
	second := ingestImage(t, f, 3, 3)
	f.repo.Used = map[string][]Usage{second.ID: {{Collection: "articles", EntryID: "e1", Title: "News"}}}
	if err := f.svc.Delete(t.Context(), first.ID); err != nil {
		t.Fatalf("Delete() = %v", err)
	}
	if err := f.svc.Delete(t.Context(), second.ID); !errors.Is(err, ErrInUse) {
		t.Fatalf("Delete() of a used asset = %v, want ErrInUse", err)
	}
	usages, hidden, err := f.svc.Usages(t.Context(), second.ID)
	if err != nil || hidden != 0 || len(usages) != 1 || usages[0].Title != "News" {
		t.Fatalf("Usages() = %+v, %d, %v", usages, hidden, err)
	}
	if err := f.svc.ForceDelete(t.Context(), second.ID); err != nil {
		t.Fatalf("ForceDelete() = %v", err)
	}
	if files := storedFiles(t, f.dir); len(files) != 0 {
		t.Fatalf("storage after deletions = %v", files)
	}
	if !slices.Equal(changed, []string{first.ID, second.ID}) {
		t.Fatalf("changes = %v", changed)
	}
	for _, err := range []error{f.svc.Delete(t.Context(), first.ID), f.svc.ForceDelete(t.Context(), first.ID)} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("deleting twice = %v, want ErrNotFound", err)
		}
	}
	if _, _, err := f.svc.Usages(t.Context(), first.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Usages() of a deleted asset = %v", err)
	}
	if _, err := f.svc.Open(t.Context(), first.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Open() after Delete() = %v", err)
	}
	var actions []string
	for _, e := range f.repo.Events {
		actions = append(actions, e.Action+" "+e.Target+" "+e.Actor.ID)
	}
	want := []string{"assets.create assets/asset-1 system", "assets.create assets/asset-2 system", "assets.delete assets/asset-1 system", "assets.delete assets/asset-2 system"}
	if !slices.Equal(actions, want) {
		t.Fatalf("audit log = %v, want %v", actions, want)
	}
}

// brokenRepo fails the call a test names.
type brokenRepo struct {
	*MemoryRepository
	update, remove, usages error
}

func (r brokenRepo) Update(ctx context.Context, a Asset, e audit.Event) (Asset, error) {
	if r.update != nil {
		return Asset{}, r.update
	}
	return r.MemoryRepository.Update(ctx, a, e)
}

func (r brokenRepo) Delete(ctx context.Context, id string, e audit.Event) error {
	if r.remove != nil {
		return r.remove
	}
	return r.MemoryRepository.Delete(ctx, id, e)
}

func (r brokenRepo) Usages(ctx context.Context, id string) ([]Usage, error) {
	if r.usages != nil {
		return nil, r.usages
	}
	return r.MemoryRepository.Usages(ctx, id)
}

func TestRepositoryFailuresAreReported(t *testing.T) {
	boom := errors.New("database down")
	memory := NewMemoryRepository()
	a, _ := memory.Create(t.Context(), Asset{StorageKey: "originals/x.png", Width: 1, Height: 1}, audit.Event{})
	svc, _ := NewService(brokenRepo{MemoryRepository: memory, update: boom, remove: boom, usages: boom}, nil, DefaultLimits())
	_, _, usagesErr := svc.Usages(t.Context(), a.ID)
	_, updateErr := svc.SetFocalPoint(t.Context(), a.ID, Center)
	for name, err := range map[string]error{
		"usages": usagesErr, "update": updateErr, "delete": svc.Delete(t.Context(), a.ID), "force": svc.ForceDelete(t.Context(), a.ID),
	} {
		if !errors.Is(err, boom) {
			t.Errorf("%s = %v, want %v", name, err, boom)
		}
	}
}

func TestMemoryRepositoryDoesNotShareMaps(t *testing.T) {
	repo := NewMemoryRepository()
	crops := map[string]Rect{"a": {Width: 1, Height: 1}}
	a, _ := repo.Create(t.Context(), Asset{Crops: crops}, audit.Event{})
	crops["b"] = Rect{}
	a.Crops["c"] = Rect{}
	stored, _ := repo.Asset(t.Context(), a.ID)
	if len(stored.Crops) != 1 {
		t.Fatalf("stored crops = %v, want the caller's later changes ignored", stored.Crops)
	}
	if _, err := repo.Update(t.Context(), Asset{ID: "missing"}, audit.Event{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update() of a missing asset = %v, want ErrNotFound", err)
	}
	if err := repo.Delete(t.Context(), "missing", audit.Event{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete() of a missing asset = %v, want ErrNotFound", err)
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

// Spec: F-MED-01, ADR-0049: the public side reads a file and its bytes without a permission, and the
// service's clock is the one given.
func TestPublicReadsAndClock(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	img := ingestImage(t, f, 2, 2)
	a, err := f.svc.Lookup(t.Context(), img.ID)
	if err != nil || a.ID != img.ID {
		t.Fatalf("Lookup() = %+v, %v", a, err)
	}
	r, err := f.svc.Original(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	svc, err := NewService(NewMemoryRepository(), nil, DefaultLimits(), WithClock(func() time.Time { return at }))
	if err != nil || !svc.now().Equal(at) {
		t.Fatalf("WithClock: %v", err)
	}
}

// F-MED-05: the same bytes uploaded twice are both kept, and each says where the other is: at upload,
// when read, and in the list, which can be narrowed to such files.
func TestDuplicatesAreReportedNotRefused(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	ctx := t.Context()
	img := pngImage(t, 4, 4)
	first, err := f.svc.Ingest(ctx, upload("photo.png", img))
	if err != nil || len(first.Duplicates) != 0 {
		t.Fatalf("first Ingest() = %+v, %v; want no duplicate", first, err)
	}
	other, err := f.svc.Ingest(ctx, upload("other.png", pngImage(t, 5, 5)))
	if err != nil || len(other.Duplicates) != 0 {
		t.Fatalf("Ingest(another file) = %+v, %v", other, err)
	}
	again, err := f.svc.Ingest(ctx, upload("photo copy.png", img))
	if err != nil || !slices.Equal(again.Duplicates, []string{first.ID}) {
		t.Fatalf("second Ingest() = %+v, %v; want a duplicate of %s", again, err, first.ID)
	}
	if got, _ := f.svc.Asset(ctx, first.ID); !slices.Equal(got.Duplicates, []string{again.ID}) {
		t.Fatalf("Asset(first).Duplicates = %v, want %s", got.Duplicates, again.ID)
	}
	page, err := f.svc.Assets(ctx, Query{DuplicatesOnly: true})
	if err != nil || len(page.Assets) != 2 || page.Assets[0].ID != again.ID || page.Assets[1].ID != first.ID {
		t.Fatalf("Assets(DuplicatesOnly) = %+v, %v; want the two copies", page.Assets, err)
	}
	if all, _ := f.svc.Assets(ctx, Query{}); len(all.Assets) != 3 {
		t.Fatalf("Assets() = %d, want all three kept", len(all.Assets))
	}
	described, err := f.svc.Describe(ctx, first.ID, Description{Credit: new("Ada")})
	if err != nil || len(described.Duplicates) != 1 {
		t.Fatalf("Describe() lost the duplicates: %+v, %v", described, err)
	}
	// Deleting one copy ends the duplication.
	if err := f.svc.Delete(ctx, again.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.Asset(ctx, first.ID); len(got.Duplicates) != 0 {
		t.Fatalf("Duplicates after deleting the copy = %v", got.Duplicates)
	}
}
