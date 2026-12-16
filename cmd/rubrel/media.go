package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/media/imgproxy"
	mediapg "github.com/rubrel/rubrel/core/media/postgres"
	"github.com/rubrel/rubrel/core/media/public"
	"github.com/rubrel/rubrel/core/media/s3store"
	"github.com/rubrel/rubrel/core/media/tus"
	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/server"
)

// Media library configuration (ADR 0049; docs/GETTING-STARTED.md).
const (
	// mediaDirEnv is where uploaded files are kept. Unset, the server has no media library.
	mediaDirEnv = "RUBREL_MEDIA_DIR"
	// mediaURLEnv is the origin media are served from, such as https://media.example.com, pointing at
	// this server or a CDN in front of it. Unset, they are served from the site's own origin.
	mediaURLEnv = "RUBREL_MEDIA_URL"
	// mediaMaxSizeEnv is the largest upload in bytes (default 2 GB, F-MED-01).
	mediaMaxSizeEnv = "RUBREL_MEDIA_MAX_SIZE"
	imgproxyURLEnv  = "RUBREL_IMGPROXY_URL"
)

// Object storage (ADR 0083). With a bucket, originals and renditions live there, and RUBREL_MEDIA_DIR keeps
// only the uploads in progress.
const (
	s3EndpointEnv  = "RUBREL_S3_ENDPOINT"
	s3BucketEnv    = "RUBREL_S3_BUCKET"
	s3RegionEnv    = "RUBREL_S3_REGION"
	s3PrefixEnv    = "RUBREL_S3_PREFIX"
	s3AccessKeyEnv = "RUBREL_S3_ACCESS_KEY"
	s3SecretKeyEnv = "RUBREL_S3_SECRET_KEY" //nolint:gosec // the name of a variable, not a secret // nosemgrep: hardcoded-secret
)

// staleUpload is how long an unfinished upload is kept for its client to resume it.
const staleUpload = 24 * time.Hour

// mediaConfig is the media library's configuration, read and checked.
type mediaConfig struct {
	dir, staging string
	limits       media.Limits
	delivery     *media.Delivery
	// origins are what pages must be allowed to load images from, besides their own.
	origins []string
	// bucket is where originals and renditions live; nil keeps them under dir.
	bucket *s3store.Config
}

// readMediaConfig reads the configuration; nil without a media directory.
func readMediaConfig(getenv func(string) string) (*mediaConfig, error) {
	dir := getenv(mediaDirEnv)
	if dir == "" {
		if getenv(s3BucketEnv) != "" {
			return nil, fmt.Errorf("%s needs %s too: it is where uploads in progress are kept", s3BucketEnv, mediaDirEnv)
		}
		return nil, nil
	}
	var err error
	cfg := &mediaConfig{dir: dir, staging: filepath.Join(dir, "staging"), limits: media.DefaultLimits()}
	if raw := getenv(mediaMaxSizeEnv); raw != "" {
		var size int64
		size, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || size <= 0 {
			return nil, fmt.Errorf("%s must be a positive number of bytes, not %q", mediaMaxSizeEnv, raw)
		}
		cfg.limits.MaxSize = size
	}
	if err := cfg.addOrigin(mediaURLEnv, getenv(mediaURLEnv)); err != nil {
		return nil, err
	}
	if cfg.bucket, err = readBucket(getenv); err != nil {
		return nil, err
	}
	var signer media.Signer
	if base := getenv(imgproxyURLEnv); base != "" {
		urls, err := imgproxy.New(imgproxy.ConfigFromEnv(getenv))
		if err != nil {
			return nil, err
		}
		signer = urls
		if err := cfg.addOrigin(imgproxyURLEnv, base); err != nil {
			return nil, err
		}
	}
	cfg.delivery = media.NewDelivery(getenv(mediaURLEnv), signer)
	return cfg, nil
}

// readBucket reads the S3 variables: all or none. A bucket without a media directory is refused where the
// directory is read, which says what it is for.
func readBucket(getenv func(string) string) (*s3store.Config, error) {
	cfg := s3store.Config{
		Endpoint: getenv(s3EndpointEnv), Region: getenv(s3RegionEnv), Bucket: getenv(s3BucketEnv), Prefix: getenv(s3PrefixEnv),
		AccessKey: getenv(s3AccessKeyEnv), SecretKey: getenv(s3SecretKeyEnv),
	}
	if cfg == (s3store.Config{}) {
		return nil, nil
	}
	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, fmt.Errorf("%s, %s, %s and %s are all needed for object storage", s3EndpointEnv, s3BucketEnv, s3AccessKeyEnv, s3SecretKeyEnv)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", s3EndpointEnv, err)
	}
	return &cfg, nil
}

func (c *mediaConfig) addOrigin(name, raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" {
		return fmt.Errorf("%s must be an http(s) URL without query, not %q", name, raw)
	}
	c.origins = append(c.origins, u.Scheme+"://"+u.Host)
	return nil
}

// attachMedia builds the media library on its directory and database: the upload endpoint, the public
// files and the purge of the pages that show a changed file. The returned function releases the
// directory.
func attachMedia(ctx context.Context, cfg *server.Config, mc *mediaConfig, db *database.Pool, cache pagecache.Store) (func(), error) {
	if mc == nil {
		slog.Info("no media library: " + mediaDirEnv + " is not set")
		return func() {}, nil
	}
	if err := os.MkdirAll(mc.staging, 0o750); err != nil {
		return nil, fmt.Errorf("%s: %w", mediaDirEnv, err)
	}
	store, closeStore, err := openStorage(ctx, mc, cfg)
	if err != nil {
		return nil, err
	}
	service, err := media.NewService(mediapg.NewRepository(db), store, mc.limits)
	if err != nil {
		return nil, errors.Join(err, closeStore())
	}
	service.OnChange(func(id string) {
		cache.Purge("asset:" + id)
		if err := store.DeleteAll(context.WithoutCancel(ctx), public.CacheDir(id)); err != nil {
			slog.Warn("renditions not removed", "asset", id, "error", err)
		}
	})
	contentFiles(cfg.Content, service)
	uploads, err := tus.NewHandler(tus.Config{
		Path: server.UploadPath, StagingDir: mc.staging, Authorize: server.UploadAuthorizer(cfg.Authorizer),
	}, service)
	if err != nil {
		return nil, errors.Join(err, closeStore())
	}
	sweeping, stop := context.WithCancel(ctx)
	go sweepUploads(sweeping, mc.staging, time.Hour)
	cfg.Media = &server.Library{Service: service, Delivery: mc.delivery, Uploads: uploads, Files: public.NewHandler(service, store)}
	return func() {
		stop()
		_ = closeStore()
	}, nil
}

// openStorage opens where the files are kept: the bucket when there is one, the directory otherwise. The
// bucket is checked now, so that a wrong key or a missing bucket stops the server before it listens, and
// is part of what /ready reports afterwards.
func openStorage(ctx context.Context, mc *mediaConfig, cfg *server.Config) (media.Cache, func() error, error) {
	if mc.bucket == nil {
		store, err := media.NewLocalStorage(mc.dir)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", mediaDirEnv, err)
		}
		return store, store.Close, nil
	}
	store, err := s3store.New(ctx, *mc.bucket)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", s3BucketEnv, err)
	}
	if cfg.Checks == nil {
		cfg.Checks = map[string]func(context.Context) string{}
	}
	cfg.Checks["storage"] = func(ctx context.Context) string {
		if store.Ping(ctx) != nil {
			return "degraded" // pages and the API still answer; files and uploads do not
		}
		return "ok"
	}
	slog.Info("media files are kept in object storage", "bucket", mc.bucket.Bucket)
	return store, func() error { return nil }, nil
}

// contentFiles lets the media fields of entries point to the library: a file the caller may not read is
// as good as absent.
func contentFiles(entries *content.Service, library *media.Service) {
	if entries == nil {
		return
	}
	entries.SetFiles(func(ctx context.Context, id string) (content.File, bool, error) {
		asset, err := library.Asset(ctx, id)
		if errors.Is(err, media.ErrNotFound) || errors.Is(err, media.ErrForbidden) {
			return content.File{}, false, nil
		}
		return content.File{Image: asset.IsImage()}, err == nil, err
	})
}

// rightsAlerts tells once about each file whose rights are ending (F-MED-06, ADR 0090). Several instances
// may run it: a file is claimed in the database.
func rightsAlerts(library *media.Service) foundation.Tick {
	return foundation.Tick{Name: "media-rights", Every: media.AlertInterval, Immediately: true, Run: library.AlertExpiring}
}

// sweepUploads removes abandoned uploads at startup and then at every interval.
func sweepUploads(ctx context.Context, dir string, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := tus.Sweep(dir, time.Now().Add(-staleUpload)); err != nil {
			slog.Warn("abandoned uploads not removed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
