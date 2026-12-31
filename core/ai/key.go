package ai

import (
	"cmp"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
)

// Key is the API key of a provider in clear. Every way of printing, logging or encoding it shows
// "[redacted]", so that it cannot leak through a log line, an error or a response by accident.
type Key struct{ value string }

const redacted = "[redacted]"

// Format implements fmt.Formatter for every verb.
func (Key) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// LogValue implements slog.LogValuer.
func (Key) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalText implements encoding.TextMarshaler, which JSON encoders use.
func (Key) MarshalText() ([]byte, error) { return []byte(redacted), nil }

const (
	maxKey = 512
	// minHinted is the shortest key whose last four characters are shown: of a shorter one they would
	// say too much.
	minHinted = 20
	hinted    = 4
)

// NewKey reads a key a person pasted.
func NewKey(raw string) (Key, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxKey || strings.ContainsFunc(raw, unprintable) {
		return Key{}, invalid("the key must have 1 to %d characters, without spaces", maxKey)
	}
	return Key{raw}, nil
}

// hint is what the admin shows of a key, to tell it from another.
func (k Key) hint() string {
	if len(k.value) < minHinted {
		return ""
	}
	return k.value[len(k.value)-hinted:]
}

// Sealer keeps keys unreadable in the database.
type Sealer struct{ aead cipher.AEAD }

// MinSecretLength is the shortest RUBREL_SECRET_KEY accepted.
const MinSecretLength = 32

// NewSealer returns a Sealer using AES-256-GCM, with a key of its own derived from the operator's by HKDF.
func NewSealer(secret string) (*Sealer, error) {
	if len(secret) < MinSecretLength {
		return nil, fmt.Errorf("RUBREL_SECRET_KEY must have at least %d characters", MinSecretLength)
	}
	derived, err := hkdf.Key(sha256.New, []byte(secret), nil, "rubrel ai provider keys v1", sha256.Size)
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(derived) // a 32-byte key is always valid
	aead, _ := cipher.NewGCM(block)
	return &Sealer{aead}, nil
}

// destination is what a sealed key is bound to. A key sealed for one provider, protocol and address does
// not open for another, even when the row was changed behind the server's back.
func destination(p Provider) []byte {
	return []byte(p.ID + "\x00" + string(p.Kind) + "\x00" + p.BaseURL)
}

func (s *Sealer) seal(k Key, p Provider) []byte {
	nonce := make([]byte, s.aead.NonceSize())
	_, _ = rand.Read(nonce) // crypto/rand.Read never fails
	return s.aead.Seal(nonce, nonce, []byte(k.value), destination(p))
}

// ErrUnreadable is a sealed key that does not open: RUBREL_SECRET_KEY changed, or the row did.
var ErrUnreadable = errors.New("the stored API key cannot be read: enter it again")

func (s *Sealer) open(sealed []byte, p Provider) (Key, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n {
		return Key{}, ErrUnreadable
	}
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], destination(p))
	if err != nil {
		return Key{}, ErrUnreadable
	}
	return Key{string(plain)}, nil
}

// The keys an operator gives in the environment instead of the admin.
const (
	AnthropicKeyEnv = "RUBREL_AI_ANTHROPIC_KEY"
	OpenAIKeyEnv    = "RUBREL_AI_OPENAI_KEY"
	// OpenAIURLEnv is the server OpenAIKeyEnv belongs to, when it is not OpenAI's.
	OpenAIURLEnv = "RUBREL_AI_OPENAI_URL"
)

// EnvKeys are the operator's keys by where they may go. An address typed in the admin never receives
// one unless it is on the origin the operator tied the key to.
type EnvKeys map[envTarget]Key

type envTarget struct {
	kind   Kind
	origin string
}

// EnvKeysFrom reads the operator's keys.
func EnvKeysFrom(getenv func(string) string) (EnvKeys, error) {
	keys := EnvKeys{}
	for _, v := range []struct {
		name, address string
		kind          Kind
	}{
		{AnthropicKeyEnv, Kinds[0].BaseURL, Anthropic},
		{OpenAIKeyEnv, cmp.Or(getenv(OpenAIURLEnv), Kinds[1].BaseURL), OpenAI},
	} {
		u, err := url.Parse(v.address)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return nil, fmt.Errorf("%s must be an address that starts with https://", OpenAIURLEnv)
		}
		raw := getenv(v.name)
		if raw == "" {
			continue
		}
		key, err := NewKey(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", v.name, err)
		}
		keys[envTarget{v.kind, originOf(u)}] = key
	}
	return keys, nil
}

// For returns the operator's key for a provider.
func (e EnvKeys) For(p Provider) (Key, bool) {
	u, err := url.Parse(p.BaseURL)
	if err != nil {
		return Key{}, false
	}
	key, ok := e[envTarget{p.Kind, originOf(u)}]
	return key, ok
}
