package media

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Delivery builds the URLs pages use (F-MED-03, ADR 0049). Images are only ever served as renditions,
// never as the uploaded bytes: imgproxy renders them when it is configured, and the built-in renderer
// (package public) otherwise. Sizes come from a fixed ladder, so nobody can ask for unbounded
// numbers of renditions.

// PublicPrefix is the path under which the application serves renditions and files.
const PublicPrefix = "/media/"

// FileRendition is the rendition name of a file that is not an image: its original bytes.
const FileRendition = "file"

// widthLadder holds the widths of responsive renditions, in pixels.
var widthLadder = []int{320, 640, 960, 1280, 1920}

// defaultWidth is the width of the src attribute, for clients that ignore srcset.
const defaultWidth = 1280

// ratios are the formats an image can be placed in, as width / height (F-MED-03: crops per format). An
// asset's crop of the same name replaces the automatic crop around the focal point.
var ratios = map[string]float64{"square": 1, "wide": 16.0 / 9, "portrait": 3.0 / 4}

// Ratios returns the names of the formats, sorted.
func Ratios() []string { return []string{"portrait", "square", "wide"} }

// Region returns the part of an image shown in a format: the asset's crop of that name, else the
// largest box of the format's ratio around the focal point, else ("" or unknown) the whole image.
func Region(a Asset, ratio string) Rect {
	whole := Rect{Width: a.Width, Height: a.Height}
	want, known := ratios[ratio]
	if !known {
		return whole
	}
	if r, ok := a.Crops[ratio]; ok {
		return r
	}
	box := whole
	if float64(a.Width) > want*float64(a.Height) {
		box.Width = max(1, int(math.Round(want*float64(a.Height))))
	} else {
		box.Height = max(1, int(math.Round(float64(a.Width)/want)))
	}
	box.X = clamp(int(math.Round(a.FocalPoint.X*float64(a.Width)))-box.Width/2, a.Width-box.Width)
	box.Y = clamp(int(math.Round(a.FocalPoint.Y*float64(a.Height)))-box.Height/2, a.Height-box.Height)
	return box
}

func clamp(v, most int) int { return max(0, min(v, most)) }

// Widths returns the rendition widths of an image in a format: the ladder below the region's own
// width, then that width, never more than the ladder's largest. Nothing is enlarged.
func Widths(a Asset, ratio string) []int {
	natural := min(Region(a, ratio).Width, widthLadder[len(widthLadder)-1])
	var out []int
	for _, w := range widthLadder {
		if w < natural {
			out = append(out, w)
		}
	}
	return append(out, natural)
}

// Signer builds imgproxy URLs; *imgproxy.URLs is one.
type Signer interface {
	URL(a Asset, v Variant) (string, error)
}

// Delivery builds the public URLs of assets.
type Delivery struct {
	base     string
	imgproxy Signer
}

// NewDelivery serves renditions from the application, at base ("" for the site's own origin, or a
// separate media origin such as https://media.example.com), and images through imgproxy when it is not
// nil.
func NewDelivery(base string, imgproxy Signer) *Delivery {
	return &Delivery{base: strings.TrimSuffix(base, "/"), imgproxy: imgproxy}
}

// Source is one format of a picture: a srcset for a MIME type.
type Source struct {
	Type   string `json:"type"`
	Srcset string `json:"srcset"`
}

// Picture is an image ready to print: every value is computed, so that engines only write them.
type Picture struct {
	Src    string `json:"src"`
	Srcset string `json:"srcset,omitempty"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Sources are the modern formats a <picture> offers first, when imgproxy converts them.
	Sources []Source `json:"sources,omitempty"`
}

// modernFormats are what imgproxy converts to, best first (F-MED-03).
var modernFormats = []string{"avif", "webp"}

// Picture returns the responsive renditions of an image asset in a format.
func (d *Delivery) Picture(a Asset, ratio string) Picture {
	region, widths := Region(a, ratio), Widths(a, ratio)
	src := widths[len(widths)-1]
	if i := slices.Index(widths, defaultWidth); i >= 0 {
		src = defaultWidth
	}
	height := func(w int) int {
		return max(1, int(math.Round(float64(w)*float64(region.Height)/float64(region.Width))))
	}
	set := func(format string) string {
		parts := make([]string, len(widths))
		for i, w := range widths {
			parts[i] = d.rendition(a, ratio, w, format) + " " + strconv.Itoa(w) + "w"
		}
		return strings.Join(parts, ", ")
	}
	p := Picture{Src: d.rendition(a, ratio, src, ""), Width: src, Height: height(src)}
	if len(widths) > 1 {
		p.Srcset = set("")
	}
	if d.imgproxy != nil {
		for _, format := range modernFormats {
			p.Sources = append(p.Sources, Source{Type: "image/" + format, Srcset: set(format)})
		}
	}
	return p
}

// Thumbnail returns the smallest rendition of an image, for lists and the editor.
func (d *Delivery) Thumbnail(a Asset) string {
	return d.rendition(a, "", Widths(a, "")[0], "")
}

// Download returns the URL of a file that is not an image.
func (d *Delivery) Download(a Asset) string { return d.path(a, FileRendition) }

// rendition returns the URL of an image at a width, through imgproxy when there is one.
func (d *Delivery) rendition(a Asset, ratio string, width int, format string) string {
	name := strconv.Itoa(width)
	if _, known := ratios[ratio]; known {
		name += "-" + ratio
	}
	if d.imgproxy == nil {
		return d.path(a, name)
	}
	// The region is computed here, not by imgproxy, so both renderers show the same part.
	variant := Variant{Width: width, Format: format}
	if region := Region(a, ratio); region != (Rect{Width: a.Width, Height: a.Height}) {
		a.Crops, variant.Crop = map[string]Rect{"region": region}, "region"
	}
	signed, err := d.imgproxy.URL(a, variant)
	if err != nil {
		return d.path(a, name) // cannot happen for an image the service accepted
	}
	return signed
}

// path is the application's URL of a rendition. The version makes browsers and caches fetch again
// after a change; the file name is only for people.
func (d *Delivery) path(a Asset, rendition string) string {
	return d.base + PublicPrefix + url.PathEscape(a.ID) + "/" + rendition + "/" + url.PathEscape(a.Filename) +
		"?v=" + strconv.FormatInt(a.UpdatedAt.UnixMilli(), 36)
}
