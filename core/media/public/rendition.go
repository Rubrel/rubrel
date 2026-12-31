package public

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"

	xdraw "golang.org/x/image/draw"

	"github.com/rubrel/rubrel/core/media"
)

// jpegQuality keeps photographs sharp at a fraction of the original's weight.
const jpegQuality = 82

// rendition decodes an original, turns it upright, cuts the region of the format and scales it to
// width: opaque pictures become JPEG, the others PNG. A GIF gives its first frame.
func rendition(original io.Reader, a media.Asset, width int, ratio string) ([]byte, error) {
	r := bufio.NewReaderSize(original, media.HeadLength)
	head, _ := r.Peek(media.HeadLength) // a short file peeks less, which is all of it
	orientation := media.Orientation(head)
	source, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", a.ID, err)
	}
	upright := orient(source, orientation)
	region := media.Region(a, ratio)
	from := image.Rect(region.X, region.Y, region.X+region.Width, region.Y+region.Height).Add(upright.Bounds().Min)
	height := max(1, int(math.Round(float64(width)*float64(region.Height)/float64(region.Width))))
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(out, out.Bounds(), upright, from, xdraw.Src, nil)
	var buf bytes.Buffer
	if out.Opaque() {
		err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: jpegQuality})
	} else {
		err = png.Encode(&buf, out)
	}
	return buf.Bytes(), err
}

// turned is an image seen through an EXIF orientation, without copying its pixels.
type turned struct {
	image.Image
	bounds image.Rectangle
	at     func(x, y int) (int, int)
}

func (t turned) Bounds() image.Rectangle { return t.bounds }

func (t turned) At(x, y int) color.Color {
	sx, sy := t.at(x, y)
	min := t.Image.Bounds().Min
	return t.Image.At(min.X+sx, min.Y+sy)
}

// orient returns source as a viewer shows it, for the EXIF orientations 1 to 8.
func orient(source image.Image, orientation int) image.Image {
	w, h := source.Bounds().Dx(), source.Bounds().Dy()
	// Where each pixel of the upright picture comes from, per orientation.
	maps := map[int]func(x, y int) (int, int){
		2: func(x, y int) (int, int) { return w - 1 - x, y },
		3: func(x, y int) (int, int) { return w - 1 - x, h - 1 - y },
		4: func(x, y int) (int, int) { return x, h - 1 - y },
		5: func(x, y int) (int, int) { return y, x },
		6: func(x, y int) (int, int) { return y, h - 1 - x },
		7: func(x, y int) (int, int) { return w - 1 - y, h - 1 - x },
		8: func(x, y int) (int, int) { return w - 1 - y, x },
	}
	at, turns := maps[orientation]
	if !turns {
		return source
	}
	bounds := image.Rect(0, 0, w, h)
	if orientation >= 5 {
		bounds = image.Rect(0, 0, h, w)
	}
	return turned{Image: source, bounds: bounds, at: at}
}

// reducedSize is the longest side of a reduced image.
const reducedSize = 1024

// Reducer makes small copies of images for a use other than a page, such as an AI task (ADR 0099): encoded
// anew, without the metadata of the file, which may say where and by whom a picture was taken.
type Reducer struct {
	assets Assets
	slot   chan struct{}
}

// NewReducer returns a reducer that decodes one image at a time.
func NewReducer(assets Assets) *Reducer {
	return &Reducer{assets: assets, slot: make(chan struct{}, 1)}
}

// ErrNotImage reports a file that has no picture to reduce.
var ErrNotImage = errors.New("the file is not an image")

// Reduce returns the whole image, at most 1024 pixels on its longest side, as JPEG or PNG.
func (r *Reducer) Reduce(ctx context.Context, id string) ([]byte, error) {
	a, err := r.assets.Lookup(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.IsImage() {
		return nil, ErrNotImage
	}
	select {
	case r.slot <- struct{}{}:
		defer func() { <-r.slot }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	original, err := r.assets.Original(ctx, a)
	if err != nil {
		return nil, err
	}
	defer func() { _ = original.Close() }()
	longest := max(a.Width, a.Height)
	return rendition(original, a, max(1, a.Width*min(reducedSize, longest)/longest), "")
}
