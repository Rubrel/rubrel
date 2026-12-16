package postgres

import (
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
)

func sessionKey(name string) []byte {
	h := sha256.Sum256([]byte(name))
	return h[:]
}

// sessionStore is a store with one token, and a function that opens a named session of a token.
func sessionStore(t *testing.T) (*pgxpool.Pool, *Store, auth.Token, time.Time, func(string, string, time.Time) error) {
	t.Helper()
	db, s := testStore(t)
	ctx := t.Context()
	owner := newUser(t, s, "admin@example.com")
	at := time.Now().UTC().Truncate(time.Second)
	token, err := s.CreateToken(ctx, auth.Token{Kind: auth.Personal, OwnerID: owner, Name: "t", DisplayPrefix: "rbl_pat_abcd",
		ExpiresAt: at.Add(24 * time.Hour)}, make([]byte, sha256.Size), audit.New(ctx, by, "tokens.create", ""))
	if err != nil {
		t.Fatal(err)
	}
	open := func(name, tokenID string, now time.Time) error {
		return s.CreateSession(ctx, auth.NewSession{Hash: sessionKey(name), UserID: owner, TokenID: tokenID, CreatedAt: now,
			ExpiresAt: now.Add(time.Hour)}, audit.New(ctx, by, "session.signIn", tokenID))
	}
	return db, s, token, at, open
}

// ADR 0046: a session is stored under the hash of its secret, follows its token, and every change is
// audited; expired sessions are forgotten when a new one opens.
func TestSessionsRoundTrip(t *testing.T) {
	db, s, token, at, open := sessionStore(t)
	ctx, key, owner := t.Context(), sessionKey, token.OwnerID
	if err := open("old", token.ID, at.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := open("new", token.ID, at); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, key("old")); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("expired session = %v, want ErrNotFound", err)
	}
	stored, err := s.Session(ctx, key("new"))
	if err != nil || !stored.ReauthenticatedAt.Equal(at) {
		t.Fatalf("Session() = %+v, %v", stored, err)
	}
	if err := s.Reauthenticated(ctx, stored.ID, at.Add(time.Second), audit.New(ctx, by, "session.reauth", stored.ID)); err != nil {
		t.Fatal(err)
	}
	if proven, _ := s.Session(ctx, key("new")); !proven.ReauthenticatedAt.Equal(at.Add(time.Second)) {
		t.Fatalf("reauthenticated at %v", proven.ReauthenticatedAt)
	}
	if err := s.TouchSession(ctx, key("new"), at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	r, err := s.Session(ctx, key("new"))
	if err != nil || !r.LastSeenAt.Equal(at.Add(time.Minute)) || !r.ExpiresAt.Equal(at.Add(time.Hour)) ||
		r.Email != "admin@example.com" || r.Name != "Test user" || r.Credential.ID != token.ID ||
		r.Credential.OwnerID != owner || r.Credential.OwnerDisabled || !r.Credential.RevokedAt.IsZero() {
		t.Fatalf("Session() = %+v, %v", r, err)
	}
	if err := s.DeleteSession(ctx, key("new"), audit.New(ctx, by, "session.signOut", "")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, key("new")); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("signed out session = %v", err)
	}
	if err := s.Append(ctx, audit.New(ctx, audit.Actor{Kind: audit.Anonymous}, "session.signInRefused", "")); err != nil {
		t.Fatal(err)
	}
	if countEvents(t, db, "session.signIn") != 2 || countEvents(t, db, "session.signOut") != 1 || countEvents(t, db, "session.signInRefused") != 1 {
		t.Fatal("missing audit events")
	}
}

// Deleting a token deletes its sessions; a failing database is reported.
func TestSessionsFollowTheirToken(t *testing.T) {
	db, s, token, at, open := sessionStore(t)
	ctx, key := t.Context(), sessionKey
	if err := open("cascade", token.ID, at); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM api_tokens WHERE id = $1`, token.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, key("cascade")); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("session of a deleted token = %v", err)
	}
	if err := open("orphan", token.ID, at); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("session of no token = %v", err)
	}
	db.Close()
	if err := s.DeleteSession(ctx, key("new"), audit.Event{}); err == nil {
		t.Fatal("DeleteSession() on a closed pool = nil")
	}
	if err := open("closed", token.ID, at); err == nil {
		t.Fatal("CreateSession() on a closed pool = nil")
	}
}
