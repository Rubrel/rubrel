package media

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

// EXIF orientation (F-MED-03): phone photos are stored sideways with an orientation tag; crops are
// drawn on the turned image, so its dimensions must be the turned ones.

// exifSegment returns an APP1 segment whose TIFF header holds one Orientation entry.
func exifSegment(order binary.AppendByteOrder, orientation uint16) []byte {
	tiff := []byte("II*\x00")
	if order == binary.AppendByteOrder(binary.BigEndian) {
		tiff = []byte("MM\x00*")
	}
	tiff = order.AppendUint32(tiff, 8)      // first directory right after the header
	tiff = order.AppendUint16(tiff, 1)      // one entry
	tiff = order.AppendUint16(tiff, 0x0112) // Orientation
	tiff = order.AppendUint16(tiff, 3)      // SHORT
	tiff = order.AppendUint32(tiff, 1)      // one value
	tiff = order.AppendUint16(tiff, orientation)
	tiff = append(tiff, 0, 0, 0, 0, 0, 0) // padding, no next directory
	return tiffSegment(tiff)
}

// withSegment inserts segment right after the JPEG's start-of-image marker.
func withSegment(jpeg, segment []byte) []byte {
	return append(append(append([]byte{}, jpeg[:2]...), segment...), jpeg[2:]...)
}

func TestJPEGOrientation(t *testing.T) {
	jpeg := encoded(t, "jpeg", 16, 8)
	comment := []byte{0xFF, 0xFE, 0x00, 0x05, 'h', 'i', '!'}
	cases := map[string]struct {
		data []byte
		want int
	}{
		"no EXIF":                   {jpeg, 1},
		"little-endian, 6":          {withSegment(jpeg, exifSegment(binary.LittleEndian, 6)), 6},
		"big-endian, 8":             {withSegment(jpeg, exifSegment(binary.BigEndian, 8)), 8},
		"after a comment":           {withSegment(jpeg, append(comment, exifSegment(binary.LittleEndian, 3)...)), 3},
		"out of range value":        {withSegment(jpeg, exifSegment(binary.LittleEndian, 9)), 1},
		"not a JPEG":                {[]byte("\x89PNG\r\n"), 1},
		"truncated segment":         {withSegment(jpeg, exifSegment(binary.LittleEndian, 6))[:20], 1},
		"segment size too small":    {[]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x01}, 1},
		"not a TIFF header":         {withSegment(jpeg, []byte{0xFF, 0xE1, 0x00, 0x0C, 'E', 'x', 'i', 'f', 0, 0, 'X', 'X', 0, 0}), 1},
		"short TIFF header":         {withSegment(jpeg, []byte{0xFF, 0xE1, 0x00, 0x0C, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', '*', 0}), 1},
		"directory past the end":    {withSegment(jpeg, tiffSegment([]byte("II*\x00\xff\x00\x00\x00"))), 1},
		"entries past the end":      {withSegment(jpeg, tiffSegment([]byte("II*\x00\x08\x00\x00\x00\x05\x00"))), 1},
		"directory without the tag": {withSegment(jpeg, tiffSegment([]byte("II*\x00\x08\x00\x00\x00\x01\x00\x0f\x01\x02\x00\x01\x00\x00\x00\x00\x00\x00\x00"))), 1},
	}
	for name, tc := range cases {
		if got := jpegOrientation(tc.data); got != tc.want {
			t.Errorf("%s: jpegOrientation() = %d, want %d", name, got, tc.want)
		}
	}
}

func tiffSegment(tiff []byte) []byte {
	payload := append([]byte("Exif\x00\x00"), tiff...)
	size := len(payload) + 2
	if size > math.MaxUint16 {
		panic("segment too long")
	}
	return append(binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(size)), payload...)
}

func TestIngestTurnsTheDimensionsOfSidewaysPhotos(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	jpeg := encoded(t, "jpeg", 16, 8)
	for orientation, want := range map[uint16][2]int{1: {16, 8}, 3: {16, 8}, 6: {8, 16}, 8: {8, 16}} {
		a, err := f.svc.Ingest(t.Context(), upload("phone.jpg", withSegment(jpeg, exifSegment(binary.LittleEndian, orientation))))
		if err != nil || a.Width != want[0] || a.Height != want[1] {
			t.Errorf("orientation %d: Ingest() = %d×%d, %v; want %d×%d", orientation, a.Width, a.Height, err, want[0], want[1])
		}
		if !bytes.HasPrefix(original(t, f.svc, a.ID), []byte{0xFF, 0xD8, 0xFF, 0xE1}) {
			t.Errorf("orientation %d: the original lost its EXIF segment", orientation)
		}
	}
}
