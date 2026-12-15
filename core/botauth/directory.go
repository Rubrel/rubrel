package botauth

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/rubrel/rubrel/core/outbound"
)

// DirectoryPath is where an agent's origin publishes its keys
// (draft-meunier-http-message-signatures-directory, section 7.1).
const DirectoryPath = "/.well-known/http-message-signatures-directory"

// DirectoryType is the media type of a directory; plain JSON is accepted too.
const DirectoryType = "application/http-message-signatures-directory+json"

// Refusals of a key lookup. They wrap nothing a sender wrote.
var (
	// ErrUnknownKey is a directory that does not publish the key (any more).
	ErrUnknownKey = errors.New("botauth: the directory does not hold the key")
	// ErrDirectory is a directory that could not be read now: it did not answer, answered badly, or the
	// server holds back its fetches.
	ErrDirectory = errors.New("botauth: the directory is not available")
)

// rfc9421Example is the public key RFC 9421 prints for its examples: anybody holds its private half, so
// a request "verified" by it proves nothing (draft-meunier-webbotauth-httpsig-protocol, section 6.8).
const rfc9421Example = "JrQLj5P_89iXES9-vFgrIy29clF9CC_oPPsw3c5D0bs"

// Fetcher sends a request to an address somebody else chose; *outbound.Client does, and is the only
// implementation the server uses (ADR 0077).
type Fetcher interface {
	Do(ctx context.Context, r outbound.Request) (outbound.Response, error)
}

type heldKey struct {
	id       string
	key      ed25519.PublicKey
	nbf, exp int64
}

type entry struct {
	keys    []heldKey
	failed  bool
	fetched time.Time
	until   time.Time
}

type flight struct{ done chan struct{} }

// Directory finds the keys of agents in the directories their origins publish, and keeps what it found.
// The origin is the stranger's choice, so everything is bounded: how long a fetch takes, how big an
// answer is, how many fetch at once and per minute, how many origins are kept, how long a failure is
// remembered. It is safe for concurrent use.
type Directory struct {
	Fetcher Fetcher
	// Wait is how long a request waits for a directory it does not know yet; later ones find it cached.
	Wait time.Duration
	// MinTTL, MaxTTL and DefaultTTL bound how long an answer is kept; NegativeTTL how long a failure is.
	MinTTL, MaxTTL, DefaultTTL, NegativeTTL time.Duration
	// Refetch is the soonest a directory is read again because a key was missing: a rotation.
	Refetch time.Duration
	// MaxOrigins is how many directories are kept; Concurrent how many are fetched at once.
	MaxOrigins, Concurrent int

	limit   *rate.Limiter
	mu      sync.Mutex
	entries map[string]*entry
	flights map[string]*flight
}

// NewDirectory returns a directory that reads through f, with the defaults of ADR 0085: at most four
// fetches at once and thirty a minute, an answer kept an hour (five minutes to a day), a failure five
// minutes (the draft's limit), 256 origins.
func NewDirectory(f Fetcher) *Directory {
	return &Directory{
		Fetcher: f, Wait: 2 * time.Second, MinTTL: 5 * time.Minute, MaxTTL: 24 * time.Hour, DefaultTTL: time.Hour,
		NegativeTTL: 5 * time.Minute, Refetch: time.Minute, MaxOrigins: 256, Concurrent: 4,
		limit: rate.NewLimiter(rate.Limit(0.5), 10), entries: map[string]*entry{}, flights: map[string]*flight{},
	}
}

// Key implements KeySource.
func (d *Directory) Key(ctx context.Context, origin, keyID string, now time.Time) (ed25519.PublicKey, error) {
	if key, err, done := d.cached(origin, keyID, now); done {
		return key, err
	}
	if err := d.fetch(ctx, origin, now); err != nil {
		return nil, err
	}
	key, err, _ := d.cached(origin, keyID, now)
	return key, err
}

// cached answers from what is kept; done is false when the directory must be read.
func (d *Directory) cached(origin, keyID string, now time.Time) (key ed25519.PublicKey, err error, done bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	e := d.entries[origin]
	switch {
	case e == nil || !now.Before(e.until):
		return nil, nil, false
	case e.failed:
		return nil, ErrDirectory, true
	}
	for _, held := range e.keys {
		// The thumbprints are public, but there is no reason to tell which of them a guess came close to.
		if same(held.id, keyID) && (held.nbf == 0 || now.Unix() >= held.nbf) && (held.exp == 0 || now.Unix() <= held.exp) {
			return held.key, nil, true
		}
	}
	if now.Sub(e.fetched) < d.Refetch {
		return nil, ErrUnknownKey, true
	}
	return nil, nil, false
}

// fetch reads a directory, once however many ask, and waits for it a little.
func (d *Directory) fetch(ctx context.Context, origin string, now time.Time) error {
	d.mu.Lock()
	f, running := d.flights[origin]
	if !running {
		if len(d.flights) >= d.Concurrent || !d.limit.Allow() {
			d.mu.Unlock()
			return ErrDirectory
		}
		f = &flight{done: make(chan struct{})}
		d.flights[origin] = f
		go d.load(origin, now, f)
	}
	d.mu.Unlock()
	timer := time.NewTimer(d.Wait)
	defer timer.Stop()
	select {
	case <-f.done:
		return nil
	case <-timer.C:
		return ErrDirectory
	case <-ctx.Done():
		return ctx.Err()
	}
}

// load reads and keeps a directory; it runs on its own, so a request that gave up does not lose it.
func (d *Directory) load(origin string, now time.Time, f *flight) {
	e := d.read(origin, now)
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, known := d.entries[origin]; !known && len(d.entries) >= d.MaxOrigins {
		d.evict()
	}
	d.entries[origin] = e
	delete(d.flights, origin)
	close(f.done)
}

// evict forgets the directory read longest ago.
func (d *Directory) evict() {
	oldest, at := "", time.Time{}
	for origin, e := range d.entries {
		if oldest == "" || e.fetched.Before(at) {
			oldest, at = origin, e.fetched
		}
	}
	delete(d.entries, oldest)
}

func (d *Directory) read(origin string, now time.Time) *entry {
	failed := &entry{failed: true, fetched: now, until: now.Add(d.NegativeTTL)}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	res, err := d.Fetcher.Do(ctx, outbound.Request{Method: http.MethodGet, URL: origin + DirectoryPath,
		Header: http.Header{"Accept": {DirectoryType}, "User-Agent": {"Rubrel Web Bot Auth verifier"}}})
	if err != nil || res.Status != http.StatusOK || res.Truncated || !directoryType(res.Header.Get("Content-Type")) {
		return failed
	}
	keys := parseDirectory(res.Body)
	if len(keys) == 0 {
		return failed
	}
	return &entry{keys: keys, fetched: now, until: now.Add(d.ttl(res.Header.Get("Cache-Control")))}
}

func directoryType(value string) bool {
	media, _, err := mime.ParseMediaType(value)
	return err == nil && (media == DirectoryType || media == "application/json")
}

// ttl is how long to keep an answer: its max-age, between the bounds.
func (d *Directory) ttl(cacheControl string) time.Duration {
	ttl := d.DefaultTTL
	for _, directive := range strings.Split(cacheControl, ",") {
		if age, ok := strings.CutPrefix(strings.TrimSpace(strings.ToLower(directive)), "max-age="); ok {
			if n, err := strconv.ParseInt(age, 10, 32); err == nil && n >= 0 {
				ttl = time.Duration(n) * time.Second
			}
		}
	}
	return min(max(ttl, d.MinTTL), d.MaxTTL)
}

const maxKeys = 50

// parseDirectory reads the keys of a directory, with their thumbprints: the Ed25519 keys that are not a known
// test key. What the directory calls a key's identifier (kid) is never trusted.
func parseDirectory(body []byte) []heldKey {
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Use string `json:"use"`
			Nbf int64  `json:"nbf"`
			Exp int64  `json:"exp"`
		} `json:"keys"`
	}
	if json.Unmarshal(body, &doc) != nil {
		return nil
	}
	var keys []heldKey
	for _, k := range doc.Keys[:min(len(doc.Keys), maxKeys)] {
		raw, err := base64.RawURLEncoding.DecodeString(k.X)
		if k.Kty != "OKP" || k.Crv != "Ed25519" || (k.Use != "" && k.Use != "sig") || err != nil || len(raw) != ed25519.PublicKeySize ||
			k.X == rfc9421Example {
			continue
		}
		keys = append(keys, heldKey{id: Thumbprint(k.X), key: ed25519.PublicKey(raw), nbf: k.Nbf, exp: k.Exp})
	}
	return keys
}

// Thumbprint is the JWK SHA-256 thumbprint (RFC 7638, RFC 8037 appendix A.3) of an Ed25519 key, given
// its x member: the keyid a signature names.
func Thumbprint(x string) string {
	sum := sha256.Sum256([]byte(`{"crv":"Ed25519","kty":"OKP","x":"` + x + `"}`))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// validThumbprint tells a keyid of the right shape, before anything is looked up.
func validThumbprint(id string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(id)
	return err == nil && len(raw) == sha256.Size
}

// same compares two identifiers without telling where they differ.
func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
