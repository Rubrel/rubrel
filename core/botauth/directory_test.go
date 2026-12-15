package botauth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/outbound"
)

// directoryServer is a key directory on the loopback, with what the test makes it say.
type directoryServer struct {
	*httptest.Server
	hits         atomic.Int32
	mu           sync.Mutex
	keys         []map[string]any
	status       int
	contentType  string
	cacheControl string
	delay        time.Duration
	body         []byte
}

func newDirectoryServer(t *testing.T) *directoryServer {
	t.Helper()
	d := &directoryServer{status: 200, contentType: DirectoryType}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.hits.Add(1)
		d.mu.Lock()
		defer d.mu.Unlock()
		if r.URL.Path != DirectoryPath {
			http.NotFound(w, r)
			return
		}
		time.Sleep(d.delay)
		w.Header().Set("Content-Type", d.contentType)
		if d.cacheControl != "" {
			w.Header().Set("Cache-Control", d.cacheControl)
		}
		w.WriteHeader(d.status)
		if d.body != nil {
			_, _ = w.Write(d.body)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": d.keys})
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *directoryServer) set(keys ...map[string]any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.keys = keys
}

// jwk is a directory entry for a key.
func jwk(pub ed25519.PublicKey, more map[string]any) map[string]any {
	k := map[string]any{"kty": "OKP", "crv": "Ed25519", "x": base64.RawURLEncoding.EncodeToString(pub)}
	for name, v := range more {
		k[name] = v
	}
	return k
}

// client reaches the loopback server only, over plain HTTP, which a directory never is outside tests.
func (d *directoryServer) client() *outbound.Client {
	u, _ := url.Parse(d.URL)
	port, _ := strconv.Atoi(u.Port())
	policy := outbound.KeyDirectories(outbound.Policy{Ports: []int{port}, Networks: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}})
	policy.Schemes = []string{"http"}
	return outbound.New(policy)
}

func (d *directoryServer) directory() *Directory { return NewDirectory(d.client()) }

func pubKey(t *testing.T) ed25519.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}

func id(pub ed25519.PublicKey) string { return Thumbprint(base64.RawURLEncoding.EncodeToString(pub)) }

func TestAKeyIsFoundInADirectoryAndKept(t *testing.T) {
	srv, pub := newDirectoryServer(t), pubKey(t)
	srv.set(jwk(pub, map[string]any{"kid": "ignored", "use": "sig"}))
	d := srv.directory()
	got, err := d.Key(t.Context(), srv.URL, id(pub), epoch)
	if err != nil || !pub.Equal(got) {
		t.Fatalf("Key = %x, %v", got, err)
	}
	// The next lookups come from memory.
	for range 3 {
		if _, err := d.Key(t.Context(), srv.URL, id(pub), epoch.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if srv.hits.Load() != 1 {
		t.Errorf("the directory was read %d times", srv.hits.Load())
	}
	// A key it does not hold is unknown, without reading it again at once...
	if _, err := d.Key(t.Context(), srv.URL, id(pubKey(t)), epoch.Add(10*time.Second)); !errors.Is(err, ErrUnknownKey) || srv.hits.Load() != 1 {
		t.Fatalf("an unknown key = %v after %d reads", err, srv.hits.Load())
	}
	// ...and after the minute a rotation needs, it reads it once more and finds the new key.
	next := pubKey(t)
	srv.set(jwk(pub, nil), jwk(next, nil))
	found := func(what string, key ed25519.PublicKey, at time.Duration, reads int32) {
		t.Helper()
		if _, err := d.Key(t.Context(), srv.URL, id(key), epoch.Add(at)); err != nil || srv.hits.Load() != reads {
			t.Fatalf("%s = %v after %d reads, want %d", what, err, srv.hits.Load(), reads)
		}
	}
	found("the rotated key", next, 2*time.Minute, 2)
	found("a key after the TTL", pub, 3*time.Hour, 3)
}

func TestWhatADirectoryMayHold(t *testing.T) {
	srv, good := newDirectoryServer(t), pubKey(t)
	testKey, _ := base64.RawURLEncoding.DecodeString(rfc9421Example)
	late, expired := pubKey(t), pubKey(t)
	srv.set(
		map[string]any{"kty": "RSA", "n": "x", "e": "AQAB"},
		jwk(testKey, nil),
		jwk(pubKey(t), map[string]any{"use": "enc"}),
		map[string]any{"kty": "OKP", "crv": "Ed25519", "x": "not base64 !"},
		map[string]any{"kty": "OKP", "crv": "Ed25519", "x": "AQID"},
		map[string]any{"kty": "OKP", "crv": "X25519", "x": base64.RawURLEncoding.EncodeToString(good)},
		jwk(late, map[string]any{"nbf": epoch.Add(time.Hour).Unix()}),
		jwk(expired, map[string]any{"exp": epoch.Add(-time.Hour).Unix()}),
		jwk(good, nil),
	)
	d := srv.directory()
	ctx := t.Context()
	if _, err := d.Key(ctx, srv.URL, id(good), epoch); err != nil {
		t.Fatalf("the good key: %v", err)
	}
	for name, k := range map[string]ed25519.PublicKey{"the RFC 9421 test key": testKey, "a key not yet valid": late, "a key that has expired": expired} {
		if _, err := d.Key(ctx, srv.URL, id(k), epoch); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("%s: Key error = %v", name, err)
		}
	}
	if _, err := d.Key(ctx, srv.URL, id(late), epoch.Add(2*time.Hour)); err != nil {
		t.Errorf("the key once valid: %v", err)
	}
}

// A directory's own "kid" is never trusted: the key is found by its thumbprint.
func TestTheKidOfADirectoryIsNotTrusted(t *testing.T) {
	srv, mine, victim := newDirectoryServer(t), pubKey(t), pubKey(t)
	srv.set(jwk(mine, map[string]any{"kid": id(victim)}))
	if _, err := srv.directory().Key(t.Context(), srv.URL, id(victim), epoch); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("Key error = %v", err)
	}
}

func TestADirectoryThatFailsIsRememberedForAWhile(t *testing.T) {
	for name, set := range map[string]func(*directoryServer){
		"a 500":              func(s *directoryServer) { s.status = 500 },
		"a 404":              func(s *directoryServer) { s.status = 404 },
		"a redirect":         func(s *directoryServer) { s.status = 302 },
		"the wrong type":     func(s *directoryServer) { s.contentType = "text/html" },
		"no keys":            func(s *directoryServer) { s.keys = nil },
		"not JSON":           func(s *directoryServer) { s.body = []byte("<html>") },
		"an answer too long": func(s *directoryServer) { s.body = []byte(`{"keys":[],"pad":"` + strings.Repeat("a", 70<<10) + `"}`) },
	} {
		srv := newDirectoryServer(t)
		set(srv)
		d := srv.directory()
		for i := range 3 {
			if _, err := d.Key(t.Context(), srv.URL, id(pubKey(t)), epoch.Add(time.Duration(i)*time.Second)); !errors.Is(err, ErrDirectory) {
				t.Fatalf("%s: Key error = %v", name, err)
			}
		}
		if srv.hits.Load() != 1 {
			t.Errorf("%s: read %d times: the failure was not remembered", name, srv.hits.Load())
		}
		// After five minutes it is tried again.
		_, _ = d.Key(t.Context(), srv.URL, id(pubKey(t)), epoch.Add(6*time.Minute))
		if srv.hits.Load() != 2 {
			t.Errorf("%s: read %d times after the negative cache", name, srv.hits.Load())
		}
	}
}

func TestAnAddressTheGuardRefuses(t *testing.T) {
	srv := newDirectoryServer(t)
	// A client with the strict default does not reach the loopback: the guard of core/outbound stands.
	d := NewDirectory(outbound.New(outbound.KeyDirectories(outbound.Policy{})))
	for _, origin := range []string{srv.URL, "https://127.0.0.1", "https://169.254.169.254", "https://localhost"} {
		if _, err := d.Key(t.Context(), origin, id(pubKey(t)), epoch); !errors.Is(err, ErrDirectory) {
			t.Errorf("%s: Key error = %v", origin, err)
		}
	}
	if srv.hits.Load() != 0 {
		t.Error("the directory on the loopback was reached")
	}
}

func TestTTLFollowsMaxAgeWithinBounds(t *testing.T) {
	d := NewDirectory(nil)
	for in, want := range map[string]time.Duration{
		"": time.Hour, "max-age=600": 10 * time.Minute, "public, max-age=10": 5 * time.Minute, "max-age=999999999": 24 * time.Hour,
		"MAX-AGE=7200": 2 * time.Hour, "max-age=abc": time.Hour, "max-age=-5": time.Hour, "no-store": time.Hour,
	} {
		if got := d.ttl(in); got != want {
			t.Errorf("ttl(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestOneFetchForManyRequests(t *testing.T) {
	srv, pub := newDirectoryServer(t), pubKey(t)
	srv.set(jwk(pub, nil))
	srv.delay = 200 * time.Millisecond
	d := srv.directory()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := d.Key(t.Context(), srv.URL, id(pub), epoch); err != nil {
				t.Errorf("Key: %v", err)
			}
		})
	}
	wg.Wait()
	if srv.hits.Load() != 1 {
		t.Errorf("read %d times for 20 requests", srv.hits.Load())
	}
}

func TestARequestDoesNotWaitLongForADirectory(t *testing.T) {
	srv, pub := newDirectoryServer(t), pubKey(t)
	srv.set(jwk(pub, nil))
	srv.delay = 300 * time.Millisecond
	d := srv.directory()
	d.Wait = 20 * time.Millisecond
	start := time.Now()
	if _, err := d.Key(t.Context(), srv.URL, id(pub), epoch); !errors.Is(err, ErrDirectory) {
		t.Fatalf("Key error = %v", err)
	}
	if time.Since(start) > 250*time.Millisecond {
		t.Error("the request waited for the slow directory")
	}
	// The read goes on, and the next request finds the directory.
	time.Sleep(500 * time.Millisecond)
	if _, err := d.Key(t.Context(), srv.URL, id(pub), epoch); err != nil {
		t.Fatalf("after the read ended: %v", err)
	}
	// A request that is cancelled stops waiting.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	srv2 := newDirectoryServer(t)
	srv2.delay = 300 * time.Millisecond
	if _, err := srv2.directory().Key(ctx, srv2.URL, id(pub), epoch); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled request: %v", err)
	}
}

func TestFetchesAreBounded(t *testing.T) {
	srv := newDirectoryServer(t)
	srv.delay = 300 * time.Millisecond
	srv.set(jwk(pubKey(t), nil))
	d := srv.directory()
	d.Concurrent = 1
	d.Wait = 10 * time.Millisecond
	// One directory is being read: a second origin is refused at once, without a fetch of its own.
	go func() { _, _ = d.Key(t.Context(), srv.URL, "x", epoch) }()
	time.Sleep(50 * time.Millisecond)
	if _, err := d.Key(t.Context(), "https://another.example", id(pubKey(t)), epoch); !errors.Is(err, ErrDirectory) {
		t.Fatalf("a second fetch: %v", err)
	}
	// And a minute's worth of fetches is limited too.
	limited := NewDirectory(srv.client())
	for range 10 {
		limited.limit.Allow()
	}
	if _, err := limited.Key(t.Context(), srv.URL, "x", epoch); !errors.Is(err, ErrDirectory) {
		t.Fatalf("past the rate: %v", err)
	}
}

func TestOnlyAFewDirectoriesAreKept(t *testing.T) {
	d := NewDirectory(failing{})
	d.MaxOrigins = 2
	for i, origin := range []string{"https://a.example", "https://b.example", "https://c.example"} {
		_, _ = d.Key(t.Context(), origin, "x", epoch.Add(time.Duration(i)*time.Second))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, kept := d.entries["https://a.example"]; len(d.entries) != 2 || kept {
		t.Fatalf("kept %d directories, the oldest among them: %v", len(d.entries), kept)
	}
}

type failing struct{}

func (failing) Do(context.Context, outbound.Request) (outbound.Response, error) {
	return outbound.Response{}, errors.New("no")
}

func TestThumbprintIsRFC8037s(t *testing.T) {
	// RFC 8037, appendix A.3: the thumbprint of the Ed25519 public key of appendix A.1.
	if got := Thumbprint("11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"); got != "kPrK_qmxVWaYVA9wwBF6Iuo3vVzz7TxHCTwXBygrS4k" {
		t.Errorf("Thumbprint = %s", got)
	}
	if validThumbprint("abc") || validThumbprint("!!") || !validThumbprint(Thumbprint("x")) {
		t.Error("validThumbprint")
	}
}
