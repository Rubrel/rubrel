package webhooks

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"log/slog"
)

// KeyEnv holds the key the signing secrets are sealed with in the database: at least 32 characters,
// drawn at random. Without it the webhooks are off, rather than their secrets kept in the clear.
const KeyEnv = "RUBREL_SECRET_KEY"

// MinKeyLength is the shortest key accepted.
const MinKeyLength = 32

// Secret is a signing secret in clear. It is returned once, when it is made; every way of printing,
// logging or encoding it shows "[redacted]", so it cannot leak through a log line or a response by
// accident (the same care as auth.Secret).
type Secret struct{ value string }

const redacted = "[redacted]"

// Reveal returns the secret, to be shown once to the person who asked for it.
func (s Secret) Reveal() string { return s.value }

// Format implements fmt.Formatter for every verb.
func (Secret) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalText implements encoding.TextMarshaler, which JSON encoders use.
func (Secret) MarshalText() ([]byte, error) { return []byte(redacted), nil }

var encoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// tagPrefix is recognizable by gitleaks and GitHub secret scanning, like the tokens of ADR 0013.
const (
	tagPrefix     = "rbl_whk_"
	prefixDisplay = len(tagPrefix) + 4
)

func newSecret() Secret {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	return Secret{tagPrefix + encoding.EncodeToString(b)}
}

func (s Secret) prefix() string { return s.value[:prefixDisplay] }

// Sealer keeps secrets unreadable in the database.
type Sealer interface {
	Seal(plain []byte) []byte
	Open(sealed []byte) ([]byte, error)
}

type gcmSealer struct{ aead cipher.AEAD }

// NewSealer returns a Sealer using AES-256-GCM with a key derived from the operator's.
func NewSealer(key string) (Sealer, error) {
	if len(key) < MinKeyLength {
		return nil, fmt.Errorf("%s must have at least %d characters", KeyEnv, MinKeyLength)
	}
	derived := sha256.Sum256([]byte("rubrel webhooks v1\x00" + key))
	block, _ := aes.NewCipher(derived[:]) // a 32-byte key is always valid
	aead, _ := cipher.NewGCM(block)
	return gcmSealer{aead}, nil
}

func (g gcmSealer) Seal(plain []byte) []byte {
	nonce := make([]byte, g.aead.NonceSize())
	_, _ = rand.Read(nonce)
	return g.aead.Seal(nonce, nonce, plain, nil)
}

// ErrUnreadable is a sealed secret the key does not open: the key changed.
var ErrUnreadable = errors.New("the signing secret cannot be read with this key")

func (g gcmSealer) Open(sealed []byte) ([]byte, error) {
	n := g.aead.NonceSize()
	if len(sealed) < n {
		return nil, ErrUnreadable
	}
	plain, err := g.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return nil, ErrUnreadable
	}
	return plain, nil
}
