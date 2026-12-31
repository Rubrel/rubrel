package passwords

import (
	"errors"
	"strings"
	"testing"
)

const fake = "a fake password for tests"

// ADR 0097: a hash is Argon2id with its parameters, salted, and checks the same characters whatever the
// system that typed them.
func TestHashes(t *testing.T) {
	restore := CostOfAServer()
	defer restore()
	made := hash(fake)
	if !strings.HasPrefix(made, "$argon2id$v=19$m=32768,t=2,p=1$") || made == hash(fake) || strings.Contains(made, fake) {
		t.Fatalf("hash() = %q", made)
	}
	for password, want := range map[string]bool{fake: true, fake + " ": false, "": false, strings.ToUpper(fake): false} {
		if right, old, err := matches(password, made); err != nil || right != want || old {
			t.Errorf("matches(%q) = %v, %v, %v", password, right, old, err)
		}
	}
	defer Cost(64, 1)()
	if right, old, err := matches(fake, made); err != nil || !right || !old {
		t.Errorf("a hash of another cost = %v, %v, %v", right, old, err)
	}
	if right, _, err := matches("e\u0301te\u0301 2026 a\u0300 Paris", hash("\u00e9t\u00e9 2026 \u00e0 Paris")); err != nil || !right {
		t.Errorf("decomposed accents = %v, %v", right, err)
	}
}

func FuzzParse(f *testing.F) {
	const tail = "$c2FsdHNhbHRzYWx0c2FsdA$a2V5a2V5a2V5a2V5a2V5a2V5"
	for _, s := range []string{
		"", "$argon2id$v=19$m=64,t=1,p=1" + tail, "$argon2i$v=19$m=64,t=1,p=1" + tail, "$argon2id$v=16$m=64,t=1,p=1" + tail,
		"$argon2id$v=19$m=99999999,t=1,p=1" + tail, "$argon2id$v=19$m=64,t=0,p=1" + tail, "$argon2id$v=19$m=64,t=1,p=9" + tail,
		"$argon2id$v=19$m=064,t=1,p=1" + tail, "$argon2id$v=19$m=64,t=1" + tail, "$argon2id$v=19$m=64,t=1,p=1$c2FsdA$a2V5",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, stored string) {
		c, salt, key, err := parse(stored)
		if err != nil {
			if !errors.Is(err, errMalformed) || c != (cost{}) {
				t.Fatalf("parse(%q) = %+v, %v", stored, c, err)
			}
			return
		}
		if format(c, salt, key) != stored || c.memory > most.memory || c.passes > most.passes || c.threads > most.threads {
			t.Fatalf("parse(%q) = %+v", stored, c)
		}
	})
}

func TestParse(t *testing.T) {
	good := hash(fake)
	if _, _, _, err := parse(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{good + "$", good[1:], good + "=", strings.Replace(good, "m=64", "m=9999999", 1), strings.Replace(good, "t=1", "t=1,x=1", 1)} {
		if _, _, err := matches(fake, bad); !errors.Is(err, errMalformed) {
			t.Errorf("matches(%q) = %v", bad, err)
		}
	}
}

// ADR 0097: long enough and not among the most used; no kind of character is asked for.
func TestWhatAPasswordMayBe(t *testing.T) {
	for password, good := range map[string]bool{
		fake: true, "éééééééééééé": true, "aaaa bbbb cccc": true,
		"": false, "elevenchars": false, "éééééééé": false, "1Q2W3E4R5T6Y": false, "qwertyqwerty": false,
		strings.Repeat("a", maxBytes): true, strings.Repeat("a", maxBytes+1): false, "not text \xff\xfe at all": false,
	} {
		if err := check(password); (err == nil) != good || (err != nil && !errors.Is(err, ErrInvalid)) {
			t.Errorf("check(%q) = %v", password, err)
		}
	}
	if n := len(common()); n < 1000 {
		t.Errorf("%d common passwords", n)
	}
}
