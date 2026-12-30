package accounts_test

import (
	"bytes"
	"testing"

	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: ADR 0101: only privacy.manage, a fresh proof of identity and no less than what the person holds open
// their data to someone else; everyone may export their own.
func TestWhoExportsAndErasesAPerson(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	id, editor, _ := f.person("ed@example.test", "editor")
	_, admin, _ := f.person("site@example.test", "site_admin")
	privacy, err := capability.ParsePermission("privacy.manage")
	f.ok(err)
	_, err = f.service.CreateRole(ctx, f.owner, permission.Role{Handle: "privacy_officer", Name: "Privacy officer",
		Grants: []permission.Grant{{Permission: privacy, Scope: permission.All}}})
	f.ok(err)
	_, officer, _ := f.person("dpo@example.test", "privacy_officer")

	if own, err := f.service.Export(ctx, editor, id); err != nil || !bytes.Contains(own, []byte("ed@example.test")) {
		t.Fatalf("one's own export = %s, %v", own, err)
	}
	_, err = f.service.Export(ctx, stale(editor), id)
	want(t, err, accounts.ErrReauth)
	ownerID := f.owner.Principal.UserID()
	_, err = f.service.Export(ctx, editor, ownerID)
	want(t, err, permission.ErrForbidden)
	_, err = f.service.Export(ctx, admin, id) // users.manage is not enough
	want(t, err, permission.ErrForbidden)
	_, err = f.service.Export(ctx, officer, ownerID) // holds more than the officer does
	want(t, err, permission.ErrForbidden)
	_, err = f.service.PreviewErasure(ctx, stale(f.owner), id)
	want(t, err, accounts.ErrReauth)
	_, err = f.service.Erase(ctx, admin, id, "ed@example.test")
	want(t, err, permission.ErrForbidden)
	if n := f.refusals(accounts.ActionExport) + f.refusals(accounts.ActionErase); n != 6 {
		t.Errorf("%d refusals in the log, want 6", n)
	}

	if data, err := f.service.Export(ctx, f.owner, id); err != nil || len(data) == 0 {
		t.Fatalf("Export() = %v", err)
	}
	if e, err := f.service.PreviewErasure(ctx, f.owner, id); err != nil || e.Changed["account"] != 1 {
		t.Fatalf("PreviewErasure() = %+v, %v", e, err)
	}
	_, err = f.service.Erase(ctx, f.owner, id, "ed@example.test")
	want(t, err, accounts.ErrNotErasable) // still in use
	f.ok(f.service.Disable(ctx, f.owner, id))
	_, err = f.service.Erase(ctx, f.owner, id, "someone@example.test")
	want(t, err, accounts.ErrNotErasable) // another address
	if e, err := f.service.Erase(ctx, f.owner, id, " ED@example.test "); err != nil || e.Pseudonym == "" {
		t.Fatalf("Erase() = %+v, %v", e, err)
	}
	_, err = f.service.Erase(ctx, f.owner, id, "ed@example.test")
	want(t, err, permission.ErrNotFound)
	_, err = f.service.Erase(ctx, f.owner, ownerID, "owner@example.test") // one's own, which nobody can disable
	want(t, err, accounts.ErrNotErasable)

	f.db.Close()
	if _, err := f.service.Export(ctx, f.owner, id); err == nil {
		t.Error("an export without a database succeeded")
	}
}
