package webhooks

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// ADR 0077: the signature covers the time and the body, so neither can be changed, and an old request
// does not pass for a new one.
func TestSignAndVerify(t *testing.T) {
	secret := string(randomText(t))
	now := time.Unix(1_800_000_000, 0)
	body := []byte(`{"event":"entry.published"}`)
	header := Sign(secret, now, body)
	if !strings.HasPrefix(header, "t=1800000000,v1=") {
		t.Fatalf("Sign() = %q", header)
	}
	if err := Verify(secret, header, body, now.Add(time.Minute), Tolerance); err != nil {
		t.Fatalf("Verify() = %v", err)
	}
	cases := []struct {
		name   string
		secret string
		header string
		body   string
		at     time.Time
		want   error
	}{
		{"other secret", secret + "x", header, string(body), now, ErrSignatureMismatch},
		{"body changed", secret, header, string(body) + " ", now, ErrSignatureMismatch},
		{"time changed", secret, strings.Replace(header, "t=1800000000", "t=1800000001", 1), string(body), now, ErrSignatureMismatch},
		{"too old", secret, header, string(body), now.Add(Tolerance + time.Second), ErrSignatureStale},
		{"from the future", secret, header, string(body), now.Add(-Tolerance - time.Second), ErrSignatureStale},
		{"no time", secret, "v1=00", string(body), now, ErrSignatureFormat},
		{"time not a number", secret, "t=soon,v1=00", string(body), now, ErrSignatureFormat},
		{"no signature", secret, "t=1800000000", string(body), now, ErrSignatureFormat},
		{"signature not hex", secret, "t=1800000000,v1=zz", string(body), now, ErrSignatureFormat},
		{"empty", secret, "", string(body), now, ErrSignatureFormat},
	}
	for _, c := range cases {
		if err := Verify(c.secret, c.header, []byte(c.body), c.at, Tolerance); !errors.Is(err, c.want) {
			t.Errorf("%s: Verify() = %v, want %v", c.name, err, c.want)
		}
	}
	// A header that lists several signatures, as when a secret is rotated, passes if one matches.
	rotated := "t=1800000000,v1=00,v1=" + strings.TrimPrefix(header, "t=1800000000,v1=")
	if err := Verify(secret, rotated, body, now, Tolerance); err != nil {
		t.Errorf("Verify(two signatures) = %v", err)
	}
	// Each attempt is signed again at its own time: the signature differs, the body does not.
	if Sign(secret, now.Add(time.Second), body) == header {
		t.Error("two times gave one signature")
	}
}
