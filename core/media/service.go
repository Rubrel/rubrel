package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"maps"
	"regexp"
	"unicode/utf8"
)

// maxAltLength bounds alternative text, in characters: alt text describes, it does not caption.
const maxAltLength = 1000

var cropNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Service is the single entry point to the media library: it checks every file against the upload
// Limits before it reaches the Storage, and every metadata change before it reaches the repository.
type Service struct {
	repo   Repository
	store  Storage
	limits Limits
}

// NewService returns a Service keeping records in repo and originals in store, accepting files
// within limits.
func NewService(repo Repository, store Storage, limits Limits) (*Service, error) {
	if err := limits.check(); err != nil {
		return nil, err
	}
	return &Service{repo: repo, store: store, limits: limits}, nil
}

// Limits returns the upload policy, so an upload front end can refuse early what Ingest would refuse.
func (s *Service) Limits() Limits { return s.limits }

// Upload is a file waiting to enter the media library, such as a finished tus upload.
type Upload struct {
	// Filename is the client-supplied name; it is sanitised, and only displayed.
	Filename string
	// Size is the announced length in bytes; the content must match it exactly.
	Size       int64
	UploadedBy string
	// Open returns the content from its first byte. Ingest calls it twice: once to sniff the head,
	// once to copy the whole file, so nothing reaches the Storage before it passed every check.
	Open func(ctx context.Context) (io.ReadCloser, error)
}

// Ingest checks an upload against the Limits (size, type sniffed from the content, image dimensions),
// copies it into the Storage under a fresh key and records the asset (F-MED-01).
func (s *Service) Ingest(ctx context.Context, u Upload) (Asset, error) {
	switch {
	case u.Size <= 0:
		return Asset{}, fmt.Errorf("%w: empty file", ErrInvalid)
	case u.Size > s.limits.MaxSize:
		return Asset{}, fmt.Errorf("%w: %d bytes is over the %d byte limit", ErrTooLarge, u.Size, s.limits.MaxSize)
	}
	p, err := s.probe(ctx, u)
	if err != nil {
		return Asset{}, err
	}
	a := Asset{
		Library:    DefaultLibrary,
		Filename:   SanitizeFilename(u.Filename),
		MIMEType:   p.mimeType,
		Size:       u.Size,
		StorageKey: newKey(sniffable[p.mimeType]),
		Width:      p.width,
		Height:     p.height,
		UploadedBy: u.UploadedBy,
	}
	if a.IsImage() {
		a.FocalPoint = Center
	}
	if a.SHA256, err = s.save(ctx, u, a.StorageKey); err != nil {
		return Asset{}, err
	}
	created, err := s.repo.Create(ctx, a)
	if err != nil {
		return Asset{}, errors.Join(err, s.store.Delete(ctx, a.StorageKey))
	}
	return created, nil
}

func (s *Service) probe(ctx context.Context, u Upload) (probe, error) {
	r, err := u.Open(ctx)
	if err != nil {
		return probe{}, err
	}
	defer func() { _ = r.Close() }()
	return s.limits.sniff(r)
}

// save streams the upload into the Storage under key and returns its SHA-256. If the content is not
// exactly the announced size, the stored copy is removed.
func (s *Service) save(ctx context.Context, u Upload, key string) (string, error) {
	r, err := u.Open(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = r.Close() }()
	counted := &countingHash{Hash: sha256.New()}
	// One byte over the announced size is enough to detect a longer file without reading it all.
	body := io.TeeReader(io.LimitReader(r, u.Size+1), counted)
	if err := s.store.Put(ctx, key, body); err != nil {
		return "", err
	}
	if counted.n != u.Size {
		err := fmt.Errorf("%w: the file has %d bytes, %d were announced", ErrInvalid, counted.n, u.Size)
		return "", errors.Join(err, s.store.Delete(ctx, key))
	}
	return hex.EncodeToString(counted.Sum(nil)), nil
}

type countingHash struct {
	hash.Hash
	n int64
}

func (c *countingHash) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	return c.Hash.Write(p)
}

// Asset returns one asset.
func (s *Service) Asset(ctx context.Context, id string) (Asset, error) {
	return s.repo.Asset(ctx, id)
}

// Assets lists the assets, newest first.
func (s *Service) Assets(ctx context.Context) ([]Asset, error) {
	return s.repo.Assets(ctx)
}

// Open returns the original file of an asset, for server-side work such as metadata extraction.
// Originals are never served to the public from the application (Technical.md): imgproxy and the
// CDN serve renditions.
func (s *Service) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	a, err := s.repo.Asset(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.store.Open(ctx, a.StorageKey)
}

// SetFocalPoint moves the point automatic crops center on (F-MED-03).
func (s *Service) SetFocalPoint(ctx context.Context, id string, p FocalPoint) (Asset, error) {
	return s.edit(ctx, id, func(a *Asset) error {
		if !a.IsImage() {
			return fmt.Errorf("%w: only images have a focal point", ErrInvalid)
		}
		if p.X < 0 || p.X > 1 || p.Y < 0 || p.Y > 1 {
			return fmt.Errorf("%w: focal point (%g, %g) must be within 0 and 1", ErrInvalid, p.X, p.Y)
		}
		a.FocalPoint = p
		return nil
	})
}

// SetCrop adds or replaces the crop called name (F-MED-03).
func (s *Service) SetCrop(ctx context.Context, id, name string, r Rect) (Asset, error) {
	return s.edit(ctx, id, func(a *Asset) error {
		switch {
		case !a.IsImage():
			return fmt.Errorf("%w: only images have crops", ErrInvalid)
		case !cropNamePattern.MatchString(name):
			return fmt.Errorf("%w: crop name %q must be a lowercase slug", ErrInvalid, name)
		case r.X < 0 || r.Y < 0 || r.Width <= 0 || r.Height <= 0 || r.X+r.Width > a.Width || r.Y+r.Height > a.Height:
			return fmt.Errorf("%w: crop %+v is not inside the %d×%d image", ErrInvalid, r, a.Width, a.Height)
		}
		if a.Crops == nil {
			a.Crops = map[string]Rect{}
		}
		a.Crops[name] = r
		return nil
	})
}

// RemoveCrop deletes the crop called name.
func (s *Service) RemoveCrop(ctx context.Context, id, name string) (Asset, error) {
	return s.edit(ctx, id, func(a *Asset) error {
		if _, ok := a.Crops[name]; !ok {
			return fmt.Errorf("%w: crop %q", ErrNotFound, name)
		}
		delete(a.Crops, name)
		return nil
	})
}

// SetAlt replaces the alternative text of an asset.
func (s *Service) SetAlt(ctx context.Context, id, alt string) (Asset, error) {
	return s.edit(ctx, id, func(a *Asset) error {
		if !utf8.ValidString(alt) || utf8.RuneCountInString(alt) > maxAltLength {
			return fmt.Errorf("%w: alternative text must be valid text of at most %d characters", ErrInvalid, maxAltLength)
		}
		a.Alt = alt
		return nil
	})
}

func (s *Service) edit(ctx context.Context, id string, change func(*Asset) error) (Asset, error) {
	a, err := s.repo.Asset(ctx, id)
	if err != nil {
		return Asset{}, err
	}
	a.Crops = maps.Clone(a.Crops)
	if err := change(&a); err != nil {
		return Asset{}, err
	}
	return s.repo.Update(ctx, a)
}

// Delete removes an asset and its original file. The record goes first: if removing the file fails,
// the error is returned and the file is left for a cleanup job, never a record without its file.
func (s *Service) Delete(ctx context.Context, id string) error {
	a, err := s.repo.Asset(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	return s.store.Delete(ctx, a.StorageKey)
}
