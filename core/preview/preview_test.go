package preview

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

// Spec: ADR-0041. A token is signed, short-lived and scoped to one entry revision.

func signerAt(secret string, now *time.Time) *Signer {
	s := NewSigner([]byte(secret), time.Minute)
	s.now = func() time.Time { return *now }
	return s
}

func TestATokenRoundTrips(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := signerAt("secret", &now)
	rev := time.Unix(1_799_999_000, 123)
	token, expires := s.Sign("articles", "e1", rev)
	if !expires.Equal(now.Add(time.Minute)) {
		t.Errorf("expires %s", expires)
	}
	c, err := s.Verify(token)
	if err != nil || c.Collection != "articles" || c.Entry != "e1" || c.Revision != rev.UnixNano() {
		t.Errorf("%+v %v", c, err)
	}
}

func TestATokenExpires(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := signerAt("secret", &now)
	token, _ := s.Sign("articles", "e1", now)
	now = now.Add(59 * time.Second)
	if _, err := s.Verify(token); err != nil {
		t.Errorf("still valid: %v", err)
	}
	now = now.Add(2 * time.Second)
	if _, err := s.Verify(token); !errors.Is(err, ErrExpired) {
		t.Errorf("expired: %v", err)
	}
}

func TestForgedAndMalformedTokensAreInvalid(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	s := signerAt("secret", &now)
	token, _ := s.Sign("articles", "e1", now)
	body, sig, _ := strings.Cut(token, ".")
	other := signerAt("other secret", &now)
	otherToken, _ := other.Sign("articles", "e1", now)
	for name, bad := range map[string]string{
		"empty": "", "no dot": "abc", "other key": otherToken, "tampered body": body + "x." + sig,
		"tampered signature": body + "." + sig + "x", "signature not base64": body + ".!!", "too long": strings.Repeat("a", 2000) + "." + sig,
		"body not base64": "!!." + sig,
	} {
		if _, err := s.Verify(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A correctly signed body that is not claims.
	notClaims := signedBody(s, "not json")
	empty := signedBody(s, `{"c":"","e":"","x":9999999999}`)
	for name, tok := range map[string]string{"not json": notClaims, "no entry": empty} {
		if _, err := s.Verify(tok); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func signedBody(s *Signer, payload string) string {
	body := strings.TrimRight(encode(payload), "=")
	return body + "." + encode(string(s.mac(body)))
}

func TestEmptySecretGivesAKeyOfItsOwn(t *testing.T) {
	a, b := NewSigner(nil, 0), NewSigner(nil, 0)
	token, _ := a.Sign("c", "e", time.Now())
	if _, err := a.Verify(token); err != nil {
		t.Errorf("own token: %v", err)
	}
	if _, err := b.Verify(token); err == nil {
		t.Error("another process's random key must not verify it")
	}
	if a.ttl != DefaultTTL {
		t.Errorf("ttl %s", a.ttl)
	}
}

func encode(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
