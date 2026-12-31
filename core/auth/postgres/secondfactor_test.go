package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/permission"
)

// ADR 0096: the tries at a challenge are counted, and it is closed once.
func TestChallengeStore(t *testing.T) {
	db, s, token, now, _ := sessionStore(t)
	ctx := t.Context()
	id := token.OwnerID
	c := auth.Challenge{Hash: sessionKey("c"), UserID: id, TokenID: token.ID, ExpiresAt: now.Add(time.Minute)}
	ok(t, s.SaveChallenge(ctx, c, now))
	for range 2 {
		if got, err := s.TryChallenge(ctx, c.Hash, 2, now); err != nil || got.UserID != id || got.TokenID != token.ID {
			t.Fatalf("TryChallenge() = %+v, %v", got, err)
		}
	}
	for name, try := range map[string]struct {
		limit int
		at    time.Time
	}{"too often": {2, now}, "too late": {9, c.ExpiresAt}} {
		if _, err := s.TryChallenge(ctx, c.Hash, try.limit, try.at); !errors.Is(err, auth.ErrNotFound) {
			t.Errorf("%s = %v", name, err)
		}
	}
	ok(t, s.CloseChallenge(ctx, c.Hash))
	if err := s.CloseChallenge(ctx, c.Hash); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("closed twice = %v", err)
	}

	db.Close()
	for name, call := range map[string]func() error{
		"Factors":            func() error { _, err := s.Factors(ctx, id); return err },
		"SaveChallenge":      func() error { return s.SaveChallenge(ctx, c, now) },
		"CloseChallenge":     func() error { return s.CloseChallenge(ctx, c.Hash) },
		"RemoveSecondFactor": func() error { return s.RemoveSecondFactor(ctx, id, "", audit.Event{}) },
		"ClearFactors":       func() error { return s.ClearFactors(ctx, id, audit.Event{}) },
		"RenewRecoveryCodes": func() error { return s.RenewRecoveryCodes(ctx, id, nil, audit.Event{}) },
		"SecondFactor":       func() error { _, err := s.SecondFactor(ctx, id); return err },
	} {
		if err := call(); err == nil || errors.Is(err, permission.ErrNotFound) || errors.Is(err, auth.ErrNotFound) {
			t.Errorf("%s on a closed pool = %v", name, err)
		}
	}
}

// ADR 0096: a pending app is confirmed as it was verified, until it is too late, and leaves the session that
// proved it as the only one.
func TestAppStore(t *testing.T) {
	_, s, token, now, open := sessionStore(t)
	ctx := t.Context()
	id := token.OwnerID
	ok(t, open("mine", token.ID, now))
	ok(t, open("other", token.ID, now))
	mine, err := s.Session(ctx, sessionKey("mine"))
	ok(t, err)
	sealed, codes := []byte("sealed"), [][]byte{sessionKey("r1")}
	ok(t, s.SavePending(ctx, id, sealed, now.Add(time.Minute)))
	if a, err := s.App(ctx, id, now.Add(time.Minute)); err != nil || a.Pending != nil || a.Secret != nil || a.Email == "" {
		t.Fatalf("an expired pending app = %+v, %v", a, err)
	}
	if _, err := s.Confirm(ctx, id, mine.ID, []byte("another"), 5, codes, event(t, "x")); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("Confirm() of another app = %v", err)
	}
	if first, err := s.Confirm(ctx, id, mine.ID, sealed, 5, codes, event(t, "x")); err != nil || !first {
		t.Fatalf("Confirm() = %v, %v", first, err)
	}
	if r, err := s.Session(ctx, sessionKey("mine")); err != nil || !r.Proven || !r.Factors.TOTP {
		t.Fatalf("the session = %+v, %v", r, err)
	}
	if _, err := s.Session(ctx, sessionKey("other")); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("another session = %v", err)
	}
	checkSteps(t, s, id)
	if err := s.SavePending(ctx, "00000000-0000-0000-0000-000000000000", sealed, now); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("SavePending() without an account = %v", err)
	}
}

// A step is used once, and never goes back.
func checkSteps(t *testing.T, s *Store, id string) {
	t.Helper()
	for _, step := range []struct {
		step int64
		used bool
	}{{5, false}, {4, false}, {6, true}, {6, false}} {
		if used, err := s.UseStep(t.Context(), id, step.step); err != nil || used != step.used {
			t.Errorf("UseStep(%d) = %v, %v", step.step, used, err)
		}
	}
}

// ADR 0096: recovery codes are renewed, used once, and go with the last factor; `rubrel recover` removes all.
func TestRecoveryCodesFollowTheFactors(t *testing.T) {
	_, s, token, now, open := sessionStore(t)
	ctx := t.Context()
	id := token.OwnerID
	add := func(codes [][]byte) {
		t.Helper()
		ok(t, open("mine", token.ID, now))
		mine, err := s.Session(ctx, sessionKey("mine"))
		ok(t, err)
		ok(t, s.SavePending(ctx, id, []byte("sealed"), time.Now().Add(time.Hour)))
		_, err = s.Confirm(ctx, id, mine.ID, []byte("sealed"), 1, codes, event(t, "x"))
		ok(t, err)
	}
	left := func(want int) {
		t.Helper()
		if f, err := s.SecondFactor(ctx, id); err != nil || f.RecoveryCodes != want {
			t.Fatalf("SecondFactor() = %+v, %v, want %d codes", f, err, want)
		}
	}
	add([][]byte{sessionKey("r1")})
	ok(t, s.RenewRecoveryCodes(ctx, id, [][]byte{sessionKey("r2"), sessionKey("r3")}, event(t, "x")))
	left(2)
	for code, want := range map[string]bool{"r1": false, "r2": true} {
		if used, err := s.UseRecoveryCode(ctx, id, sessionKey(code)); err != nil || used != want {
			t.Errorf("UseRecoveryCode(%s) = %v, %v", code, used, err)
		}
	}
	left(1)
	ok(t, s.RemoveSecondFactor(ctx, id, "", event(t, "x")))
	left(0)
	if _, err := s.Session(ctx, sessionKey("mine")); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("the session = %v", err)
	}
	if err := s.RemoveSecondFactor(ctx, id, "", event(t, "x")); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("removed twice = %v", err)
	}
	add([][]byte{sessionKey("r4")})
	ok(t, s.ClearFactors(ctx, id, event(t, "x")))
	left(0)
	if f, err := s.Factors(ctx, id); err != nil || f.TOTP || f.Passkey {
		t.Fatalf("Factors() = %+v, %v", f, err)
	}
}
