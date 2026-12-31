package totp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

// KeyEnv holds the key the secrets of the authenticator apps are sealed under: at least 32 characters, drawn
// at random. Without it nobody can add an app; an app already added still asks for its codes, which then
// cannot be checked, and a recovery code or an administrator helps.
const KeyEnv = "RUBREL_SECRET_KEY"

const minKeyLength = 32

// Sealer keeps the secrets unreadable in the database: AES-256-GCM, with a nonce per record and the account
// as additional data, so that a record copied to another account does not open.
type Sealer struct{ aead cipher.AEAD }

// NewSealer derives a key of its own from the operator's (HKDF-SHA-256).
func NewSealer(key string) (*Sealer, error) {
	if len(key) < minKeyLength {
		return nil, fmt.Errorf("%s must have at least %d characters", KeyEnv, minKeyLength)
	}
	derived, err := hkdf.Key(sha256.New, []byte(key), nil, "rubrel totp secrets v1", sha256.Size)
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(derived) // a 32-byte key is always valid
	aead, _ := cipher.NewGCM(block)
	return &Sealer{aead}, nil
}

func (s *Sealer) seal(secret []byte, userID string) []byte {
	nonce := make([]byte, s.aead.NonceSize())
	_, _ = rand.Read(nonce) // crypto/rand.Read never fails
	return s.aead.Seal(nonce, nonce, secret, []byte(userID))
}

var errUnreadable = errors.New("the secret of the authenticator app cannot be read: " + KeyEnv + " is unset or changed")

func (s *Sealer) open(sealed []byte, userID string) ([]byte, error) {
	if s == nil || len(sealed) < s.aead.NonceSize() {
		return nil, errUnreadable
	}
	n := s.aead.NonceSize()
	secret, err := s.aead.Open(nil, sealed[:n], sealed[n:], []byte(userID))
	if err != nil {
		return nil, errUnreadable
	}
	return secret, nil
}
