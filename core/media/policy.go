package media

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/gif" // registers the decoders image.DecodeConfig reads dimensions with
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	_ "golang.org/x/image/webp"
)

// Limits is the upload policy: what the media library accepts (F-MED-01). Uploaded files are a
// sensitive zone (AGENTS.md): types are sniffed from the content and checked against an allowlist.
type Limits struct {
	// MaxSize is the largest file accepted, in bytes.
	MaxSize int64
	// MaxPixels bounds width × height of images, against decompression bombs. Keep it at or below
	// imgproxy's IMGPROXY_MAX_SRC_RESOLUTION so every accepted image can be rendered.
	MaxPixels int64
	// AllowedTypes lists the accepted MIME types; each must be one the service can sniff.
	AllowedTypes []string
}

// DefaultLimits accepts files up to 2 GB (F-MED-01) and images up to 50 megapixels (imgproxy's
// default source resolution limit), of the common web image types, PDF and web video.
func DefaultLimits() Limits {
	return Limits{
		MaxSize:      2 << 30,
		MaxPixels:    50_000_000,
		AllowedTypes: []string{"image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf", "video/mp4", "video/webm"},
	}
}

// sniffable maps the types the service recognises from their content to the extension of their
// storage key. Only these can be allowed. SVG is deliberately absent: an SVG can carry scripts, and it
// stays refused until a sanitiser exists (Technical.md, "Technical security").
var sniffable = map[string]string{
	"image/jpeg":      "jpg",
	"image/png":       "png",
	"image/gif":       "gif",
	"image/webp":      "webp",
	"application/pdf": "pdf",
	"video/mp4":       "mp4",
	"video/webm":      "webm",
}

// Allows reports whether files of the MIME type mimeType are accepted. Parameters such as charset
// are ignored.
func (l Limits) Allows(mimeType string) bool {
	base, _, err := mime.ParseMediaType(mimeType)
	return err == nil && slices.Contains(l.AllowedTypes, base)
}

func (l Limits) check() error {
	if l.MaxSize <= 0 || l.MaxPixels <= 0 {
		return fmt.Errorf("%w: limits need a positive MaxSize and MaxPixels", ErrInvalid)
	}
	for _, t := range l.AllowedTypes {
		if _, ok := sniffable[t]; !ok {
			return fmt.Errorf("%w: %q cannot be allowed: the service cannot recognise it from content", ErrInvalid, t)
		}
	}
	return nil
}

// HeadLength is how much of a file is read up front: enough for http.DetectContentType (512 bytes)
// and for the EXIF segment phones write at the start of a JPEG (64 KiB at most).
const HeadLength = 64 << 10

// probe is what the service learns from a file's first bytes.
type probe struct {
	mimeType      string
	width, height int
}

// sniff reads the type and, for images, the dimensions of the content r yields. It reads only the
// head of the file.
func (l Limits) sniff(r io.Reader) (probe, error) {
	head := make([]byte, HeadLength)
	n, err := io.ReadFull(r, head)
	if err != nil && err != io.ErrUnexpectedEOF {
		return probe{}, fmt.Errorf("%w: cannot read the file: %w", ErrInvalid, err)
	}
	head = head[:n]
	p := probe{mimeType: strings.TrimSpace(strings.Split(http.DetectContentType(head), ";")[0])}
	if !l.Allows(p.mimeType) {
		return probe{}, fmt.Errorf("%w: %s", ErrUnsupportedType, p.mimeType)
	}
	if !strings.HasPrefix(p.mimeType, "image/") {
		return p, nil
	}
	if animatedWebP(head) {
		return probe{}, fmt.Errorf("%w: animated WebP", ErrUnsupportedType)
	}
	cfg, _, err := image.DecodeConfig(io.MultiReader(bytes.NewReader(head), r))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return probe{}, fmt.Errorf("%w: unreadable %s header", ErrInvalid, p.mimeType)
	}
	if int64(cfg.Width)*int64(cfg.Height) > l.MaxPixels {
		return probe{}, fmt.Errorf("%w: %d×%d pixels is over the %d pixel limit", ErrTooLarge, cfg.Width, cfg.Height, l.MaxPixels)
	}
	p.width, p.height = cfg.Width, cfg.Height
	// Orientations 5 to 8 turn the image a quarter: browsers, the editor and imgproxy (auto-rotation)
	// all show it turned, so crops are drawn in the turned space and the dimensions must match it.
	if p.mimeType == "image/jpeg" && Orientation(head) >= 5 {
		p.width, p.height = p.height, p.width
	}
	return p, nil
}

// animatedWebP reports whether the head announces an animation (the flag of the VP8X chunk), which
// the built-in renderer cannot decode.
func animatedWebP(head []byte) bool {
	return len(head) > 20 && string(head[8:16]) == "WEBPVP8X" && head[20]&0x02 != 0
}

// jpegOrientation returns the EXIF orientation (1 to 8) of a JPEG from its first bytes, 1 when it
// has none or the data is malformed.
func Orientation(b []byte) int {
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xFF; {
		marker, size := b[i+1], int(binary.BigEndian.Uint16(b[i+2:]))
		if marker == 0xDA || size < 2 || i+2+size > len(b) { // image data starts: no EXIF before it
			return 1
		}
		if segment := b[i+4 : i+2+size]; marker == 0xE1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return tiffOrientation(segment[6:])
		}
		i += 2 + size
	}
	return 1
}

// tiffOrientation reads the Orientation tag (0x0112) of the first image directory of a TIFF header.
func tiffOrientation(t []byte) int {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(t, []byte("II*\x00")):
		order = binary.LittleEndian
	case bytes.HasPrefix(t, []byte("MM\x00*")):
		order = binary.BigEndian
	default:
		return 1
	}
	if len(t) < 8 {
		return 1
	}
	dir := int64(order.Uint32(t[4:]))
	if dir+2 > int64(len(t)) {
		return 1
	}
	entries := t[dir+2:]
	for range order.Uint16(t[dir:]) {
		if len(entries) < 12 {
			return 1
		}
		if order.Uint16(entries) == 0x0112 {
			if v := int(order.Uint16(entries[8:])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
		entries = entries[12:]
	}
	return 1
}

// maxFilenameLength bounds a stored filename, in bytes.
const maxFilenameLength = 255

// SanitizeFilename turns a client-supplied name into a safe display name: no directory part, no
// control or bidirectional-override characters (which can disguise an extension), no leading or
// trailing dots and spaces, at most 255 bytes. It returns "untitled" when nothing is left. The result
// is for display only: storage keys never derive from it.
func SanitizeFilename(name string) string {
	name = strings.ToValidUTF8(name, "")
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(name, ".  ")
	for len(name) > maxFilenameLength {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name == "" {
		return "untitled"
	}
	return name
}
