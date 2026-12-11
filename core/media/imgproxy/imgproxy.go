// Package imgproxy builds the signed URLs imgproxy renders image variants from (F-MED-03, ADR 0026).
//
// imgproxy runs as a separate service behind the CDN. The CMS never fetches anything from it: it only
// signs URLs. Each URL names the source as the configured storage prefix plus the asset's storage key,
// which the media service generated, so no user-supplied URL ever reaches imgproxy. The signature is
// imgproxy's documented scheme: HMAC-SHA256, keyed with the hex-decoded key, over the hex-decoded
// salt followed by the URL path, encoded in unpadded base64url.
package imgproxy

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/media"
)

// ErrConfig reports a missing or malformed setting.
var ErrConfig = errors.New("imgproxy configuration")

// MaxSide bounds a variant's width and height, in pixels, so nobody can request huge renditions.
const MaxSide = 8192

// formats are the output formats a variant may ask for (F-MED-03: WebP and AVIF on the fly). The
// renderer chooses the format per <picture> source; Accept-based negotiation is not used, because it
// needs `Vary: Accept` on the CDN and splits the cache.
var formats = map[string]bool{"webp": true, "avif": true, "jpg": true, "png": true}

// Config is read from the environment or the settings, never from code.
type Config struct {
	// BaseURL is where imgproxy is served, such as https://img.example.com.
	BaseURL string
	// Key and Salt are the hex-encoded IMGPROXY_KEY and IMGPROXY_SALT shared with imgproxy.
	Key, Salt string
	// Source is the prefix of every source URL: "local:///" when imgproxy reads the local storage
	// directory (IMGPROXY_LOCAL_FILESYSTEM_ROOT), "s3://bucket/" for object storage.
	Source string
}

// ConfigFromEnv reads RUBREL_IMGPROXY_URL, RUBREL_IMGPROXY_KEY, RUBREL_IMGPROXY_SALT and
// RUBREL_IMGPROXY_SOURCE through getenv (os.Getenv in production).
func ConfigFromEnv(getenv func(string) string) Config {
	return Config{
		BaseURL: getenv("RUBREL_IMGPROXY_URL"),
		Key:     getenv("RUBREL_IMGPROXY_KEY"),
		Salt:    getenv("RUBREL_IMGPROXY_SALT"),
		Source:  getenv("RUBREL_IMGPROXY_SOURCE"),
	}
}

// URLs signs variant URLs.
type URLs struct {
	base      string
	key, salt []byte
	source    string
}

// New checks cfg and returns a URL signer. It fails closed: without a key and a salt there are no
// URLs, never unsigned ones.
func New(cfg Config) (*URLs, error) {
	base, err := url.Parse(cfg.BaseURL)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" || base.RawQuery != "" || base.Fragment != "" {
		return nil, fmt.Errorf("%w: base URL %q must be an http(s) URL without query", ErrConfig, cfg.BaseURL)
	}
	key, keyErr := hex.DecodeString(cfg.Key)
	salt, saltErr := hex.DecodeString(cfg.Salt)
	if keyErr != nil || saltErr != nil || len(key) == 0 || len(salt) == 0 {
		return nil, fmt.Errorf("%w: key and salt must be non-empty hex strings", ErrConfig)
	}
	if !strings.HasPrefix(cfg.Source, "local:///") && !strings.HasPrefix(cfg.Source, "s3://") {
		return nil, fmt.Errorf("%w: source %q must start with local:/// or s3://", ErrConfig, cfg.Source)
	}
	return &URLs{base: strings.TrimSuffix(cfg.BaseURL, "/"), key: key, salt: salt, source: cfg.Source}, nil
}

// URL returns the signed imgproxy URL of a variant of an image asset.
func (u *URLs) URL(a media.Asset, v media.Variant) (string, error) {
	options, err := processing(a, v)
	if err != nil {
		return "", err
	}
	path := "/" + strings.Join(options, "/") + "/" + base64.RawURLEncoding.EncodeToString([]byte(u.source+a.StorageKey))
	if v.Format != "" {
		path += "." + v.Format
	}
	return u.base + "/" + u.sign(path) + path, nil
}

// sign computes imgproxy's signature of path.
func (u *URLs) sign(path string) string {
	mac := hmac.New(sha256.New, u.key)
	mac.Write(u.salt)
	mac.Write([]byte(path))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// processing returns the imgproxy processing options of a variant. A named crop is cut first, then
// fitted into the box; without one, a box with both sides is filled around the focal point.
func processing(a media.Asset, v media.Variant) ([]string, error) {
	switch {
	case !a.IsImage():
		return nil, fmt.Errorf("%w: only images have variants", media.ErrInvalid)
	case v.Width < 0 || v.Height < 0 || v.Width > MaxSide || v.Height > MaxSide:
		return nil, fmt.Errorf("%w: variant sides must be within 0 and %d pixels", media.ErrInvalid, MaxSide)
	case v.Format != "" && !formats[v.Format]:
		return nil, fmt.Errorf("%w: unknown variant format %q", media.ErrInvalid, v.Format)
	}
	box := strconv.Itoa(v.Width) + ":" + strconv.Itoa(v.Height)
	if v.Crop != "" {
		r, ok := a.Crops[v.Crop]
		if !ok {
			return nil, fmt.Errorf("%w: crop %q", media.ErrNotFound, v.Crop)
		}
		crop := fmt.Sprintf("c:%d:%d:nowe:%d:%d", r.Width, r.Height, r.X, r.Y)
		return []string{crop, "rs:fit:" + box}, nil
	}
	if v.Width > 0 && v.Height > 0 {
		gravity := "g:fp:" + number(a.FocalPoint.X) + ":" + number(a.FocalPoint.Y)
		return []string{"rs:fill:" + box, gravity}, nil
	}
	return []string{"rs:fit:" + box}, nil
}

// number formats a focal point coordinate the shortest exact way, so URLs (and the CDN cache) are
// stable.
func number(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
