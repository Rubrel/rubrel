package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/passkeys"
	"github.com/rubrel/rubrel/core/permission"
)

// ADR 0052: passkeys are stored with their account, challenges are taken once and expire, and the first
// passkey brings the recovery codes.
func TestPasskeyStore(t *testing.T) {
	db, s := testStore(t)
	ctx := t.Context()
	id, err := s.CreateUser(ctx, "ed@example.test", "Ed")
	ok(t, err)
	now := time.Now().UTC().Truncate(time.Second)

	checkCeremonies(t, s, id, now)

	key := passkeys.Passkey{UserID: id, Name: "Key", CredentialID: []byte("one"), Credential: []byte(`{}`)}
	codes := [][]byte{sessionKey("r1"), sessionKey("r2")}
	first, err := s.AddPasskey(ctx, key, "", codes, event(t, "passkeys.add"))
	if err != nil || !first {
		t.Fatalf("first passkey = %v, %v", first, err)
	}
	if _, err := s.AddPasskey(ctx, key, "", codes, event(t, "passkeys.add")); !errors.Is(err, permission.ErrConflict) {
		t.Fatalf("same credential = %v", err)
	}
	key.CredentialID = []byte("two")
	if first, err = s.AddPasskey(ctx, key, "", codes, event(t, "passkeys.add")); err != nil || first {
		t.Fatalf("second passkey = %v, %v", first, err)
	}
	ok(t, s.RenewRecoveryCodes(ctx, id, [][]byte{sessionKey("r3"), sessionKey("r4")}, event(t, "passkeys.codes")))
	token := auth.Token{Kind: auth.Personal, Name: "code", DisplayPrefix: "x", ExpiresAt: now.Add(time.Hour)}
	ok(t, s.RedeemInvitation(ctx, sessionKey("r4"), now, token, sessionKey("t"), event(t, "accounts.redeem")))
	if countEvents(t, db, "accounts.recover") != 1 {
		t.Fatal("no line for a recovery")
	}

	u, err := s.PasskeyUser(ctx, id)
	if err != nil || u.Name != "Ed" || u.Disabled || len(u.Passkeys) != 2 {
		t.Fatalf("PasskeyUser() = %+v, %v", u, err)
	}
	if _, err := s.PasskeyUser(ctx, "nope"); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("PasskeyUser(nope) = %v", err)
	}
	ok(t, s.UsePasskey(ctx, u.Passkeys[0].ID, []byte(`{"used":true}`), now))
	all, err := s.Passkeys(ctx, id)
	if err != nil || len(all) != 2 || all[0].LastUsedAt.IsZero() || !all[1].LastUsedAt.IsZero() {
		t.Fatalf("Passkeys() = %+v, %v", all, err)
	}
	count := func() (n int) {
		ok(t, db.QueryRow(ctx, `SELECT count(*) FROM recovery_codes`).Scan(&n))
		return n
	}
	ok(t, s.RemovePasskey(ctx, id, all[0].ID, event(t, "passkeys.remove")))
	if count() != 1 {
		t.Fatal("codes went with one of two passkeys")
	}
	ok(t, s.RemovePasskey(ctx, id, all[1].ID, event(t, "passkeys.remove")))
	if count() != 0 {
		t.Fatal("codes outlived the last passkey")
	}
	if err := s.RemovePasskey(ctx, id, all[1].ID, event(t, "passkeys.remove")); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("removed twice = %v", err)
	}
}

func checkCeremonies(t *testing.T, s *Store, id string, now time.Time) {
	t.Helper()
	ctx := t.Context()
	c := passkeys.Ceremony{Hash: sessionKey("c"), UserID: id, Purpose: "reauth", Data: []byte(`{}`), ExpiresAt: now.Add(time.Minute)}
	ok(t, s.SaveCeremony(ctx, c, now))
	if _, err := s.TakeCeremony(ctx, c.Hash, "signin", now); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("other purpose = %v", err)
	}
	if got, err := s.TakeCeremony(ctx, c.Hash, c.Purpose, now); err != nil || got.UserID != id {
		t.Fatalf("TakeCeremony() = %+v, %v", got, err)
	}
	if _, err := s.TakeCeremony(ctx, c.Hash, c.Purpose, now); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("taken twice = %v", err)
	}
	ok(t, s.SaveCeremony(ctx, c, now))
	ok(t, s.SaveCeremony(ctx, passkeys.Ceremony{Hash: sessionKey("d"), Purpose: "signin", Data: []byte(`{}`),
		ExpiresAt: now.Add(time.Hour)}, now.Add(2*time.Minute)))
	if _, err := s.TakeCeremony(ctx, c.Hash, c.Purpose, now); !errors.Is(err, permission.ErrNotFound) {
		t.Fatal("an expired challenge was kept")
	}
}
