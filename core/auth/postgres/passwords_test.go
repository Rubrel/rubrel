package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/permission"
)

// ADR 0097: a new password replaces the row, and what the old one opened ends with it, but the session that
// changes it.
func TestPasswordStore(t *testing.T) {
	db, s, token, now, _ := sessionStore(t)
	ctx := t.Context()
	id := token.OwnerID
	e := event(t, "x")
	ok(t, s.TurnPasswords(ctx, true, e))
	ok(t, s.SetPassword(ctx, id, "$argon2id$1", "", e))
	account, err := s.Account(ctx, id)
	ok(t, err)
	p, err := s.PasswordOf(ctx, account.Email)
	if err != nil || p.UserID != id || p.Hash != "$argon2id$1" {
		t.Fatalf("PasswordOf() = %+v, %v", p, err)
	}
	open := func(name string) error {
		return s.CreateSession(ctx, auth.NewSession{Hash: sessionKey(name), UserID: id, PasswordID: p.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}, e)
	}
	ok(t, open("mine"))
	ok(t, open("other"))
	ok(t, s.SaveChallenge(ctx, auth.Challenge{Hash: sessionKey("c"), UserID: id, PasswordID: p.ID, ExpiresAt: now.Add(time.Minute)}, now))
	if c, err := s.TryChallenge(ctx, sessionKey("c"), 5, now); err != nil || c.PasswordID != p.ID || c.TokenID != "" {
		t.Fatalf("TryChallenge() = %+v, %v", c, err)
	}
	mine, err := s.Session(ctx, sessionKey("mine"))
	if err != nil || !mine.Password || mine.Credential.ID != "" {
		t.Fatalf("Session() = %+v, %v", mine, err)
	}
	ok(t, s.Rehash(ctx, p.ID, "$argon2id$2"))
	ok(t, s.SetPassword(ctx, id, "$argon2id$3", mine.ID, e))
	if _, err := s.Session(ctx, sessionKey("mine")); err != nil {
		t.Errorf("the session that changed it = %v", err)
	}
	if _, err := s.Session(ctx, sessionKey("other")); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("the other session = %v", err)
	}
	if _, err := s.TryChallenge(ctx, sessionKey("c"), 5, now); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("the challenge = %v", err)
	}
	if err := open("late"); err == nil {
		t.Error("the old password opened a session after the change")
	}
	checkReset(t, s, id, now)

	db.Close()
	for name, call := range map[string]func() error{
		"TurnPasswords":  func() error { return s.TurnPasswords(ctx, false, e) },
		"SetPassword":    func() error { return s.SetPassword(ctx, id, "$argon2id$4", "", e) },
		"Rehash":         func() error { return s.Rehash(ctx, id, "$argon2id$4") },
		"Password":       func() error { _, err := s.Password(ctx, id); return err },
		"RemovePassword": func() error { return s.RemovePassword(ctx, id, e) },
		"ResetPassword":  func() error { _, err := s.ResetPassword(ctx, sessionKey("i"), now, "$argon2id$4", e); return err },
	} {
		if err := call(); err == nil || errors.Is(err, permission.ErrNotFound) || errors.Is(err, auth.ErrNotFound) {
			t.Errorf("%s on a closed pool = %v", name, err)
		}
	}
}

func checkReset(t *testing.T, s *Store, id string, now time.Time) {
	t.Helper()
	ctx := t.Context()
	ok(t, s.Invite(ctx, id, accounts.Invitation{Hash: sessionKey("i"), ExpiresAt: now.Add(time.Hour)}, event(t, "x")))
	if _, err := s.ResetPassword(ctx, sessionKey("i"), now, "not a hash", audit.Event{}); err == nil {
		t.Fatal("ResetPassword() took what is not a hash")
	}
	// The code was not used up by the failure.
	p, err := s.ResetPassword(ctx, sessionKey("i"), now, "$argon2id$5", audit.New(ctx, audit.Actor{Kind: audit.User}, "accounts.passwordReset", ""))
	if err != nil || p.UserID != id {
		t.Fatalf("ResetPassword() = %+v, %v", p, err)
	}
	if _, err := s.Session(ctx, sessionKey("mine")); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("a session after the reset = %v", err)
	}
	if _, err := s.ResetPassword(ctx, sessionKey("i"), now, "$argon2id$6", event(t, "x")); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("the code used twice = %v", err)
	}
	ok(t, s.RemovePassword(ctx, id, event(t, "x")))
	if since, err := s.Password(ctx, id); err != nil || !since.IsZero() {
		t.Errorf("Password() = %v, %v", since, err)
	}
}
