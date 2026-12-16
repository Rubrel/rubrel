package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"image"
	"io"
	"maps"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/capability"
)

var cropNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Service is the single entry point to the media library: it checks every file against the upload
// Limits before it reaches the Storage, and every metadata change before it reaches the repository.
type Service struct {
	repo     Repository
	store    Storage
	limits   Limits
	now      func() time.Time
	onChange []func(id string)
	onAction []func(action, id string)
	// decoding holds the slot of the one upload being decoded: an image of MaxPixels takes hundreds
	// of megabytes of memory.
	decoding chan struct{}
}

// Option configures a Service.
type Option func(*Service)

// WithClock replaces the clock that dates rights and lists.
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// OnChange calls f with the ID of every asset whose metadata changed or that was deleted, once the
// write is committed: pages that show it must be rendered again (ADR 0012).
func (s *Service) OnChange(f func(id string)) { s.onChange = append(s.onChange, f) }

// OnAction calls f with the audit action ("assets.create", "assets.update", "assets.delete",
// "assets.rights_expiring") and the asset's ID, once the write is committed (webhooks, ADR 0077).
func (s *Service) OnAction(f func(action, id string)) { s.onAction = append(s.onAction, f) }

func (s *Service) changed(id string) {
	for _, f := range s.onChange {
		f(id)
	}
}

func (s *Service) did(action, id string) {
	for _, f := range s.onAction {
		f(action, id)
	}
}

// NewService returns a Service keeping records in repo and originals in store, accepting files
// within limits.
func NewService(repo Repository, store Storage, limits Limits, options ...Option) (*Service, error) {
	if err := limits.check(); err != nil {
		return nil, err
	}
	s := &Service{repo: repo, store: store, limits: limits, now: time.Now, decoding: make(chan struct{}, 1)}
	for _, o := range options {
		o(s)
	}
	return s, nil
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
	// Library is the handle of the library the file goes to, "" for the default one.
	Library string
	// Open returns the content from its first byte. Ingest calls it again for each pass: to sniff the
	// head, to decode an image and to copy the file, so nothing reaches the Storage before it passed
	// every check.
	Open func(ctx context.Context) (io.ReadCloser, error)
}

// Ingest checks an upload against the Limits (size, type sniffed from the content, image dimensions),
// copies it into the Storage under a fresh key and records the asset (F-MED-01).
func (s *Service) Ingest(ctx context.Context, u Upload) (Asset, error) {
	if err := permit(ctx, capability.Create, u.UploadedBy); err != nil {
		return Asset{}, err
	}
	switch {
	case u.Size <= 0:
		return Asset{}, fmt.Errorf("%w: empty file", ErrInvalid)
	case u.Size > s.limits.MaxSize:
		return Asset{}, fmt.Errorf("%w: %d bytes is over the %d byte limit", ErrTooLarge, u.Size, s.limits.MaxSize)
	}
	if u.Library == "" {
		u.Library = DefaultLibrary
	}
	if _, err := s.repo.Library(ctx, u.Library); err != nil {
		if errors.Is(err, ErrNotFound) {
			return Asset{}, fmt.Errorf("%w: there is no library %q", ErrInvalid, u.Library)
		}
		return Asset{}, err
	}
	p, err := s.probe(ctx, u)
	if err != nil {
		return Asset{}, err
	}
	var hash *uint64
	if strings.HasPrefix(p.mimeType, "image/") {
		if hash, err = s.decode(ctx, u); err != nil {
			return Asset{}, err
		}
	}
	a := Asset{
		Library:    u.Library,
		Filename:   SanitizeFilename(u.Filename),
		MIMEType:   p.mimeType,
		Size:       u.Size,
		StorageKey: newKey(sniffable[p.mimeType]),
		Width:      p.width,
		Height:     p.height,
		UploadedBy: u.UploadedBy,

		PerceptualHash: hash,
	}
	if a.IsImage() {
		a.FocalPoint = Center
	}
	if a.SHA256, err = s.save(ctx, u, a.StorageKey); err != nil {
		return Asset{}, err
	}
	created, err := s.repo.Create(ctx, a, event(ctx, "assets.create", "", map[string]any{
		"filename": a.Filename, "type": a.MIMEType, "size": a.Size, "sha256": a.SHA256,
	}))
	if err != nil {
		return Asset{}, errors.Join(err, s.store.Delete(ctx, a.StorageKey))
	}
	s.did("assets.create", created.ID)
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

// decode reads every pixel of an image, whose header alone says nothing of the rest: a bad checksum or
// a cut file would be accepted and then fail every rendition. The dimensions are already within
// MaxPixels, which bounds the memory this takes, one image at a time. An animated GIF is checked on
// its first frame, the one the built-in renderer shows.
func (s *Service) decode(ctx context.Context, u Upload) (*uint64, error) {
	select {
	case s.decoding <- struct{}{}:
		defer func() { <-s.decoding }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	r, err := u.Open(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	img, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("%w: the image cannot be decoded: %w", ErrInvalid, err)
	}
	if hash, ok := perceptualHash(img); ok {
		return &hash, nil
	}
	return nil, nil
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
	a, err := s.repo.Asset(ctx, id)
	if err != nil {
		return Asset{}, err
	}
	if err := permit(ctx, capability.Read, a.UploadedBy); err != nil {
		return Asset{}, err
	}
	return a, nil
}

// MaxPageSize bounds a page of assets; DefaultPageSize applies when a query asks for none.
const (
	MaxPageSize     = 100
	DefaultPageSize = 30
	maxSearchLength = 200
)

// Assets lists the assets matching q, newest first. A caller whose read permission is limited to its
// own files would see short pages, so listing needs the permission over every file.
func (s *Service) Assets(ctx context.Context, q Query) (Page, error) {
	if err := permitSurvey(ctx); err != nil {
		return Page{}, err
	}
	switch {
	case q.Kind != "" && q.Kind != KindImage && q.Kind != KindFile:
		return Page{}, fmt.Errorf("%w: unknown kind %q", ErrInvalid, q.Kind)
	case utf8.RuneCountInString(q.Search) > maxSearchLength:
		return Page{}, fmt.Errorf("%w: the search is over %d characters", ErrInvalid, maxSearchLength)
	case utf8.RuneCountInString(q.Library) > maxNameLength:
		return Page{}, fmt.Errorf("%w: no such library", ErrInvalid)
	case q.Limit < 0 || q.Limit > MaxPageSize:
		return Page{}, fmt.Errorf("%w: a page holds at most %d files", ErrInvalid, MaxPageSize)
	}
	if q.Limit == 0 {
		q.Limit = DefaultPageSize
	}
	return s.repo.Assets(ctx, q)
}

// Open returns the original file of an asset, for server-side work such as metadata extraction.
// Originals are never served to the public from the application (Technical.md): imgproxy and the
// CDN serve renditions.
func (s *Service) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	a, err := s.Asset(ctx, id)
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

// Description is a change of an asset's metadata: nil fields stay as they are, empty text clears.
type Description struct {
	Alt, Credit, License *string
	// ExpiresOn is a day as YYYY-MM-DD, "" for rights that do not end.
	ExpiresOn *string
	// Library moves the file to another library; the values of its metadata go with it.
	Library *string
	// Data replaces the values of the library's blueprint, as a JSON object.
	Data json.RawMessage
}

// Bounds of the metadata, in characters.
const (
	maxAltLength    = 1000
	maxRightsLength = 300
)

// Describe changes the alternative text, the usage rights (F-MED-06), the library and the metadata of an
// asset (F-MED-02).
func (s *Service) Describe(ctx context.Context, id string, d Description) (Asset, error) {
	return s.edit(ctx, id, func(a *Asset) error {
		if err := s.place(ctx, a, d.Library, d.Data); err != nil {
			return err
		}
		return errors.Join(
			setText(&a.Alt, d.Alt, "alternative text", maxAltLength),
			setText(&a.Credit, d.Credit, "credit", maxRightsLength),
			setText(&a.License, d.License, "license", maxRightsLength),
			setDay(&a.ExpiresOn, d.ExpiresOn),
		)
	})
}

// place moves a file to another library and sets its metadata, checked against the library it ends in.
func (s *Service) place(ctx context.Context, a *Asset, library *string, data json.RawMessage) error {
	if library != nil && *library != a.Library {
		if _, err := s.repo.Library(ctx, *library); errors.Is(err, ErrNotFound) {
			return fmt.Errorf("%w: there is no library %q", ErrInvalid, *library)
		} else if err != nil {
			return err
		}
		a.Library = *library
	}
	if data == nil {
		return nil
	}
	if err := s.metadata(ctx, a.Library, data); err != nil {
		return err
	}
	a.Data = data
	return nil
}

func setText(to, from *string, name string, limit int) error {
	if from == nil {
		return nil
	}
	if !utf8.ValidString(*from) || utf8.RuneCountInString(*from) > limit {
		return fmt.Errorf("%w: %s must be valid text of at most %d characters", ErrInvalid, name, limit)
	}
	*to = strings.TrimSpace(*from)
	return nil
}

func setDay(to **time.Time, from *string) error {
	switch {
	case from == nil:
		return nil
	case *from == "":
		*to = nil
		return nil
	}
	day, err := time.Parse(time.DateOnly, *from)
	if err != nil {
		return fmt.Errorf("%w: the expiry date must be written YYYY-MM-DD", ErrInvalid)
	}
	*to = &day
	return nil
}

func (s *Service) edit(ctx context.Context, id string, change func(*Asset) error) (Asset, error) {
	a, err := s.repo.Asset(ctx, id)
	if err != nil {
		return Asset{}, err
	}
	if err := permit(ctx, capability.Update, a.UploadedBy); err != nil {
		return Asset{}, err
	}
	a.Crops = maps.Clone(a.Crops)
	if err := change(&a); err != nil {
		return Asset{}, err
	}
	updated, err := s.repo.Update(ctx, a, event(ctx, "assets.update", id, nil))
	if err != nil {
		return Asset{}, err
	}
	s.changed(id)
	s.did("assets.update", id)
	return updated, nil
}

// Lookup returns an asset to the public side of the site, which knows it by its unguessable
// address alone (ADR 0049): no permission applies.
func (s *Service) Lookup(ctx context.Context, id string) (Asset, error) {
	return s.repo.Asset(ctx, id)
}

// Original opens the uploaded bytes of an asset for the public handler, which sends those of a file
// that is not an image and renders the others.
func (s *Service) Original(ctx context.Context, a Asset) (io.ReadCloser, error) {
	return s.store.Open(ctx, a.StorageKey)
}

// Usages lists the entries that refer to an asset (F-MED-06). Entries the caller may not read are
// only counted, in hidden.
func (s *Service) Usages(ctx context.Context, id string) (usages []Usage, hidden int, err error) {
	if err := permitSurvey(ctx); err != nil {
		return nil, 0, err
	}
	if _, err := s.Asset(ctx, id); err != nil {
		return nil, 0, err
	}
	all, err := s.repo.Usages(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	for _, u := range all {
		if seen, ok := visible(ctx, u); ok {
			usages = append(usages, seen)
		} else {
			hidden++
		}
	}
	return usages, hidden, nil
}

// Delete removes an asset and its original file, unless an entry still refers to it (ErrInUse).
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.delete(ctx, id, func() error {
		usages, err := s.repo.Usages(ctx, id)
		if err != nil {
			return err
		}
		if len(usages) > 0 {
			return fmt.Errorf("%w by %d entries", ErrInUse, len(usages))
		}
		return nil
	})
}

// ForceDelete removes an asset even though entries refer to it: their pages then show nothing where
// it was.
func (s *Service) ForceDelete(ctx context.Context, id string) error {
	return s.delete(ctx, id, func() error { return nil })
}

// delete removes the record first: if removing the file fails, the error is returned and the file is
// left for a cleanup job, never a record without its file.
func (s *Service) delete(ctx context.Context, id string, allowed func() error) error {
	a, err := s.repo.Asset(ctx, id)
	if err != nil {
		return err
	}
	if err := permit(ctx, capability.Delete, a.UploadedBy); err != nil {
		return err
	}
	if err := allowed(); err != nil {
		return err
	}
	line := event(ctx, "assets.delete", id, map[string]any{"filename": a.Filename, "sha256": a.SHA256})
	if err := s.repo.Delete(ctx, id, line); err != nil {
		return err
	}
	s.changed(id)
	s.did("assets.delete", id)
	return s.store.Delete(ctx, a.StorageKey)
}
