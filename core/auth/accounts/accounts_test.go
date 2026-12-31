package accounts_test

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/passkeys"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
)

var office = netip.MustParseAddr("192.0.2.5")

type fixture struct {
	t        *testing.T
	db       *database.Pool
	store    *authpg.Store
	sessions *auth.Sessions
	tokens   *auth.Service
	service  *accounts.Service
	// owner is the technical administrator, signed in with an unrestricted token.
	owner auth.Session
	token string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	store := authpg.NewStore(db)
	roles := permission.NewService(store)
	tokens := auth.NewService(store, roles)
	f := &fixture{t: t, db: db, store: store, tokens: tokens, sessions: auth.NewSessions(tokens, store)}
	f.service = accounts.NewService(accounts.Config{
		Store: store, Roles: store, Permissions: roles, Tokens: tokens, Issued: store, Sessions: f.sessions,
	})
	id, err := store.CreateUser(t.Context(), "owner@example.test", "Olive Owner")
	f.ok(err)
	admin, err := store.RoleByHandle(t.Context(), "technical_admin")
	f.ok(err)
	f.ok(store.SetUserRoles(t.Context(), id, []int64{admin.ID}, audit.New(t.Context(), audit.Actor{Kind: audit.User, ID: id}, "roles.assign", id)))
	set, err := roles.For(t.Context(), id)
	f.ok(err)
	_, secret, err := tokens.CreateToken(t.Context(), auth.UserPrincipal(id, set), auth.NewToken{Kind: auth.Personal, Name: "first",
		ExpiresAt: time.Now().Add(30 * 24 * time.Hour)})
	f.ok(err)
	f.token = secret.Reveal()
	f.owner = f.signIn(f.token)
	return f
}

func (f *fixture) ok(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) signIn(token string) auth.Session {
	f.t.Helper()
	_, session, err := f.sessions.SignIn(f.t.Context(), token, office)
	f.ok(err)
	return session
}

// person invites an account with roles, redeems its code and signs it in.
func (f *fixture) person(email string, roles ...string) (string, auth.Session, string) {
	f.t.Helper()
	id, code, err := f.service.Add(f.t.Context(), f.owner, accounts.NewAccount{Email: email, Name: email, Roles: roles})
	f.ok(err)
	token, err := f.sessions.Redeem(f.t.Context(), code.Reveal(), office)
	f.ok(err)
	return id, f.signIn(token.Reveal()), token.Reveal()
}

func (f *fixture) refusals(action string) (n int) {
	f.t.Helper()
	f.ok(f.db.QueryRow(f.t.Context(), `SELECT count(*) FROM audit_log WHERE action = $1 AND detail @> '{"outcome":"refused"}'`,
		action).Scan(&n))
	return n
}

func stale(s auth.Session) auth.Session {
	s.ReauthenticatedAt = time.Now().Add(-auth.ReauthWindow)
	return s
}

func want(t *testing.T, got, target error) {
	t.Helper()
	if !errors.Is(got, target) {
		t.Errorf("error = %v, want %v", got, target)
	}
}

// F-USR-01, ADR 0052: a person is invited with a code that signs them in once; an agent gets an account
// that never signs in.
func TestInviteAndAgentAccounts(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	id, code, err := f.service.Add(ctx, f.owner, accounts.NewAccount{Email: " ed@example.test ", Name: "Ed", Roles: []string{"editor"}})
	f.ok(err)
	a, err := f.service.Get(ctx, f.owner, id)
	f.ok(err)
	if a.Email != "ed@example.test" || a.SignedUp || a.InvitedUntil.IsZero() || a.Agent || len(a.Roles) != 1 {
		t.Fatalf("invited account = %+v", a)
	}
	second, err := f.service.Code(ctx, f.owner, id)
	f.ok(err)
	_, err = f.sessions.Redeem(ctx, code.Reveal(), office)
	want(t, err, auth.ErrInvalidToken) // replaced
	token, err := f.sessions.Redeem(ctx, second.Reveal(), office)
	f.ok(err)
	_, err = f.sessions.Redeem(ctx, second.Reveal(), office)
	want(t, err, auth.ErrInvalidToken) // used
	if a, _ = f.service.Get(ctx, f.signIn(token.Reveal()), id); !a.SignedUp || !a.InvitedUntil.IsZero() {
		t.Fatalf("redeemed account = %+v", a)
	}

	bot, none, err := f.service.Add(ctx, f.owner, accounts.NewAccount{Name: "Bot", Agent: true, Roles: []string{"ai_agent"}})
	f.ok(err)
	if none != (auth.Secret{}) {
		t.Fatal("an agent account got a sign-in code")
	}
	_, err = f.service.Code(ctx, f.owner, bot)
	want(t, err, permission.ErrInvalid)
	_, secret, err := f.service.CreateToken(ctx, f.owner, auth.NewToken{Kind: auth.Agent, Name: "bot", OwnerID: bot,
		ExpiresAt: time.Now().Add(time.Hour)})
	f.ok(err)
	_, _, err = f.sessions.SignIn(ctx, secret.Reveal(), office)
	want(t, err, auth.ErrInvalidToken)

	for name, n := range map[string]accounts.NewAccount{
		"email":        {Email: "nope", Name: "x"},
		"name":         {Email: "x@example.test"},
		"agent role":   {Email: "x@example.test", Name: "x", Roles: []string{"ai_agent"}},
		"person role":  {Name: "x", Agent: true, Roles: []string{"editor"}},
		"role twice":   {Email: "x@example.test", Name: "x", Roles: []string{"editor", "editor"}},
		"unknown role": {Email: "x@example.test", Name: "x", Roles: []string{"nope"}},
		"taken email":  {Email: "ED@example.test", Name: "x"},
	} {
		if _, _, err := f.service.Add(ctx, f.owner, n); err == nil {
			t.Errorf("%s: Add() succeeded", name)
		}
	}
	all, err := f.service.List(ctx, f.owner)
	if err != nil || len(all) != 3 {
		t.Fatalf("List() = %d, %v", len(all), err)
	}
}

// ADR 0052: nobody gives, edits or acts on more than they hold.
func TestNoPrivilegeEscalation(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	owner := f.owner.Principal.UserID()
	manager, site, _ := f.person("site@example.test", "site_admin")
	editor, plain, _ := f.person("ed@example.test", "editor")

	_, _, err := f.service.Add(ctx, site, accounts.NewAccount{Email: "x@example.test", Name: "x", Roles: []string{"technical_admin"}})
	want(t, err, permission.ErrForbidden)
	want(t, f.service.SetRoles(ctx, site, editor, []string{"technical_admin"}), permission.ErrForbidden)
	want(t, f.service.SetRoles(ctx, site, manager, []string{"editor"}), permission.ErrForbidden) // own roles
	want(t, f.service.SetRoles(ctx, site, owner, nil), permission.ErrForbidden)
	want(t, f.service.Disable(ctx, site, owner), permission.ErrForbidden)
	want(t, f.service.Disable(ctx, site, manager), permission.ErrForbidden) // own account
	want(t, f.service.Rename(ctx, site, owner, "Mallory"), permission.ErrForbidden)
	_, err = f.service.Code(ctx, site, owner)
	want(t, err, permission.ErrForbidden)
	want(t, f.service.EndSessions(ctx, site, owner), permission.ErrForbidden)
	want(t, f.service.EndSession(ctx, site, owner, f.owner.ID), permission.ErrForbidden)
	first, err := f.store.Tokens(ctx, owner)
	f.ok(err)
	want(t, f.service.RevokeToken(ctx, site, first[0].ID), permission.ErrForbidden)

	read := capability.Permission{Resource: "entries", Qualifier: "articles", Action: capability.Read}
	broad := permission.Role{Handle: "broad", Name: "Broad", Grants: []permission.Grant{{Permission: read, Scope: permission.All}}}
	_, err = f.service.CreateRole(ctx, site, broad)
	want(t, err, permission.ErrForbidden)
	admin, err := f.store.RoleByHandle(ctx, "technical_admin")
	f.ok(err)
	_, err = f.service.UpdateRole(ctx, f.owner, admin)
	want(t, err, permission.ErrForbidden)
	want(t, f.service.DeleteRole(ctx, f.owner, "editor"), permission.ErrForbidden)

	// An editor holds nothing of administration.
	_, err = f.service.List(ctx, plain)
	want(t, err, permission.ErrForbidden)
	_, err = f.service.Get(ctx, plain, owner)
	want(t, err, permission.ErrForbidden)
	_, err = f.service.AllRoles(ctx, plain)
	want(t, err, permission.ErrForbidden)
	_, err = f.service.Tokens(ctx, plain, owner)
	want(t, err, permission.ErrForbidden)
	_, err = f.service.OpenSessions(ctx, plain, owner)
	want(t, err, permission.ErrForbidden)
	_, _, err = f.service.AuditLog(ctx, plain, accounts.Filter{})
	want(t, err, permission.ErrForbidden)
	_, _, err = f.service.CreateToken(ctx, plain, auth.NewToken{Kind: auth.PublicRead, Name: "x"})
	want(t, err, auth.ErrForbidden)

	if a, _ := f.service.Get(ctx, f.owner, owner); a.Name != "Olive Owner" {
		t.Fatalf("the owner was changed: %+v", a)
	}
	for _, action := range []string{"accounts.create", "roles.assign", "accounts.disable", "roles.create", "audit.read", "tokens.create", "tokens.revoke"} {
		if f.refusals(action) == 0 {
			t.Errorf("no refused line for %s", action)
		}
	}
}

// F-USR-02: a change needs full access and a fresh proof of identity.
func TestSensitiveActions(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	_, _, err := f.service.Add(ctx, stale(f.owner), accounts.NewAccount{Email: "x@example.test", Name: "x"})
	want(t, err, accounts.ErrReauth)
	_, _, err = f.service.CreateToken(ctx, stale(f.owner), auth.NewToken{Kind: auth.Personal, Name: "x", ExpiresAt: time.Now().Add(time.Hour)})
	want(t, err, accounts.ErrReauth)
	_, narrow, err := f.service.CreateToken(ctx, f.owner, auth.NewToken{Kind: auth.Personal, Name: "narrow",
		ExpiresAt: time.Now().Add(time.Hour), Restrictions: auth.Restrictions{Collections: []string{"articles"}}})
	f.ok(err)
	restricted := f.signIn(narrow.Reveal())
	_, _, err = f.service.Add(ctx, restricted, accounts.NewAccount{Email: "x@example.test", Name: "x"})
	want(t, err, permission.ErrForbidden)
	_, _, err = f.service.CreateToken(ctx, restricted, auth.NewToken{Kind: auth.Personal, Name: "x", ExpiresAt: time.Now().Add(time.Hour)})
	want(t, err, permission.ErrForbidden)
	// Own name, own sessions and own tokens only take away or describe: no proof is asked.
	f.ok(f.service.Rename(ctx, stale(restricted), f.owner.Principal.UserID(), "Olive"))
	want(t, f.service.Rename(ctx, f.owner, f.owner.Principal.UserID(), " "), permission.ErrInvalid)
	own, err := f.service.Tokens(ctx, stale(restricted), f.owner.Principal.UserID())
	f.ok(err)
	if len(own) != 2 {
		t.Fatalf("%d tokens", len(own))
	}
	f.ok(f.service.RevokeToken(ctx, stale(restricted), own[1].ID))
	want(t, f.service.RevokeToken(ctx, f.owner, "not-a-token"), auth.ErrNotFound)
	if f.refusals("accounts.create") != 2 {
		t.Errorf("%d refusals", f.refusals("accounts.create"))
	}
}

// F-USR-01, ADR 0052: the last technical administrator who can sign in stays.
func TestLastAdministrator(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	owner := f.owner.Principal.UserID()
	other, second, _ := f.person("second@example.test", "technical_admin")
	// An invited administrator who never signed in does not count.
	_, _, err := f.service.Add(ctx, f.owner, accounts.NewAccount{Email: "pending@example.test", Name: "p", Roles: []string{"technical_admin"}})
	f.ok(err)
	f.ok(f.service.Disable(ctx, second, owner))
	_, _, err = f.sessions.SignIn(ctx, f.token, office)
	want(t, err, auth.ErrInvalidToken)
	want(t, f.store.SetDisabled(ctx, other, true, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "x"}}), permission.ErrLastAdmin)
	want(t, f.store.SetUserRoles(ctx, other, nil, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "x"}}), permission.ErrLastAdmin)
	f.ok(f.service.Enable(ctx, second, owner))
	f.ok(f.service.SetRoles(ctx, second, owner, []string{"editor"}))
}

// F-USR-01: roles are created, edited and deleted, with grants and field rules.
func TestRoles(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	read := capability.Permission{Resource: "entries", Qualifier: "articles", Action: capability.Read}
	role := permission.Role{Handle: "reviewer", Name: "Reviewer", Unrestricted: true,
		Grants:     []permission.Grant{{Permission: read, Scope: permission.Own}},
		FieldRules: []permission.FieldRule{{Collection: "articles", Field: "notes", Access: permission.Hidden}}}
	created, err := f.service.CreateRole(ctx, f.owner, role)
	f.ok(err)
	if created.Unrestricted {
		t.Fatal("an unrestricted role was created")
	}
	created.Name, created.ForAgents = "Proof reader", true
	updated, err := f.service.UpdateRole(ctx, f.owner, created)
	f.ok(err)
	if updated.ForAgents || updated.Version != 2 {
		t.Fatalf("updated = %+v", updated)
	}
	_, err = f.service.UpdateRole(ctx, f.owner, created)
	want(t, err, permission.ErrConflict)
	updated.Name = ""
	_, err = f.service.UpdateRole(ctx, f.owner, updated)
	want(t, err, permission.ErrInvalid)
	_, err = f.service.UpdateRole(ctx, f.owner, permission.Role{Handle: "nope"})
	want(t, err, permission.ErrNotFound)
	_, err = f.service.CreateRole(ctx, f.owner, permission.Role{Handle: "x"})
	want(t, err, permission.ErrInvalid)

	id, _, _ := f.person("r@example.test", "reviewer")
	want(t, f.service.DeleteRole(ctx, f.owner, "reviewer"), permission.ErrConflict)
	f.ok(f.service.SetRoles(ctx, f.owner, id, nil))
	want(t, f.service.SetRoles(ctx, f.owner, "00000000-0000-0000-0000-000000000000", nil), permission.ErrNotFound)
	want(t, f.service.SetRoles(ctx, f.owner, id, []string{"ai_agent"}), permission.ErrInvalid)
	f.ok(f.service.DeleteRole(ctx, f.owner, "reviewer"))
	want(t, f.service.DeleteRole(ctx, f.owner, "reviewer"), permission.ErrNotFound)

	all, err := f.service.AllRoles(ctx, f.owner)
	f.ok(err)
	if len(all) != 5 || all[0].Handle != "technical_admin" || all[0].Accounts != 1 || !accounts.IsDefaultRole("editor") {
		t.Fatalf("roles = %+v", all)
	}
}

// F-USR-01, ADR 0052: a person sees their sessions and ends them; an administrator ends those of others.
func TestSessions(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	owner := f.owner.Principal.UserID()
	f.signIn(f.token)
	open, err := f.service.OpenSessions(ctx, f.owner, owner)
	f.ok(err)
	if len(open) != 2 || open[0].Method != "token" || open[0].Address != office {
		t.Fatalf("sessions = %+v", open)
	}
	f.ok(f.service.EndSessions(ctx, f.owner, owner))
	if open, _ = f.service.OpenSessions(ctx, f.owner, owner); len(open) != 1 || open[0].ID != f.owner.ID {
		t.Fatalf("sessions = %+v", open)
	}
	id, session, _ := f.person("ed@example.test", "editor")
	f.ok(f.service.EndSession(ctx, f.owner, id, session.ID))
	want(t, f.service.EndSession(ctx, f.owner, id, session.ID), permission.ErrNotFound)
	f.ok(f.service.EndSessions(ctx, f.owner, id))
	f.ok(f.service.EndSession(ctx, f.owner, owner, f.owner.ID))
}

// F-USR-03: the log is read by pages, newest first, and filtered.
func TestAuditViewer(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	owner := f.owner.Principal.UserID()
	for range accounts.AuditPage + 5 {
		f.ok(f.store.Record(ctx, audit.Event{Actor: audit.Actor{Kind: audit.Agent, ID: "bot"}, Action: "entries.publish", Target: "articles/1"}))
	}
	_, _, err := f.service.Add(ctx, stale(f.owner), accounts.NewAccount{})
	want(t, err, accounts.ErrReauth)
	for _, name := range []string{"submit", "return", "schedule", "unpublish", "scheduleUnpublish", "cancelSchedule",
		"archive", "unarchive"} {
		f.ok(f.store.Record(ctx, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: owner}, Action: "entries." + name, Target: "pages/1"}))
	}
	published, _, err := f.service.AuditLog(ctx, f.owner, accounts.Filter{Category: accounts.Publishing, Target: "pages/"})
	f.ok(err)
	if len(published) != 8 {
		t.Errorf("%d publication lines, want 8", len(published))
	}

	first, next, err := f.service.AuditLog(ctx, f.owner, accounts.Filter{})
	f.ok(err)
	if len(first) != accounts.AuditPage || next != first[len(first)-1].ID {
		t.Fatalf("page of %d, next %d", len(first), next)
	}
	rest, next, err := f.service.AuditLog(ctx, f.owner, accounts.Filter{Before: next})
	f.ok(err)
	if len(rest) == 0 || next != 0 || rest[0].ID >= first[len(first)-1].ID {
		t.Fatalf("second page %d, next %d", len(rest), next)
	}
	for name, c := range map[string]struct {
		f    accounts.Filter
		want int
	}{
		"actor name": {accounts.Filter{Actor: "olive", Action: "session.signIn"}, 1},
		"actor id":   {accounts.Filter{Actor: owner, Action: "session."}, 1},
		"target":     {accounts.Filter{Target: "articles/", Action: "entries.publish", Before: 1 << 40}, accounts.AuditPage},
		"sign-ins":   {accounts.Filter{Category: accounts.SignIns}, 1},
		"publishing": {accounts.Filter{Category: accounts.Publishing}, accounts.AuditPage},
		"accounts":   {accounts.Filter{Category: accounts.Accounts, Refused: true}, 1},
		"schema":     {accounts.Filter{Category: accounts.Schema}, 0},
		"ai":         {accounts.Filter{Category: accounts.AI}, accounts.AuditPage},
		"since":      {accounts.Filter{Since: time.Now().Add(time.Hour)}, 0},
		"until":      {accounts.Filter{Until: time.Now().Add(-time.Hour)}, 0},
	} {
		lines, _, err := f.service.AuditLog(ctx, f.owner, c.f)
		if err != nil || len(lines) != c.want {
			t.Errorf("%s: %d lines, %v; want %d", name, len(lines), err, c.want)
		}
	}
	_, _, err = f.service.AuditLog(ctx, f.owner, accounts.Filter{Category: "nope"})
	want(t, err, permission.ErrInvalid)
}

// A failing store is reported, a refusal that cannot be logged included.
func TestStoreFailures(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	owner := f.owner.Principal.UserID()
	f.db.Close()
	_, _, err := f.service.Add(ctx, stale(f.owner), accounts.NewAccount{})
	want(t, err, accounts.ErrReauth)
	for name, err := range map[string]error{
		"SetRoles": f.service.SetRoles(ctx, f.owner, "x", nil),
		"Disable":  f.service.Disable(ctx, f.owner, "x"),
		"Delete":   f.service.DeleteRole(ctx, f.owner, "editor"),
		"Revoke":   f.service.RevokeToken(ctx, f.owner, "x"),
		"Rename":   f.service.Rename(ctx, f.owner, owner, "x"),
	} {
		if err == nil {
			t.Errorf("%s succeeded on a closed pool", name)
		}
	}
	if _, err := f.service.Code(ctx, f.owner, "x"); err == nil {
		t.Error("Code succeeded on a closed pool")
	}
}

// ADR 0052: agents.manage shows the credentials of agents, never those of people.
func TestAgentManagerSeesAgentsOnly(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	manage := capability.Permission{Resource: "agents", Action: capability.Manage}
	_, err := f.service.CreateRole(ctx, f.owner, permission.Role{Handle: "agent_keeper", Name: "Agent keeper",
		Grants: []permission.Grant{{Permission: manage, Scope: permission.All}}})
	f.ok(err)
	_, keeper, _ := f.person("keeper@example.test", "agent_keeper")
	bot, _, err := f.service.Add(ctx, f.owner, accounts.NewAccount{Name: "Bot", Agent: true})
	f.ok(err)
	owner := f.owner.Principal.UserID()
	_, err = f.service.Tokens(ctx, keeper, owner)
	want(t, err, permission.ErrForbidden)
	_, err = f.service.OpenSessions(ctx, keeper, owner)
	want(t, err, permission.ErrForbidden)
	_, err = f.service.Tokens(ctx, keeper, bot)
	f.ok(err)
	_, err = f.service.OpenSessions(ctx, keeper, bot)
	f.ok(err)
	_, err = f.service.Tokens(ctx, keeper, "nope")
	want(t, err, permission.ErrNotFound)
	_, err = f.service.OpenSessions(ctx, keeper, "nope")
	want(t, err, permission.ErrNotFound)
	f.ok(f.service.RefuseToken(ctx, keeper.Principal, "GET /x"))
	if f.refusals("accounts.tokenRefused") != 1 {
		t.Error("no line for a refused token")
	}
}

// An administrator whose tokens all expired is still the last one.
func TestLastAdministratorWithoutAUsableToken(t *testing.T) {
	f := newFixture(t)
	_, err := f.db.Exec(t.Context(), `UPDATE api_tokens SET expires_at = now() - interval '1 day'`)
	f.ok(err)
	err = f.store.SetDisabled(t.Context(), f.owner.Principal.UserID(), true, audit.Event{Actor: audit.Actor{Kind: audit.User, ID: "x"}})
	want(t, err, permission.ErrLastAdmin)
}

// ADR 0052: passkeys are listed and removed like sessions, but removing one's own asks who one is, and
// the last way in of a technical administrator stays.
func TestPasskeys(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	owner := f.owner.Principal.UserID()
	ed, editor, _ := f.person("ed@example.test", "editor")
	add := func(user, credential string) string {
		_, err := f.store.AddPasskey(ctx, passkeys.Passkey{UserID: user, Name: "Key", CredentialID: []byte(credential),
			Credential: []byte(`{}`)}, "", [][]byte{bytes.Repeat([]byte{credential[0]}, 32)}, audit.New(ctx, f.owner.Principal.AuditActor(), "passkeys.add", user))
		f.ok(err)
		all, err := f.service.Passkeys(ctx, f.owner, user)
		f.ok(err)
		return all[len(all)-1].ID
	}
	mine, theirs := add(owner, "a"), add(ed, "b")
	want(t, f.service.RemovePasskey(ctx, stale(f.owner), owner, mine), accounts.ErrReauth)
	want(t, f.service.RemovePasskey(ctx, editor, owner, mine), permission.ErrForbidden)
	_, err := f.service.Passkeys(ctx, editor, owner)
	want(t, err, permission.ErrForbidden)
	f.ok(f.service.RemovePasskey(ctx, f.owner, ed, theirs))
	want(t, f.service.RemovePasskey(ctx, f.owner, ed, theirs), permission.ErrNotFound)
	f.ok(f.service.RemovePasskey(ctx, f.owner, owner, mine))

	// With no usable token, the passkey is the last way in.
	mine = add(owner, "c")
	_, err = f.db.Exec(ctx, `UPDATE api_tokens SET revoked_at = now()`)
	f.ok(err)
	want(t, f.service.RemovePasskey(ctx, f.owner, owner, mine), permission.ErrLastAdmin)
}

// ADR 0096: where a role needs a second factor, the last one stays until another is added; and removing the
// last one of an account still takes who may do it.
func TestTheLastFactorStays(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.sessions.OfferSecondFactor()
	owner := f.owner.Principal.UserID()
	add := func(credential string) {
		_, err := f.store.AddPasskey(ctx, passkeys.Passkey{UserID: owner, Name: credential, CredentialID: []byte(credential),
			Credential: []byte(`{}`)}, f.owner.ID, nil, audit.New(ctx, f.owner.Principal.AuditActor(), "passkeys.add", owner))
		f.ok(err)
	}
	add("a")
	keys, err := f.service.Passkeys(ctx, f.owner, owner)
	f.ok(err)
	want(t, f.service.RemovePasskey(ctx, f.owner, owner, keys[0].ID), permission.ErrInvalid)
	state, err := f.service.SecondFactor(ctx, f.owner, owner)
	if err != nil || !state.Required || !state.Since.IsZero() {
		t.Fatalf("SecondFactor() = %+v, %v", state, err)
	}
	add("b")
	f.ok(f.service.RemovePasskey(ctx, f.owner, owner, keys[0].ID))
	want(t, f.service.RemoveSecondFactor(ctx, f.owner, owner), permission.ErrNotFound) // no app
	_, err = f.service.SecondFactor(ctx, f.owner, "00000000-0000-0000-0000-000000000000")
	want(t, err, permission.ErrNotFound)

	f.db.Close()
	for name, err := range map[string]error{
		"RemovePasskey": f.service.RemovePasskey(ctx, f.owner, owner, keys[0].ID), "RemoveSecondFactor": f.service.RemoveSecondFactor(ctx, f.owner, owner),
		"RequireSecondFactor": f.service.RequireSecondFactor(ctx, f.owner, "editor", nil),
	} {
		if err == nil {
			t.Errorf("%s on a closed pool succeeded", name)
		}
	}
}

// ADR 0096: one removes one's own app with a fresh proof of identity, or that of an account one may manage;
// the requirement of a role is changed by who manages the settings and holds all the role does.
func TestSecondFactorOfAccountsAndRoles(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	owner := f.owner.Principal.UserID()
	ed, editor, _ := f.person("ed@example.test", "editor")
	addApp := func(user, session string) {
		f.ok(f.store.SavePending(ctx, user, []byte("sealed"), time.Now().Add(time.Hour)))
		_, err := f.store.Confirm(ctx, user, session, []byte("sealed"), 1, [][]byte{[]byte(user[:32])}, audit.New(ctx, f.owner.Principal.AuditActor(), "x", user))
		f.ok(err)
	}
	addApp(owner, f.owner.ID)
	addApp(ed, editor.ID)
	want(t, f.service.RemoveSecondFactor(ctx, stale(f.owner), owner), accounts.ErrReauth)
	want(t, f.service.RemoveSecondFactor(ctx, editor, owner), permission.ErrForbidden)
	_, err := f.service.SecondFactor(ctx, editor, owner)
	want(t, err, permission.ErrForbidden)
	state, err := f.service.SecondFactor(ctx, f.owner, ed)
	if err != nil || state.Since.IsZero() || state.RecoveryCodes != 1 || state.Required {
		t.Fatalf("SecondFactor() = %+v, %v", state, err)
	}
	f.ok(f.service.RemoveSecondFactor(ctx, f.owner, ed))
	f.ok(f.service.RemoveSecondFactor(ctx, f.owner, owner))

	yes, no := true, false
	want(t, f.service.RequireSecondFactor(ctx, editor, "editor", &no), permission.ErrForbidden)
	want(t, f.service.RequireSecondFactor(ctx, stale(f.owner), "editor", &yes), accounts.ErrReauth)
	want(t, f.service.RequireSecondFactor(ctx, f.owner, "nobody", &yes), permission.ErrNotFound)
	want(t, f.service.RequireSecondFactor(ctx, f.owner, "ai_agent", &yes), permission.ErrInvalid)
	_, site, _ := f.person("sam@example.test", "site_admin")
	want(t, f.service.RequireSecondFactor(ctx, site, "technical_admin", &no), permission.ErrForbidden)
	needs := func(role string) (needed bool) {
		all, err := f.service.AllRoles(ctx, f.owner)
		f.ok(err)
		for _, r := range all {
			if r.Handle == role {
				needed = r.NeedsSecondFactor
			}
		}
		return needed
	}
	privacy := capability.Permission{Resource: "privacy", Action: capability.Manage}
	_, err = f.service.CreateRole(ctx, f.owner, permission.Role{Handle: "privacy_officer", Name: "Privacy officer",
		Grants: []permission.Grant{{Permission: privacy, Scope: permission.All}}})
	f.ok(err)
	if needs("editor") || !needs("technical_admin") || !needs("site_admin") || !needs("privacy_officer") {
		t.Fatal("the default rule is not followed")
	}
	for _, choice := range []*bool{&yes, &no, nil} {
		f.ok(f.service.RequireSecondFactor(ctx, f.owner, "editor", choice))
		if got := needs("editor"); got != (choice == &yes) {
			t.Errorf("after %v, needs = %v", choice, got)
		}
	}
}

// ADR 0097: whether an account has a password, its removal, and the setting of the site.
func TestPasswords(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	owner := f.owner.Principal.UserID()
	ed, editor, _ := f.person("ed@example.test", "editor")
	for _, user := range []string{owner, ed} {
		_, err := f.db.Exec(ctx, `INSERT INTO passwords (user_id, hash) VALUES ($1, '$argon2id$x')`, user)
		f.ok(err)
	}
	_, err := f.service.Password(ctx, editor, owner)
	want(t, err, permission.ErrForbidden)
	if since, err := f.service.Password(ctx, f.owner, ed); err != nil || since.IsZero() {
		t.Fatalf("Password() = %v, %v", since, err)
	}
	want(t, f.service.RemovePassword(ctx, editor, owner), permission.ErrForbidden)
	want(t, f.service.RemovePassword(ctx, stale(f.owner), owner), accounts.ErrReauth)
	f.ok(f.service.RemovePassword(ctx, f.owner, ed))
	f.ok(f.service.RemovePassword(ctx, f.owner, owner))
	want(t, f.service.RemovePassword(ctx, f.owner, owner), permission.ErrNotFound)

	want(t, f.service.TurnPasswords(ctx, editor, true), permission.ErrForbidden)
	want(t, f.service.TurnPasswords(ctx, stale(f.owner), true), accounts.ErrReauth)
	f.ok(f.service.TurnPasswords(ctx, f.owner, true))
	f.ok(f.service.TurnPasswords(ctx, f.owner, false))
	if on, err := f.store.PasswordsOn(ctx); err != nil || on {
		t.Fatalf("PasswordsOn() = %v, %v", on, err)
	}
	if f.refusals("accounts.passwordsOn") != 2 {
		t.Error("the refusals are not in the log")
	}
	f.db.Close()
	if _, err := f.service.Password(ctx, f.owner, ed); err == nil {
		t.Error("a closed pool answered")
	}
}

// ADR 0097: the links to the single sign-on provider are listed and removed like passkeys.
func TestIdentities(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	owner := f.owner.Principal.UserID()
	ed, editor, _ := f.person("ed@example.test", "editor")
	link := func(user string) (id string) {
		t.Helper()
		f.ok(f.db.QueryRow(ctx, `INSERT INTO identities (user_id, issuer, subject, email) VALUES ($1::uuid, 'https://id.example.test', $1::text, 'x') RETURNING id::text`, user).Scan(&id))
		return id
	}
	his, mine := link(ed), link(owner)
	_, err := f.service.Identities(ctx, editor, owner)
	want(t, err, permission.ErrForbidden)
	if all, err := f.service.Identities(ctx, f.owner, ed); err != nil || len(all) != 1 || all[0].ID != his {
		t.Fatalf("Identities() = %+v, %v", all, err)
	}
	want(t, f.service.RemoveIdentity(ctx, editor, owner, mine), permission.ErrForbidden)
	want(t, f.service.RemoveIdentity(ctx, stale(f.owner), owner, mine), accounts.ErrReauth)
	want(t, f.service.RemoveIdentity(ctx, f.owner, owner, his), permission.ErrNotFound)
	f.ok(f.service.RemoveIdentity(ctx, f.owner, ed, his))
	f.ok(f.service.RemoveIdentity(ctx, f.owner, owner, mine))
}
