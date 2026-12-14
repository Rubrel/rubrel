package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/permission"
)

// ADR 0052: accounts, their sign-in codes, their sessions and the log are stored and read back, each
// change with its line.
func TestAccountsRoundTrip(t *testing.T) {
	db, s := testStore(t)
	ctx := t.Context()
	editor, err := s.RoleByHandle(ctx, "editor")
	ok(t, err)
	now := time.Now().UTC().Truncate(time.Second)
	codeHash, tokenHash := sessionKey("code"), sessionKey("token")
	id, err := s.CreateAccount(ctx, accounts.NewAccount{Email: "ed@example.test", Name: "Ed"}, []int64{editor.ID},
		&accounts.Invitation{Hash: codeHash, ExpiresAt: now.Add(time.Hour)}, event(t, "accounts.create"))
	ok(t, err)
	if _, err := s.CreateAccount(ctx, accounts.NewAccount{Email: "ED@example.test", Name: "Ed"}, nil, nil, event(t, "x")); !errors.Is(err, permission.ErrConflict) {
		t.Fatalf("taken email = %v", err)
	}
	a, err := s.Account(ctx, id)
	if err != nil || a.SignedUp || a.InvitedUntil.IsZero() || a.Roles[0] != "editor" {
		t.Fatalf("Account() = %+v, %v", a, err)
	}
	for _, missing := range []string{"nope", "00000000-0000-0000-0000-000000000000"} {
		if _, err := s.Account(ctx, missing); !errors.Is(err, permission.ErrNotFound) {
			t.Errorf("Account(%s) = %v", missing, err)
		}
		if err := s.Rename(ctx, missing, "x", event(t, "accounts.rename")); !errors.Is(err, permission.ErrNotFound) {
			t.Errorf("Rename(%s) = %v", missing, err)
		}
	}
	ok(t, s.Rename(ctx, id, "Edith", event(t, "accounts.rename")))
	ok(t, s.Invite(ctx, id, accounts.Invitation{Hash: codeHash, ExpiresAt: now.Add(2 * time.Hour)}, event(t, "accounts.code")))
	token := auth.Token{Kind: auth.Personal, Name: "code", DisplayPrefix: "x", ExpiresAt: now.Add(time.Hour)}
	if err := s.RedeemInvitation(ctx, codeHash, now.Add(3*time.Hour), token, tokenHash, event(t, "accounts.redeem")); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("expired code = %v", err)
	}
	ok(t, s.RedeemInvitation(ctx, codeHash, now, token, tokenHash, event(t, "accounts.redeem")))
	all, err := s.Accounts(ctx)
	if err != nil || len(all) != 1 || !all[0].SignedUp || all[0].Name != "Edith" {
		t.Fatalf("Accounts() = %+v, %v", all, err)
	}
	c, err := s.CredentialByHash(ctx, tokenHash)
	ok(t, err)
	checkSessions(t, s, id, c.ID, now)
	checkRolesAndLog(t, s, id, editor.ID, c.ID)
	if countEvents(t, db, "sessions.end") != 1 {
		t.Fatal("a failed change left a line")
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func event(t *testing.T, action string) audit.Event { return audit.New(t.Context(), by, action, "") }

func checkSessions(t *testing.T, s *Store, id, tokenID string, now time.Time) {
	t.Helper()
	ctx := t.Context()
	for _, name := range []string{"one", "two", "three"} {
		ok(t, s.CreateSession(ctx, auth.NewSession{Hash: sessionKey(name), UserID: id, TokenID: tokenID, CreatedAt: now,
			ExpiresAt: now.Add(time.Hour), Address: office, UserAgent: "browser"}, event(t, "session.signIn")))
	}
	open, err := s.Sessions(ctx, id, now)
	if err != nil || len(open) != 3 || open[0].Method != "token" || open[0].Address != office || open[0].UserAgent != "browser" {
		t.Fatalf("Sessions() = %+v, %v", open, err)
	}
	ok(t, s.EndSession(ctx, id, open[0].ID, event(t, "sessions.end")))
	if err := s.EndSession(ctx, id, open[0].ID, event(t, "sessions.end")); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("EndSession() twice = %v", err)
	}
	ok(t, s.EndSessions(ctx, id, open[1].ID, event(t, "sessions.endAll")))
	if left, _ := s.Sessions(ctx, id, now); len(left) != 1 {
		t.Fatalf("%d sessions left", len(left))
	}
	ok(t, s.SetDisabled(ctx, id, true, event(t, "accounts.disable")))
	if left, _ := s.Sessions(ctx, id, now); len(left) != 0 {
		t.Fatalf("%d sessions of a disabled account", len(left))
	}
	ok(t, s.SetDisabled(ctx, id, false, event(t, "accounts.enable")))

}

func checkRolesAndLog(t *testing.T, s *Store, id string, editorID int64, tokenID string) {
	t.Helper()
	ctx := t.Context()
	summaries, err := s.RoleSummaries(ctx)
	if err != nil || len(summaries) != 5 || summaries[3].Handle != "editor" || summaries[3].Accounts != 1 {
		t.Fatalf("RoleSummaries() = %+v, %v", summaries, err)
	}
	if err := s.DeleteRole(ctx, editorID, event(t, "roles.delete")); !errors.Is(err, permission.ErrConflict) {
		t.Fatalf("DeleteRole() of a held role = %v", err)
	}
	ok(t, s.SetUserRoles(ctx, id, nil, event(t, "roles.assign")))
	ok(t, s.DeleteRole(ctx, editorID, event(t, "roles.delete")))

	created, err := s.AuditLog(ctx, accounts.Filter{Target: id, Action: "accounts.create"})
	if err != nil || len(created) != 1 || created[0].TargetName != "Edith" {
		t.Fatalf("AuditLog() = %+v, %v", created, err)
	}
	ok(t, s.Record(ctx, audit.Event{Actor: audit.Actor{Kind: audit.Token, ID: tokenID}, Action: "entries.update", Address: office,
		Detail: []byte(`{"ai": true}`)}))
	lines, err := s.AuditLog(ctx, accounts.Filter{Category: accounts.AI, Actor: "edith"})
	if err != nil || len(lines) != 1 || lines[0].ActorName != "code (Edith)" || lines[0].Address != office {
		t.Fatalf("AuditLog() = %+v, %v", lines, err)
	}
}

func TestAccountFailuresAreReported(t *testing.T) {
	db, s := testStore(t)
	db.Close()
	ctx := context.Background()
	e := audit.Event{Actor: by}
	for name, call := range map[string]func() error{
		"Accounts":         func() error { _, err := s.Accounts(ctx); return err },
		"CreateAccount":    func() error { _, err := s.CreateAccount(ctx, accounts.NewAccount{}, nil, nil, e); return err },
		"Invite":           func() error { return s.Invite(ctx, "a", accounts.Invitation{}, e) },
		"SetDisabled":      func() error { return s.SetDisabled(ctx, "a", true, e) },
		"RedeemInvitation": func() error { return s.RedeemInvitation(ctx, nil, time.Now(), auth.Token{}, nil, e) },
		"RoleSummaries":    func() error { _, err := s.RoleSummaries(ctx); return err },
		"DeleteRole":       func() error { return s.DeleteRole(ctx, 1, e) },
		"Sessions":         func() error { _, err := s.Sessions(ctx, "a", time.Now()); return err },
		"EndSessions":      func() error { return s.EndSessions(ctx, "a", "", e) },
		"Reauthenticated":  func() error { return s.Reauthenticated(ctx, "a", time.Now(), e) },
		"AuditLog":         func() error { _, err := s.AuditLog(ctx, accounts.Filter{}); return err },
	} {
		if err := call(); err == nil {
			t.Errorf("%s on a closed pool = nil, want an error", name)
		}
	}
}
