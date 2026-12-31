package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/audit"
)

// Sign-in codes (ADR 0052): an administrator invites a person, or gives access back, with a code that
// works once, for three days, and is exchanged for a personal token.

const (
	// InvitationLifetime is how long a sign-in code works.
	InvitationLifetime = 72 * time.Hour
	// invitedTokenLifetime is how long the token a code is exchanged for works.
	invitedTokenLifetime = 90 * 24 * time.Hour
	codePrefix           = "rbi_"
)

// NewInviteCode draws a sign-in code, and returns it with the hash to store.
func NewInviteCode() (Secret, []byte) {
	b := make([]byte, randomBytes)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	code := Secret{codePrefix + encoding.EncodeToString(b)}
	return code, hash(code.value)
}

// recoveryCodes is how many recovery codes an account gets.
const recoveryCodes = 10

// NewRecoveryCodes draws the recovery codes of an account, and returns them with the hashes to store.
func NewRecoveryCodes() (codes []string, hashes [][]byte) {
	for range recoveryCodes {
		code, hash := NewInviteCode()
		codes, hashes = append(codes, code.Reveal()), append(hashes, hash)
	}
	return codes, hashes
}

// HashCode returns the hash a sign-in or recovery code is stored under, and whether code has the form of one.
func HashCode(code string) ([]byte, bool) {
	code = strings.TrimSpace(code)
	return hash(code), strings.HasPrefix(code, codePrefix)
}

// Redeem exchanges a sign-in code for a personal token of its account, shown once. A code that is
// unknown, used or expired, or whose account is disabled, is ErrInvalidToken. Failures count against
// the sign-in rate limit and are audited.
func (s *Sessions) Redeem(ctx context.Context, code string, from netip.Addr) (Secret, error) {
	now := s.tokens.now()
	if wait := s.attempts.take(ctx, from); wait > 0 {
		return Secret{}, RateLimitError{RetryAfter: wait}
	}
	secret := newSecret(Personal)
	t := Token{Kind: Personal, Name: "Sign-in code", DisplayPrefix: secret.value[:displayLength], ExpiresAt: now.Add(invitedTokenLifetime)}
	err := ErrNotFound
	if stored, ok := HashCode(code); ok {
		e := audit.New(ctx, audit.Actor{Kind: audit.User}, "accounts.redeem", "")
		e.Address = from
		err = s.store.RedeemInvitation(ctx, stored, now, t, hash(secret.value), e)
	}
	if errors.Is(err, ErrNotFound) {
		e := audit.New(ctx, audit.Actor{Kind: audit.Anonymous}, "session.redeemRefused", "")
		e.Address = from
		if err := s.store.Append(ctx, e); err != nil {
			return Secret{}, err
		}
		return Secret{}, ErrInvalidToken
	}
	if err != nil {
		return Secret{}, err
	}
	s.attempts.giveBack(ctx, from)
	return secret, nil
}
