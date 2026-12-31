package public

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/media"
)

// Spec: F-MED-01, F-MED-03, ADR-0049: public files are served re-encoded or downloaded, sandboxed.

type fixture struct {
	h     http.Handler
	svc   *media.Service
	cache *media.LocalStorage
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	store, err := media.NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	svc, err := media.NewService(media.NewMemoryRepository(), store, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return fixture{h: NewHandler(svc, store), svc: svc, cache: store}
}

func (f fixture) ingest(t *testing.T, name string, content []byte) media.Asset {
	t.Helper()
	a, err := f.svc.Ingest(t.Context(), media.Upload{Filename: name, Size: int64(len(content)), Open: func(context.Context) (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(content)), nil
	}})
	if err != nil {
		t.Fatalf("Ingest() = %v", err)
	}
	return a
}

func (f fixture) get(method, path string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	return w
}

// halves is opaque, red on the left and blue on the right.
func halves(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{R: 255, A: 255}
			if x >= w/2 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decoded(t *testing.T, w *httptest.ResponseRecorder) (image.Image, string) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d %s", w.Code, w.Body)
	}
	img, format, err := image.Decode(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return img, format
}

func red(c color.Color) bool {
	r, _, b, _ := c.RGBA()
	return r > 0xC000 && b < 0x4000
}

func TestRenditionsAreScaledCroppedAndReencoded(t *testing.T) {
	f := newFixture(t)
	a := f.ingest(t, "photo.png", append(halves(t, 800, 400), []byte("<script>alert(1)</script>")...))
	w := f.get(http.MethodGet, "/media/"+a.ID+"/320/photo.png")
	img, format := decoded(t, w)
	if format != "jpeg" || img.Bounds().Dx() != 320 || img.Bounds().Dy() != 160 || bytes.Contains(w.Body.Bytes(), []byte("<script>")) {
		t.Fatalf("rendition = %s %v", format, img.Bounds())
	}
	for name, want := range map[string]string{
		"Content-Type": "image/jpeg", "X-Content-Type-Options": "nosniff",
		"Content-Security-Policy": "default-src 'none'; sandbox", "Cache-Control": "public, max-age=86400",
	} {
		if got := w.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if again := f.get(http.MethodGet, "/media/"+a.ID+"/320/other-name"); !bytes.Equal(again.Body.Bytes(), w.Body.Bytes()) {
		t.Error("the kept rendition differs")
	}
	// A focal point on the left moves the automatic crop to the red half.
	if _, err := f.svc.SetFocalPoint(t.Context(), a.ID, media.FocalPoint{X: 0, Y: 0.5}); err != nil {
		t.Fatal(err)
	}
	square, _ := decoded(t, f.get(http.MethodGet, "/media/"+a.ID+"/320-square/x"))
	if square.Bounds().Dx() != 320 || square.Bounds().Dy() != 320 || !red(square.At(10, 10)) || !red(square.At(310, 310)) {
		t.Fatalf("square crop = %v, %v", square.Bounds(), square.At(310, 310))
	}
	if head := f.get(http.MethodHead, "/media/"+a.ID+"/320/x"); head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatalf("HEAD = %d with %d bytes", head.Code, head.Body.Len())
	}
}

func TestTransparencyStaysPNG(t *testing.T) {
	f := newFixture(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	a := f.ingest(t, "clear.png", buf.Bytes())
	if _, format := decoded(t, f.get(http.MethodGet, "/media/"+a.ID+"/4/x")); format != "png" {
		t.Fatalf("format = %s, want png", format)
	}
}

func TestOrientationsTurnThePicture(t *testing.T) {
	// 2×1, red then blue: where the red pixel lands, per EXIF orientation.
	source := image.NewRGBA(image.Rect(0, 0, 2, 1))
	source.Set(0, 0, color.RGBA{R: 255, A: 255})
	source.Set(1, 0, color.RGBA{B: 255, A: 255})
	for orientation, want := range map[int]image.Point{
		1: {0, 0}, 2: {1, 0}, 3: {1, 0}, 4: {0, 0}, 5: {0, 0}, 6: {0, 0}, 7: {0, 1}, 8: {0, 1}, 99: {0, 0},
	} {
		got := orient(source, orientation)
		wantBounds := image.Rect(0, 0, 2, 1)
		if orientation >= 5 && orientation <= 8 {
			wantBounds = image.Rect(0, 0, 1, 2)
		}
		if got.Bounds() != wantBounds || !red(got.At(want.X, want.Y)) {
			t.Errorf("orientation %d: bounds %v, red not at %v", orientation, got.Bounds(), want)
		}
	}
}

// sideways is a JPEG whose EXIF says to turn it a quarter clockwise, with a GPS-like marker.
func sideways(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 40, 20)), nil); err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	tiff := le.AppendUint32([]byte("II*\x00"), 8)
	tiff = le.AppendUint16(tiff, 1)      // one entry
	tiff = le.AppendUint16(tiff, 0x0112) // orientation
	tiff = le.AppendUint16(tiff, 3)
	tiff = le.AppendUint32(tiff, 1)
	tiff = le.AppendUint32(tiff, 6)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	payload = append(payload, []byte("SECRET-LOCATION")...)
	// The segment is under 256 bytes: its length fits the low byte.
	segment := []byte{0xFF, 0xE1, 0, byte((len(payload) + 2) & 0xff)}
	return append(append([]byte{0xFF, 0xD8}, append(segment, payload...)...), buf.Bytes()[2:]...)
}

func TestExifIsAppliedThenDropped(t *testing.T) {
	f := newFixture(t)
	a := f.ingest(t, "phone.jpg", sideways(t))
	w := f.get(http.MethodGet, "/media/"+a.ID+"/20/x")
	img, _ := decoded(t, w)
	if img.Bounds().Dx() != 20 || img.Bounds().Dy() != 40 || bytes.Contains(w.Body.Bytes(), []byte("SECRET-LOCATION")) {
		t.Fatalf("rendition %v keeps the camera's data or ignores its orientation", img.Bounds())
	}
}

func TestFilesAreDownloadedAndImagesNeverAreSentAsUploaded(t *testing.T) {
	f := newFixture(t)
	pdf := f.ingest(t, "report \"final\".pdf", []byte("%PDF-1.7\n<script>"))
	video := f.ingest(t, "clip.mp4", []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom"))
	photo := f.ingest(t, "a.png", halves(t, 4, 4))
	w := f.get(http.MethodGet, "/media/"+pdf.ID+"/file/x")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment; filename=") ||
		w.Header().Get("Content-Security-Policy") != "default-src 'none'; sandbox" || w.Body.String() != "%PDF-1.7\n<script>" {
		t.Fatalf("pdf = %d %v %q", w.Code, w.Header(), w.Body)
	}
	part := f.get(http.MethodGet, "/media/"+video.ID+"/file/x", "Range", "bytes=4-7")
	if part.Code != http.StatusPartialContent || part.Body.String() != "ftyp" || !strings.HasPrefix(part.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("video range = %d %q", part.Code, part.Body)
	}
	// A player reads captions from the media origin; a document stays out of other sites' reach.
	captions := f.ingest(t, "clip.vtt", []byte("WEBVTT\n"))
	for id, want := range map[string]string{video.ID: "*", captions.ID: "*", pdf.ID: ""} {
		if got := f.get(http.MethodGet, "/media/"+id+"/file/x").Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("%s: Access-Control-Allow-Origin = %q, want %q", id, got, want)
		}
	}
	for name, target := range map[string]string{
		"the bytes of an image": "/media/" + photo.ID + "/file/a.png",
		"an arbitrary width":    "/media/" + photo.ID + "/3/x",
		"a padded width":        "/media/" + photo.ID + "/04/x",
		"an unknown format":     "/media/" + photo.ID + "/4-banner/x",
		"not a width":           "/media/" + photo.ID + "/big/x",
		"a rendition of a file": "/media/" + pdf.ID + "/320/x",
		"an unknown asset":      "/media/nope/320/x",
		"a short path":          "/media/" + photo.ID,
		"a long path":           "/media/" + photo.ID + "/4/x/y",
	} {
		if w := f.get(http.MethodGet, target); w.Code != http.StatusNotFound {
			t.Errorf("%s: %s = %d, want 404", name, target, w.Code)
		}
	}
	if w := f.get(http.MethodPost, "/media/"+photo.ID+"/4/x"); w.Code != http.StatusNotFound {
		t.Errorf("POST = %d, want 404", w.Code)
	}
}

// stubbed serves one asset whose original is what the test says.
type stubbed struct {
	asset    media.Asset
	lookup   error
	original func() (io.ReadCloser, error)
}

func (s stubbed) Lookup(context.Context, string) (media.Asset, error) { return s.asset, s.lookup }
func (s stubbed) Original(context.Context, media.Asset) (io.ReadCloser, error) {
	return s.original()
}

func TestFailuresSayNothing(t *testing.T) {
	cache := newFixture(t).cache
	broken := func() (io.ReadCloser, error) { return nil, errors.New("bucket /srv/secret") }
	image := media.Asset{ID: "i", Width: 4, Height: 4}
	doc := media.Asset{ID: "d", MIMEType: "application/pdf", Size: 3}
	for name, tc := range map[string]struct {
		assets stubbed
		path   string
	}{
		"lookup":         {stubbed{lookup: errors.New("database /srv/secret")}, "/media/i/4/x"},
		"image original": {stubbed{asset: image, original: broken}, "/media/i/4/x"},
		"file original":  {stubbed{asset: doc, original: broken}, "/media/d/file/x"},
		"unreadable image": {stubbed{asset: image, original: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("not an image /srv/secret")), nil
		}}, "/media/i/4/x"},
	} {
		w := httptest.NewRecorder()
		NewHandler(tc.assets, cache).ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s: %d %q, want a bare 500", name, w.Code, w.Body)
		}
	}
	// A storage without seeking still sends the file, and only its head for HEAD.
	plain := stubbed{asset: doc, original: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("abc")), nil }}
	for method, want := range map[string]string{http.MethodGet: "abc", http.MethodHead: ""} {
		w := httptest.NewRecorder()
		NewHandler(plain, cache).ServeHTTP(w, httptest.NewRequest(method, "/media/d/file/x", nil))
		if w.Code != http.StatusOK || w.Body.String() != want || w.Header().Get("Content-Length") != "3" {
			t.Errorf("%s = %d %q %v", method, w.Code, w.Body, w.Header())
		}
	}
	// A caller who goes away while waiting for a decoder is not served.
	h := &handler{assets: plain, cache: cache, slots: make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h.render(ctx, image, 4, "", "renditions/i/x.img"); !errors.Is(err, context.Canceled) {
		t.Errorf("render() = %v, want context.Canceled", err)
	}
}

// Spec: ADR-0099: what an AI task is sent is small, encoded anew and without the metadata of the file.
func TestImagesAreReduced(t *testing.T) {
	f := newFixture(t)
	r := NewReducer(f.svc)
	a := f.ingest(t, "wide.png", halves(t, 3000, 1500))
	data, err := r.Reduce(t.Context(), a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || got.Width != 1024 || got.Height != 512 {
		t.Errorf("reduced to %d x %d, %v", got.Width, got.Height, err)
	}
	if turned, err := r.Reduce(t.Context(), f.ingest(t, "sideways.jpg", sideways(t)).ID); err != nil || bytes.Contains(turned, []byte("Exif")) {
		t.Errorf("the metadata is still there, %v", err)
	}
	if _, err := r.Reduce(t.Context(), "nope"); err == nil {
		t.Error("a file that does not exist was reduced")
	}
	busy, stop := context.WithCancel(t.Context())
	stop()
	r.slot <- struct{}{}
	if _, err := r.Reduce(busy, a.ID); !errors.Is(err, context.Canceled) {
		t.Errorf("while busy: %v", err)
	}
	<-r.slot
	down := errors.New("down")
	if _, err := NewReducer(stubbed{asset: a, original: func() (io.ReadCloser, error) { return nil, down }}).Reduce(t.Context(), a.ID); !errors.Is(err, down) {
		t.Errorf("without its original: %v", err)
	}
	if _, err := NewReducer(stubbed{}).Reduce(t.Context(), a.ID); !errors.Is(err, ErrNotImage) {
		t.Errorf("a file that is no image: %v", err)
	}
}
