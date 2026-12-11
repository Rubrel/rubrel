package imgproxy

import (
	"errors"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/media"
)

// Tests of the imgproxy URL signer (F-MED-03, ADR 0026). The expected signatures were computed
// outside Go, with openssl, following imgproxy's documented algorithm:
//
//	(printf %s "$SALT" | xxd -r -p; printf %s "$PATH") |
//	  openssl dgst -sha256 -mac HMAC -macopt hexkey:$KEY -binary | base64 | tr '+/' '-_' | tr -d '='
//
// The key and salt are obviously fake test values ("kkkkkkkk" and "ssss" in hex).

var testConfig = Config{
	BaseURL: "https://img.example.test/",
	Key:     "6b6b6b6b6b6b6b6b",
	Salt:    "73737373",
	Source:  "local:///",
}

func photo() media.Asset {
	return media.Asset{
		StorageKey: "originals/abc.jpg",
		Width:      1200, Height: 800,
		FocalPoint: media.FocalPoint{X: 0.25, Y: 0.75},
		Crops:      map[string]media.Rect{"hero": {X: 10, Y: 20, Width: 300, Height: 150}},
	}
}

func TestURLMatchesImgproxySignatures(t *testing.T) {
	u, err := New(testConfig)
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	const base = "https://img.example.test/"
	cases := map[string]struct {
		variant media.Variant
		want    string
	}{
		"fill around the focal point": {
			media.Variant{Width: 300, Height: 200, Format: "webp"},
			"Fmk9Fpc9942uViCVjBNBX0cuSrHsYQe55jB3ik6t8qE/rs:fill:300:200/g:fp:0.25:0.75/bG9jYWw6Ly8vb3JpZ2luYWxzL2FiYy5qcGc.webp",
		},
		"named crop": {
			media.Variant{Width: 600, Crop: "hero"},
			"dShgD8vQobS_hsze46HjdlFxZFXxUCcRc-CuLgnW4bA/c:300:150:nowe:10:20/rs:fit:600:0/bG9jYWw6Ly8vb3JpZ2luYWxzL2FiYy5qcGc",
		},
		"width only": {
			media.Variant{Width: 800, Format: "avif"},
			"Iq0qx1fHx-c9pQ-GBc8tPvgsY3rSb4EOSVeD1enzhpQ/rs:fit:800:0/bG9jYWw6Ly8vb3JpZ2luYWxzL2FiYy5qcGc.avif",
		},
	}
	for name, tc := range cases {
		got, err := u.URL(photo(), tc.variant)
		if err != nil || got != base+tc.want {
			t.Errorf("%s: URL() = %q, %v\nwant %q", name, got, err, base+tc.want)
		}
	}
}

func TestURLSignatureCoversThePath(t *testing.T) {
	u, _ := New(testConfig)
	a, b := photo(), photo()
	b.StorageKey = "originals/abd.jpg"
	first, _ := u.URL(a, media.Variant{Width: 100})
	second, _ := u.URL(b, media.Variant{Width: 100})
	sig := func(s string) string {
		return strings.SplitN(strings.TrimPrefix(s, "https://img.example.test/"), "/", 2)[0]
	}
	if sig(first) == sig(second) {
		t.Fatal("two sources share a signature")
	}
	other := testConfig
	other.Salt = "74747474"
	v, _ := New(other)
	third, _ := v.URL(a, media.Variant{Width: 100})
	if sig(first) == sig(third) {
		t.Fatal("the salt does not change the signature")
	}
}

func TestURLRefusesInvalidVariants(t *testing.T) {
	u, _ := New(testConfig)
	doc := media.Asset{StorageKey: "originals/a.pdf", MIMEType: "application/pdf"}
	cases := map[string]struct {
		asset   media.Asset
		variant media.Variant
		want    error
	}{
		"not an image":     {doc, media.Variant{Width: 10}, media.ErrInvalid},
		"negative width":   {photo(), media.Variant{Width: -1}, media.ErrInvalid},
		"huge height":      {photo(), media.Variant{Height: MaxSide + 1}, media.ErrInvalid},
		"unknown format":   {photo(), media.Variant{Width: 10, Format: "svg"}, media.ErrInvalid},
		"format traversal": {photo(), media.Variant{Width: 10, Format: "../x"}, media.ErrInvalid},
		"unknown crop":     {photo(), media.Variant{Width: 10, Crop: "square"}, media.ErrNotFound},
	}
	for name, tc := range cases {
		if got, err := u.URL(tc.asset, tc.variant); !errors.Is(err, tc.want) || got != "" {
			t.Errorf("%s: URL() = %q, %v; want %v", name, got, err, tc.want)
		}
	}
}

func TestNewFailsClosed(t *testing.T) {
	with := func(change func(*Config)) Config {
		c := testConfig
		change(&c)
		return c
	}
	cases := map[string]Config{
		"no key":              with(func(c *Config) { c.Key = "" }),
		"no salt":             with(func(c *Config) { c.Salt = "" }),
		"key not hex":         with(func(c *Config) { c.Key = "not-hex" }),
		"no base URL":         with(func(c *Config) { c.BaseURL = "" }),
		"base URL not http":   with(func(c *Config) { c.BaseURL = "ftp://img.example.test" }),
		"base URL with query": with(func(c *Config) { c.BaseURL = "https://img.example.test/?a=1" }),
		"relative base URL":   with(func(c *Config) { c.BaseURL = "/img" }),
		"http source":         with(func(c *Config) { c.Source = "https://attacker.example/" }),
		"no source":           with(func(c *Config) { c.Source = "" }),
	}
	for name, cfg := range cases {
		if _, err := New(cfg); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: New() = %v, want ErrConfig", name, err)
		}
	}
	if _, err := New(with(func(c *Config) { c.Source = "s3://media-bucket/" })); err != nil {
		t.Fatalf("New() with an S3 source = %v", err)
	}
}

func TestConfigFromEnv(t *testing.T) {
	env := map[string]string{
		"RUBREL_IMGPROXY_URL": "https://img.example.test", "RUBREL_IMGPROXY_KEY": "6b6b",
		"RUBREL_IMGPROXY_SALT": "7373", "RUBREL_IMGPROXY_SOURCE": "local:///",
	}
	got := ConfigFromEnv(func(name string) string { return env[name] })
	want := Config{BaseURL: "https://img.example.test", Key: "6b6b", Salt: "7373", Source: "local:///"}
	if got != want {
		t.Fatalf("ConfigFromEnv() = %+v, want %+v", got, want)
	}
}
