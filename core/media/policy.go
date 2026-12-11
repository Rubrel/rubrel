package media

import (
	"bytes"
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

// sniffLength is how many bytes http.DetectContentType considers.
const sniffLength = 512

// probe is what the service learns from a file's first bytes.
type probe struct {
	mimeType      string
	width, height int
}

// sniff reads the type and, for images, the dimensions of the content r yields. It reads only the
// head of the file.
func (l Limits) sniff(r io.Reader) (probe, error) {
	head := make([]byte, sniffLength)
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
	cfg, _, err := image.DecodeConfig(io.MultiReader(bytes.NewReader(head), r))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return probe{}, fmt.Errorf("%w: unreadable %s header", ErrInvalid, p.mimeType)
	}
	if int64(cfg.Width)*int64(cfg.Height) > l.MaxPixels {
		return probe{}, fmt.Errorf("%w: %d×%d pixels is over the %d pixel limit", ErrTooLarge, cfg.Width, cfg.Height, l.MaxPixels)
	}
	p.width, p.height = cfg.Width, cfg.Height
	return p, nil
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
