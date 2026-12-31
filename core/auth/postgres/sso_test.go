package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/sso"
	"github.com/rubrel/rubrel/core/permission"
)

// ADR 0097: a request to the provider is taken once, while it lasts, and expired ones are forgotten.
func TestSSORequestStore(t *testing.T) {
	db, s, token, now, _ := sessionStore(t)
	ctx := t.Context()
	save := func(name, user string, lasts time.Duration) {
		t.Helper()
		ok(t, s.SaveSSORequest(ctx, sso.Request{Hash: sessionKey(name), UserID: user, Nonce: "n", Verifier: "v", ExpiresAt: now.Add(lasts)}, now))
	}
	save("late", "", -time.Minute)
	if _, err := s.TakeSSORequest(ctx, sessionKey("late"), now); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("an expired request = %v", err)
	}
	save("link", token.OwnerID, time.Minute)
	if r, err := s.TakeSSORequest(ctx, sessionKey("link"), now); err != nil || r.UserID != token.OwnerID || r.Nonce != "n" || r.Verifier != "v" {
		t.Fatalf("TakeSSORequest() = %+v, %v", r, err)
	}
	if _, err := s.TakeSSORequest(ctx, sessionKey("link"), now); !errors.Is(err, permission.ErrNotFound) {
		t.Errorf("a request taken twice = %v", err)
	}
	var left int
	ok(t, db.QueryRow(ctx, `SELECT count(*) FROM sso_requests`).Scan(&left))
	if left != 0 {
		t.Errorf("%d requests left", left)
	}
}

// ADR 0097: an account made for someone has their roles or is not made, and later only the managed ones follow.
func TestLinkedAccounts(t *testing.T) {
	_, s, _, now, _ := sessionStore(t)
	ctx := t.Context()
	ada := sso.NewIdentity{Issuer: "https://id.example.test", Subject: "ada", Email: "ada@acme.test"}
	if _, err := s.CreateLinked(ctx, ada, "Ada", []string{"ai_agent", "none"}, event(t, "x")); !errors.Is(err, permission.ErrInvalid) {
		t.Fatalf("no role for people = %v", err)
	}
	made, err := s.CreateLinked(ctx, ada, "Ada", []string{"editor"}, event(t, "x"))
	ok(t, err)
	if used, err := s.UseIdentity(ctx, ada.Issuer, ada.Subject, ada.Email, now); err != nil || used != made {
		t.Fatalf("UseIdentity() = %+v, %v; made %+v", used, err, made)
	}
	if _, err := s.CreateLinked(ctx, ada, "Ada", []string{"editor"}, event(t, "x")); !errors.Is(err, permission.ErrConflict) {
		t.Errorf("the same email = %v", err)
	}
	if _, err := s.CreateLinked(ctx, sso.NewIdentity{Issuer: ada.Issuer, Subject: ada.Subject, Email: "b@acme.test"}, "B", []string{"editor"}, event(t, "x")); !errors.Is(err, permission.ErrConflict) {
		t.Errorf("the same subject = %v", err)
	}
	for _, step := range []struct {
		given []string
		want  int
	}{{[]string{"editor"}, 1}, {nil, 0}, {nil, 0}, {[]string{"editor", "ai_agent"}, 1}} {
		ok(t, s.SetManagedRoles(ctx, made.UserID, []string{"editor", "ai_agent"}, step.given, event(t, "x")))
		account, err := s.Account(ctx, made.UserID)
		if err != nil || len(account.Roles) != step.want || !account.SignedUp {
			t.Errorf("%v gives %+v, %v", step.given, account, err)
		}
	}
}

// ADR 0097: an identity belongs to one account, an account has one per provider, and what it opened ends with it.
func TestIdentityStore(t *testing.T) {
	db, s, token, now, _ := sessionStore(t)
	ctx := t.Context()
	id := token.OwnerID
	e := event(t, "x")
	link := sso.NewIdentity{UserID: id, Issuer: "https://id.example.test", Subject: "ada", Email: "ada@acme.test"}
	ok(t, s.LinkIdentity(ctx, link, e))
	if err := s.LinkIdentity(ctx, sso.NewIdentity{UserID: id, Issuer: link.Issuer, Subject: "other"}, e); !errors.Is(err, permission.ErrConflict) {
		t.Fatalf("a second one = %v", err)
	}
	if _, err := s.UseIdentity(ctx, "https://other.example.test", "ada", "", now); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("the same subject elsewhere = %v", err)
	}
	i, err := s.UseIdentity(ctx, link.Issuer, "ada", "new@acme.test", now)
	if err != nil || i.UserID != id || i.Disabled {
		t.Fatalf("UseIdentity() = %+v, %v", i, err)
	}
	proven := now.Add(-5 * time.Minute)
	ok(t, s.CreateSession(ctx, auth.NewSession{Hash: sessionKey("sso"), UserID: id, IdentityID: i.ID, CreatedAt: now, ProvenAt: proven, ExpiresAt: now.Add(time.Hour)}, e))
	r, err := s.Session(ctx, sessionKey("sso"))
	if err != nil || !r.OneFactor || r.Proven || r.Credential.ID != "" || !r.ReauthenticatedAt.Equal(proven) {
		t.Fatalf("Session() = %+v, %v", r, err)
	}
	ok(t, s.SaveChallenge(ctx, auth.Challenge{Hash: sessionKey("c"), UserID: id, IdentityID: i.ID, ExpiresAt: now.Add(time.Minute)}, now))
	if c, err := s.TryChallenge(ctx, sessionKey("c"), 5, now); err != nil || c.IdentityID != i.ID || c.TokenID+c.PasswordID != "" {
		t.Fatalf("TryChallenge() = %+v, %v", c, err)
	}
	if err := s.SaveChallenge(ctx, auth.Challenge{Hash: sessionKey("none"), UserID: id, ExpiresAt: now.Add(time.Minute)}, now); err == nil {
		t.Error("a challenge without a first factor was stored")
	}
	all, err := s.Identities(ctx, id)
	if err != nil || len(all) != 1 || all[0].Email != "new@acme.test" || !all[0].LastUsedAt.Equal(now) {
		t.Fatalf("Identities() = %+v, %v", all, err)
	}
	ok(t, s.RemoveIdentity(ctx, id, i.ID, e))
	if _, err := s.Session(ctx, sessionKey("sso")); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("the session = %v", err)
	}
	if _, err := s.TryChallenge(ctx, sessionKey("c"), 5, now); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("the challenge = %v", err)
	}

	db.Close()
	checkClosed(t, map[string]func() error{
		"TakeSSORequest":  func() error { _, err := s.TakeSSORequest(ctx, sessionKey("r"), now); return err },
		"LinkIdentity":    func() error { return s.LinkIdentity(ctx, link, e) },
		"CreateLinked":    func() error { _, err := s.CreateLinked(ctx, link, "Ada", []string{"editor"}, e); return err },
		"SetManagedRoles": func() error { return s.SetManagedRoles(ctx, id, []string{"editor"}, nil, e) },
		"Identities":      func() error { _, err := s.Identities(ctx, id); return err },
		"RemoveIdentity":  func() error { return s.RemoveIdentity(ctx, id, i.ID, e) },
	})
}

// checkClosed tells a database that does not answer from one that answers no.
func checkClosed(t *testing.T, calls map[string]func() error) {
	t.Helper()
	for name, call := range calls {
		if err := call(); err == nil || errors.Is(err, permission.ErrNotFound) || errors.Is(err, permission.ErrConflict) || errors.Is(err, auth.ErrNotFound) {
			t.Errorf("%s on a closed pool = %v", name, err)
		}
	}
}
