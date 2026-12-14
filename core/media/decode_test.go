package media

import (
	"bytes"
	"context"
	"errors"
	"hash/crc32"
	"testing"
)

// Spec: F-MED-01, F-MED-03: an image nothing can decode would be accepted and then fail every
// rendition, so it is refused at upload.

// badChecksum flips the checksum of a PNG's image data: the header still reads well.
func badChecksum(t *testing.T) []byte {
	t.Helper()
	b := pngImage(t, 40, 30)
	at := bytes.Index(b, []byte("IDAT"))
	length := int(b[at-4])<<24 | int(b[at-3])<<16 | int(b[at-2])<<8 | int(b[at-1])
	crc := at + 4 + length
	if crc32.ChecksumIEEE(b[at:crc]) == 0 {
		t.Fatal("unexpected checksum")
	}
	b[crc] ^= 0xFF
	return b
}

func TestIngestRefusesImagesNothingCanDecode(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	// The header reads well and the end of the image data is missing.
	cut := func(format string) []byte {
		b := encoded(t, format, 64, 64)
		return b[:len(b)-20]
	}
	// A canvas chunk announcing an animation, as animated WebP files start.
	animated := []byte("RIFF\x16\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00\x00")
	cases := map[string]struct {
		content []byte
		want    error
	}{
		"png with a bad checksum": {badChecksum(t), ErrInvalid},
		"truncated png":           {cut("png"), ErrInvalid},
		"truncated jpeg":          {cut("jpeg"), ErrInvalid},
		"truncated gif":           {cut("gif"), ErrInvalid},
		"truncated webp":          {webp1x1[:len(webp1x1)-6], ErrInvalid},
		"animated webp":           {animated, ErrUnsupportedType},
	}
	for name, tc := range cases {
		if _, err := f.svc.Ingest(t.Context(), upload(name, tc.content)); !errors.Is(err, tc.want) {
			t.Errorf("%s: Ingest() = %v, want %v", name, err, tc.want)
		}
	}
	if files := storedFiles(t, f.dir); len(files) != 0 {
		t.Fatalf("refused uploads left files in the storage: %v", files)
	}
}

// Decoding takes memory in proportion to the pixels: one upload is decoded at a time, and one that
// waits gives up with its request.
func TestIngestDecodesOneImageAtATime(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	f.svc.decoding <- struct{}{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.svc.Ingest(ctx, upload("a.png", pngImage(t, 2, 2))); !errors.Is(err, context.Canceled) {
		t.Fatalf("Ingest() while another image is decoded = %v", err)
	}
	<-f.svc.decoding
}
