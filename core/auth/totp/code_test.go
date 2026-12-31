package totp

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The test key of RFC 6238, appendix B, for HMAC-SHA-1; its codes have 8 digits, of which ours are the last 6.
var rfcKey = []byte("12345678901234567890")

// F-USR-02, ADR 0096: the vectors of RFC 6238.
func TestCodesFollowTheRFC(t *testing.T) {
	for at, want := range map[int64]string{
		59: "94287082", 1111111109: "07081804", 1111111111: "14050471", 1234567890: "89005924",
		2000000000: "69279037", 20000000000: "65353130",
	} {
		if got := codeAt(rfcKey, stepAt(time.Unix(at, 0))); got != want[2:] {
			t.Errorf("code at %d = %s, want %s", at, got, want[2:])
		}
	}
}

// ADR 0096: a code is accepted in its step and one step around it, no further.
func TestTheWindow(t *testing.T) {
	now := time.Unix(1_700_000_010, 0)
	for offset := int64(-3); offset <= 3; offset++ {
		step, ok := match(rfcKey, codeAt(rfcKey, stepAt(now)+offset), now)
		if want := offset >= -window && offset <= window; ok != want || (ok && step != stepAt(now)+offset) {
			t.Errorf("a code %d steps away = %d, %v", offset, step, ok)
		}
	}
}

func FuzzACodeAsTyped(f *testing.F) {
	for _, seed := range []string{"123456", " 123 456 ", "", "12345", "１２３４５６", "12345a", "-12345", "1234567", "\x00\xff"} {
		f.Add(seed)
	}
	now := time.Unix(1_700_000_010, 0)
	f.Fuzz(func(t *testing.T, typed string) {
		code := clean(typed)
		if code == "" {
			return
		}
		if len(code) != digits || strings.Trim(code, "0123456789") != "" || clean(code) != code {
			t.Fatalf("clean(%q) = %q", typed, code)
		}
		step, ok := match(rfcKey, code, now)
		if ok && codeAt(rfcKey, step) != code {
			t.Fatalf("match(%q) = %d", code, step)
		}
	})
}

// ADR 0096: a sealed secret opens with the same key and for the same account only.
func TestSealedSecrets(t *testing.T) {
	const key = "a-fake-key-for-tests-0123456789abcdef"
	if _, err := NewSealer("short"); err == nil || !strings.Contains(err.Error(), KeyEnv) || strings.Contains(err.Error(), "short") {
		t.Fatalf("NewSealer(short) = %v", err)
	}
	s, err := NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewSealer(key + "2")
	if err != nil {
		t.Fatal(err)
	}
	sealed := s.seal(rfcKey, "ada")
	if bytes.Contains(sealed, rfcKey) || bytes.Equal(sealed, s.seal(rfcKey, "ada")) {
		t.Fatal("the secret shows, or a nonce was used twice")
	}
	if got, err := s.open(sealed, "ada"); err != nil || !bytes.Equal(got, rfcKey) {
		t.Fatalf("open() = %q, %v", got, err)
	}
	var none *Sealer
	altered := bytes.Clone(sealed)
	altered[len(altered)-1] ^= 1
	for name, open := range map[string]func() ([]byte, error){
		"another account": func() ([]byte, error) { return s.open(sealed, "eve") },
		"another key":     func() ([]byte, error) { return other.open(sealed, "ada") },
		"altered":         func() ([]byte, error) { return s.open(altered, "ada") },
		"cut short":       func() ([]byte, error) { return s.open(sealed[:4], "ada") },
		"no key":          func() ([]byte, error) { return none.open(sealed, "ada") },
	} {
		if got, err := open(); !errors.Is(err, errUnreadable) || got != nil {
			t.Errorf("%s: open() = %q, %v", name, got, err)
		}
	}
	if strings.Contains(fmt.Sprint(errUnreadable), key) {
		t.Fatal("the key shows in an error")
	}
}
