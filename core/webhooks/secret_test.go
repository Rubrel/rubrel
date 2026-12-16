package webhooks

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// randomText is a string no scanner takes for a credential: tests draw their secrets.
func randomText(t *testing.T) []byte {
	t.Helper()
	return []byte(rand.Text() + rand.Text())
}

func TestSecretsNeverPrint(t *testing.T) {
	s := newSecret()
	if !strings.HasPrefix(s.Reveal(), "rbl_whk_") || len(s.Reveal()) != len("rbl_whk_")+52 || s.prefix() != s.Reveal()[:12] {
		t.Fatalf("secret %q", s.prefix())
	}
	if newSecret().Reveal() == s.Reveal() {
		t.Error("two secrets are the same")
	}
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("made", "secret", s)
	encoded, err := json.Marshal(map[string]any{"secret": s})
	if err != nil {
		t.Fatal(err)
	}
	for _, shown := range []string{fmt.Sprint(s), fmt.Sprintf("%v %+v %#v %s %x", s, s, s, s, s), logged.String(), string(encoded)} {
		if strings.Contains(shown, s.Reveal()) || !strings.Contains(shown, "[redacted]") {
			t.Errorf("a secret shows as %q", shown)
		}
	}
}

func TestSealer(t *testing.T) {
	key := string(randomText(t))
	sealer, err := NewSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	sealed, again := sealer.Seal([]byte("the secret")), sealer.Seal([]byte("the secret"))
	if bytes.Contains(sealed, []byte("the secret")) || bytes.Equal(sealed, again) {
		t.Error("a sealed secret is readable, or the same twice")
	}
	if plain, err := sealer.Open(sealed); err != nil || string(plain) != "the secret" {
		t.Errorf("Open() = %q, %v", plain, err)
	}
	other, _ := NewSealer(key + "x")
	if _, err := other.Open(sealed); err != ErrUnreadable {
		t.Errorf("another key opened it: %v", err)
	}
	for _, bad := range [][]byte{nil, sealed[:5], append([]byte{sealed[0] ^ 1}, sealed[1:]...)} {
		if _, err := sealer.Open(bad); err != ErrUnreadable {
			t.Errorf("Open(%d bytes) = %v", len(bad), err)
		}
	}
	if _, err := NewSealer(key[:MinKeyLength-1]); err == nil || !strings.Contains(err.Error(), KeyEnv) {
		t.Errorf("a short key: %v", err)
	}
}
