package media

import (
	"context"
	"image"
	"math/bits"
)

// Near-duplicates (F-MED-05, ADR 0090): the difference hash of an image says, for 8×8 places of a
// reduced grey picture, whether the light grows to the right. A resized or re-encoded copy keeps almost
// all of those 64 answers; two different pictures share about half.

// SimilarDistance is how many of the 64 bits may differ between two images still called similar.
const SimilarDistance = 6

// MaxSimilar bounds the images listed as similar to one.
const MaxSimilar = 10

// flatBits is the number of bits under which (or over 64 minus which) a hash says too little to compare:
// a plain colour or a smooth gradient would look like every other one.
const flatBits = 6

// samples is how many points are read across each cell of the reduced picture.
const samples = 8

// perceptualHash returns the difference hash of an image, and false when it is too flat to compare.
func perceptualHash(img image.Image) (uint64, bool) {
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return 0, false
	}
	var grey [8][9]uint64
	for row := range 8 {
		for column := range 9 {
			for i := range samples * samples {
				// The middle of the i-th of samples×samples parts of the cell.
				x := b.Min.X + (column*samples*2+i%samples*2+1)*b.Dx()/(9*samples*2)
				y := b.Min.Y + (row*samples*2+i/samples*2+1)*b.Dy()/(8*samples*2)
				r, g, bl, _ := img.At(x, y).RGBA()
				grey[row][column] += uint64(299*r+587*g+114*bl) / 1000
			}
		}
	}
	var hash uint64
	for row := range 8 {
		for column := range 8 {
			hash <<= 1
			if grey[row][column+1] > grey[row][column] {
				hash |= 1
			}
		}
	}
	ones := bits.OnesCount64(hash)
	return hash, ones >= flatBits && ones <= 64-flatBits
}

// Similar lists the images that look like the asset without having its bytes, closest first (F-MED-05).
// Files uploaded before hashes were recorded are not compared.
func (s *Service) Similar(ctx context.Context, id string) ([]Asset, error) {
	if err := permitSurvey(ctx); err != nil {
		return nil, err
	}
	a, err := s.repo.Asset(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.PerceptualHash == nil {
		return nil, nil
	}
	return s.repo.Similar(ctx, a, SimilarDistance, MaxSimilar)
}
