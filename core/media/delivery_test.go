package media

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Spec: F-MED-03, ADR-0049: responsive renditions and crops per format.

func landscape() Asset {
	return Asset{ID: "a1", Filename: "Été à la mer.jpg", Width: 2400, Height: 1200, FocalPoint: Center, UpdatedAt: time.UnixMilli(1000)}
}

func TestRegionIsTheCropOrTheBoxAroundTheFocalPoint(t *testing.T) {
	a := landscape()
	a.FocalPoint = FocalPoint{X: 0.9, Y: 0.1}
	tall := Asset{Width: 1000, Height: 3000, FocalPoint: FocalPoint{X: 0.5, Y: 0}}
	drawn := landscape()
	drawn.Crops = map[string]Rect{"square": {X: 1, Y: 2, Width: 3, Height: 3}}
	for name, tc := range map[string]struct {
		a     Asset
		ratio string
		want  Rect
	}{
		"whole":                  {a, "", Rect{Width: 2400, Height: 1200}},
		"unknown format":         {a, "banner", Rect{Width: 2400, Height: 1200}},
		"square, to the right":   {a, "square", Rect{X: 1200, Width: 1200, Height: 1200}},
		"portrait, to the right": {a, "portrait", Rect{X: 1500, Width: 900, Height: 1200}},
		"wide from a tall image": {tall, "wide", Rect{Width: 1000, Height: 563}},
		"a drawn crop wins":      {drawn, "square", Rect{X: 1, Y: 2, Width: 3, Height: 3}},
	} {
		if got := Region(tc.a, tc.ratio); got != tc.want {
			t.Errorf("%s: Region() = %+v, want %+v", name, got, tc.want)
		}
	}
	for _, name := range Ratios() {
		if _, ok := ratios[name]; !ok {
			t.Errorf("Ratios() names %q, which has no ratio", name)
		}
	}
	if len(Ratios()) != len(ratios) {
		t.Errorf("Ratios() = %v", Ratios())
	}
}

func TestWidthsNeverEnlarge(t *testing.T) {
	for width, want := range map[int][]int{
		2400: {320, 640, 960, 1280, 1920}, 1000: {320, 640, 960, 1000}, 320: {320}, 50: {50},
	} {
		if got := Widths(Asset{Width: width, Height: 10}, ""); !slices.Equal(got, want) {
			t.Errorf("Widths(%d) = %v, want %v", width, got, want)
		}
	}
}

func TestPictureServedByTheApplication(t *testing.T) {
	d := NewDelivery("https://media.example.com/", nil)
	p := d.Picture(landscape(), "square")
	want := "https://media.example.com/media/a1/1200-square/%C3%89t%C3%A9%20%C3%A0%20la%20mer.jpg?v=rs"
	if p.Src != want || p.Width != 1200 || p.Height != 1200 || p.Sources != nil {
		t.Fatalf("Picture() = %+v", p)
	}
	if got := strings.Split(p.Srcset, ", "); len(got) != 4 || !strings.HasSuffix(got[3], " 1200w") {
		t.Fatalf("srcset = %q", p.Srcset)
	}
	if whole := d.Picture(landscape(), ""); !strings.Contains(whole.Src, "/1280/") || whole.Height != 640 {
		t.Fatalf("Picture() = %+v, want the 1280 rendition as src", whole)
	}
	if small := d.Picture(Asset{ID: "s", Width: 10, Height: 10}, ""); small.Srcset != "" {
		t.Fatalf("a picture of one width needs no srcset: %+v", small)
	}
	if got := d.Thumbnail(landscape()); !strings.Contains(got, "/a1/320/") {
		t.Fatalf("Thumbnail() = %q", got)
	}
	if got := NewDelivery("", nil).Download(Asset{ID: "a1", Filename: "a b.pdf"}); !strings.HasPrefix(got, "/media/a1/file/a%20b.pdf?v=") {
		t.Fatalf("Download() = %q", got)
	}
}

// recordingSigner stands for imgproxy.
type recordingSigner struct {
	seen *[]Variant
	fail bool
}

func (s recordingSigner) URL(a Asset, v Variant) (string, error) {
	if s.fail {
		return "", errors.New("unsigned")
	}
	*s.seen = append(*s.seen, v)
	name := "https://img.example.com/" + v.Format
	if v.Crop != "" {
		r := a.Crops[v.Crop]
		name += "/crop-" + strconv.Itoa(r.Width)
	}
	return name, nil
}

func TestPictureThroughImgproxy(t *testing.T) {
	var seen []Variant
	d := NewDelivery("", recordingSigner{seen: &seen})
	a := landscape()
	p := d.Picture(a, "square")
	if len(p.Sources) != 2 || p.Sources[0].Type != "image/avif" || p.Sources[1].Type != "image/webp" || !strings.HasPrefix(p.Src, "https://img.example.com//crop-") {
		t.Fatalf("Picture() = %+v", p)
	}
	d.Picture(a, "")
	if last := seen[len(seen)-1]; last.Crop != "" || a.Crops != nil {
		t.Fatalf("the whole image needs no crop, and the asset stays unchanged: %+v %+v", last, a.Crops)
	}
	failing := NewDelivery("", recordingSigner{fail: true})
	if got := failing.Picture(a, "").Src; !strings.HasPrefix(got, "/media/a1/") {
		t.Fatalf("Src = %q, want the application's when signing fails", got)
	}
}
