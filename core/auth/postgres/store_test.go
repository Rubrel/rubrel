package postgres

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/database/databasetest"
	"github.com/rubrel/rubrel/core/permission"
)

func testStore(t *testing.T) (*pgxpool.Pool, *Store) {
	t.Helper()
	db := databasetest.Open(t)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatalf("Migrate() = %v", err)
	}
	return db, NewStore(db)
}

func newUser(t *testing.T, s *Store, email string) string {
	t.Helper()
	id, err := s.CreateUser(t.Context(), email, "Test user")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func countEvents(t *testing.T, db *pgxpool.Pool, action string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM audit_log WHERE action = $1`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

var by = audit.Actor{Kind: audit.User, ID: "tester"}

// ADR 0013 and ADR 0016: the five default roles are seeded, valid, and the agent role holds nothing an
// agent may never hold.
func TestDefaultRolesAreSeeded(t *testing.T) {
	_, s := testStore(t)
	for _, handle := range []string{"technical_admin", "site_admin", "managing_editor", "editor", "ai_agent"} {
		r, err := s.RoleByHandle(t.Context(), handle)
		if err != nil {
			t.Fatalf("%s: %v", handle, err)
		}
		if err := r.Validate(); err != nil {
			t.Errorf("%s: %v", handle, err)
		}
		if r.Unrestricted != (handle == "technical_admin") || r.ForAgents != (handle == "ai_agent") {
			t.Errorf("%s: unrestricted=%v for_agents=%v", handle, r.Unrestricted, r.ForAgents)
		}
	}
}

// Roles round-trip with their grants and field rules; versions guard concurrent edits; every change is
// audited in the same transaction.
func TestRolesRoundTrip(t *testing.T) {
	db, s := testStore(t)
	ctx := t.Context()
	read, _ := capability.ParsePermission("entries:articles.read")
	r := permission.Role{Handle: "reviewer", Name: "Reviewer",
		Grants:     []permission.Grant{{Permission: read, Scope: permission.All}},
		FieldRules: []permission.FieldRule{{Collection: "articles", Field: "notes", Access: permission.Hidden}}}
	created, err := s.CreateRole(ctx, r, audit.New(ctx, by, "roles.create", r.Handle))
	if err != nil || created.Version != 1 {
		t.Fatalf("CreateRole() = %+v, %v", created, err)
	}
	if _, err := s.CreateRole(ctx, r, audit.New(ctx, by, "roles.create", r.Handle)); !errors.Is(err, permission.ErrConflict) {
		t.Fatalf("CreateRole() with a taken handle = %v, want ErrConflict", err)
	}
	got, err := s.Role(ctx, created.ID)
	if err != nil || len(got.Grants) != 1 || got.Grants[0] != r.Grants[0] || len(got.FieldRules) != 1 || got.FieldRules[0] != r.FieldRules[0] {
		t.Fatalf("Role() = %+v, %v", got, err)
	}

	got.Grants, got.FieldRules = nil, nil
	updated, err := s.UpdateRole(ctx, got, audit.New(ctx, by, "roles.update", r.Handle))
	if err != nil || updated.Version != 2 {
		t.Fatalf("UpdateRole() = %+v, %v", updated, err)
	}
	if _, err := s.UpdateRole(ctx, got, audit.New(ctx, by, "roles.update", r.Handle)); !errors.Is(err, permission.ErrConflict) {
		t.Fatalf("UpdateRole() on a stale version = %v, want ErrConflict", err)
	}
	if again, _ := s.Role(ctx, created.ID); len(again.Grants) != 0 || len(again.FieldRules) != 0 {
		t.Fatalf("grants after update = %+v", again)
	}
	if _, err := s.Role(ctx, 999); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("Role(999) = %v, want ErrNotFound", err)
	}
	if n := countEvents(t, db, "roles.create") + countEvents(t, db, "roles.update"); n != 2 {
		t.Fatalf("%d role events, want 2 (failed writes leave none)", n)
	}
}

func TestUserRoles(t *testing.T) {
	_, s := testStore(t)
	ctx := t.Context()
	editor, err := s.RoleByHandle(ctx, "editor")
	if err != nil {
		t.Fatal(err)
	}
	user := newUser(t, s, "reviewer@example.test")
	if err := s.SetUserRoles(ctx, user, []int64{editor.ID}, audit.New(ctx, by, "roles.assign", user)); err != nil {
		t.Fatal(err)
	}
	if refs, err := s.RolesOf(ctx, user); err != nil || len(refs) != 1 || refs[0] != (permission.RoleRef{ID: editor.ID, Version: 1}) {
		t.Fatalf("RolesOf() = %v, %v", refs, err)
	}
	if err := s.SetUserRoles(ctx, user, []int64{999}, audit.New(ctx, by, "roles.assign", user)); !errors.Is(err, permission.ErrNotFound) {
		t.Fatalf("SetUserRoles() with a missing role = %v, want ErrNotFound", err)
	}
}

// tokenFixture is a technical administrator with one personal token limited to 192.0.2.0/24, created
// through the services.
type tokenFixture struct {
	db     *pgxpool.Pool
	store  *Store
	tokens *auth.Service
	owner  string
	user   *auth.Principal
	token  auth.Token
	secret auth.Secret
}

func newTokenFixture(t *testing.T) tokenFixture {
	t.Helper()
	db, s := testStore(t)
	ctx := t.Context()
	perms := permission.NewService(s)
	f := tokenFixture{db: db, store: s, tokens: auth.NewService(s, perms), owner: newUser(t, s, "owner@example.test")}
	admin, err := s.RoleByHandle(ctx, "technical_admin")
	if err == nil {
		err = s.SetUserRoles(ctx, f.owner, []int64{admin.ID}, audit.New(ctx, by, "roles.assign", f.owner))
	}
	var set *permission.Set
	if err == nil {
		set, err = perms.For(ctx, f.owner)
	}
	if err == nil {
		f.user = auth.UserPrincipal(f.owner, set)
		f.token, f.secret, err = f.tokens.CreateToken(ctx, f.user, auth.NewToken{Kind: auth.Personal, Name: "CI",
			ExpiresAt: time.Now().Add(time.Hour), Restrictions: auth.Restrictions{Networks: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}})
	}
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// secondAdministrator adds another technical administrator able to sign in.
func (f tokenFixture) secondAdministrator(t *testing.T) string {
	t.Helper()
	ctx := t.Context()
	id := newUser(t, f.store, "second@example.test")
	admin, err := f.store.RoleByHandle(ctx, "technical_admin")
	if err == nil {
		err = f.store.SetUserRoles(ctx, id, []int64{admin.ID}, audit.New(ctx, by, "roles.assign", id))
	}
	if err == nil {
		_, err = f.store.CreateToken(ctx, auth.Token{Kind: auth.Personal, OwnerID: id, Name: "t", DisplayPrefix: "x",
			ExpiresAt: time.Now().Add(time.Hour)}, sessionKey("second"), audit.New(ctx, by, "tokens.create", ""))
	}
	if err != nil {
		t.Fatal(err)
	}
	return id
}

var office = netip.MustParseAddr("192.0.2.5")

// ADR 0013: only the SHA-256 of a token is stored; a hash is never stored twice.
func TestTokensAreStoredHashed(t *testing.T) {
	f := newTokenFixture(t)
	ctx := t.Context()
	var stored []byte
	if err := f.db.QueryRow(ctx, `SELECT hash FROM api_tokens WHERE id = $1`, f.token.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if want := sha256.Sum256([]byte(f.secret.Reveal())); !bytes.Equal(stored, want[:]) {
		t.Fatal("the stored hash is not the SHA-256 of the token")
	}
	dup := auth.Token{Kind: auth.Personal, OwnerID: f.owner, Name: "dup", DisplayPrefix: "x", ExpiresAt: time.Now().Add(time.Hour)}
	if _, err := f.store.CreateToken(ctx, dup, stored, audit.New(ctx, by, "tokens.create", "")); !errors.Is(err, auth.ErrInvalid) {
		t.Fatalf("CreateToken() with a hash already used = %v, want ErrInvalid", err)
	}
	// A public read token may never expire: it is stored without an expiry.
	public, _, err := f.tokens.CreateToken(ctx, f.user, auth.NewToken{Kind: auth.PublicRead, Name: "Front end"})
	if got, _ := f.store.Token(ctx, public.ID); err != nil || !got.ExpiresAt.IsZero() || got.Kind != auth.PublicRead {
		t.Fatalf("public read token = %+v, %v", got, err)
	}
}

// End to end: a user's role grants a token its permissions; the first use from an address is audited
// with the request ID.
func TestTokensAuthenticateOnPostgres(t *testing.T) {
	f := newTokenFixture(t)
	ctx := audit.WithRequestID(t.Context(), "req-42")
	for range 2 {
		p, err := f.tokens.Authenticate(ctx, f.secret.Reveal(), office)
		if err != nil || !p.Allows(perm(t, "entries:articles.publish")) || p.UserID() != f.owner {
			t.Fatalf("Authenticate() = %+v, %v", p, err)
		}
	}
	var n int
	var request, address string
	err := f.db.QueryRow(ctx, `SELECT count(*), min(request_id), min(host(address)) FROM audit_log
		WHERE action = 'tokens.newAddress'`).Scan(&n, &request, &address)
	if err != nil || n != 1 || request != "req-42" || address != "192.0.2.5" {
		t.Fatalf("new address events = %d %q %q, %v; want one", n, request, address, err)
	}
	list, err := f.tokens.Tokens(ctx, f.user)
	if err != nil || len(list) != 1 || list[0].LastUsedAt.IsZero() || len(list[0].Restrictions.Networks) != 1 || list[0].DisplayPrefix != f.secret.Reveal()[:12] {
		t.Fatalf("Tokens() = %+v, %v", list, err)
	}
}

// Disabled owners and revoked tokens are refused at once.
func TestTokensAreRevocable(t *testing.T) {
	f := newTokenFixture(t)
	ctx := t.Context()
	if err := f.tokens.RevokeToken(ctx, f.user, f.token.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tokens.Authenticate(ctx, f.secret.Reveal(), office); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("revoked token: %v, want ErrInvalidToken", err)
	}
	if got, _ := f.store.Token(ctx, f.token.ID); got.RevokedAt.IsZero() {
		t.Fatal("token not revoked")
	}
	if n := countEvents(t, f.db, "tokens.create") + countEvents(t, f.db, "tokens.revoke"); n != 2 {
		t.Fatalf("%d token events, want 2", n)
	}
	for _, id := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		if err := f.store.RevokeToken(ctx, id, time.Now(), audit.New(ctx, by, "tokens.revoke", id)); !errors.Is(err, auth.ErrNotFound) {
			t.Errorf("RevokeToken(%s) = %v, want ErrNotFound", id, err)
		}
	}

	other := newTokenFixture(t)
	off := audit.New(ctx, by, "accounts.disable", other.owner)
	if err := other.store.SetDisabled(ctx, other.owner, true, off); !errors.Is(err, permission.ErrLastAdmin) {
		t.Fatalf("disabling the last technical administrator = %v, want ErrLastAdmin", err)
	}
	other.secondAdministrator(t)
	if err := other.store.SetDisabled(ctx, other.owner, true, off); err != nil {
		t.Fatal(err)
	}
	if _, err := other.tokens.Authenticate(ctx, other.secret.Reveal(), office); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("token of a disabled user: %v, want ErrInvalidToken", err)
	}
}

// ADR 0013: the audit log is append-only, even for the application's own database user.
func TestAuditLogIsAppendOnly(t *testing.T) {
	db, s := testStore(t)
	ctx := t.Context()
	if err := s.SetUserRoles(ctx, newUser(t, s, "a@example.test"), nil, audit.New(ctx, by, "roles.assign", "a")); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{`UPDATE audit_log SET action = 'x'`, `DELETE FROM audit_log`, `TRUNCATE audit_log`} {
		if _, err := db.Exec(ctx, statement); err == nil {
			t.Errorf("%s succeeded on the append-only audit log", statement)
		}
	}
}

// Every method reports a database failure instead of hiding it.
func TestDatabaseFailuresAreReported(t *testing.T) {
	db, s := testStore(t)
	db.Close()
	ctx := context.Background()
	e := audit.Event{Actor: by}
	calls := map[string]func() error{
		"CreateUser":       func() error { _, err := s.CreateUser(ctx, "a", "b"); return err },
		"RolesOf":          func() error { _, err := s.RolesOf(ctx, "a"); return err },
		"Role":             func() error { _, err := s.Role(ctx, 1); return err },
		"CreateRole":       func() error { _, err := s.CreateRole(ctx, permission.Role{}, e); return err },
		"UpdateRole":       func() error { _, err := s.UpdateRole(ctx, permission.Role{}, e); return err },
		"SetUserRoles":     func() error { return s.SetUserRoles(ctx, "a", nil, e) },
		"CreateToken":      func() error { _, err := s.CreateToken(ctx, auth.Token{}, nil, e); return err },
		"CredentialByHash": func() error { _, err := s.CredentialByHash(ctx, nil); return err },
		"Tokens":           func() error { _, err := s.Tokens(ctx, "a"); return err },
		"RevokeToken":      func() error { return s.RevokeToken(ctx, "a", time.Now(), e) },
		"UseToken":         func() error { return s.UseToken(ctx, "a", time.Now(), netip.Addr{}, e) },
	}
	for name, call := range calls {
		if err := call(); err == nil {
			t.Errorf("%s on a closed pool = nil, want an error", name)
		}
	}
}

func perm(t *testing.T, s string) capability.Permission {
	t.Helper()
	p, err := capability.ParsePermission(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// ADR 0016: an agent token is bound to an account holding agent roles only, and never publishes.
func TestAgentTokensOnPostgres(t *testing.T) {
	f := newTokenFixture(t)
	ctx := t.Context()
	agentRole, err := f.store.RoleByHandle(ctx, "ai_agent")
	if err != nil {
		t.Fatal(err)
	}
	account := newUser(t, f.store, "agent@example.test")
	if err := f.store.SetUserRoles(ctx, account, []int64{agentRole.ID}, audit.New(ctx, by, "roles.assign", account)); err != nil {
		t.Fatal(err)
	}
	day := time.Now().Add(24 * time.Hour)
	_, secret, err := f.tokens.CreateToken(ctx, f.user, auth.NewToken{Kind: auth.Agent, Name: "Agent", OwnerID: account, ExpiresAt: day})
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.tokens.Authenticate(ctx, secret.Reveal(), office)
	if err != nil || !p.Allows(perm(t, "assets.read")) || p.Allows(perm(t, "assets.delete")) {
		t.Fatalf("agent principal = %+v, %v", p, err)
	}
	_, _, err = f.tokens.CreateToken(ctx, f.user, auth.NewToken{Kind: auth.Agent, Name: "Borrow", OwnerID: f.owner, ExpiresAt: day})
	if !errors.Is(err, auth.ErrForbidden) {
		t.Fatalf("agent token for a technical administrator = %v, want ErrForbidden", err)
	}
}

// ADR 0045: an event no write carries is appended on its own, with its detail.
func TestRecordAppendsAnEvent(t *testing.T) {
	db, s := testStore(t)
	for action, detail := range map[string]string{"articles.get": `{"ai": true}`, "articles.list": ""} {
		e := audit.Event{Actor: by, Action: action, Detail: json.RawMessage(detail)}
		if detail == "" {
			e.Detail = nil
		}
		if err := s.Record(t.Context(), e); err != nil {
			t.Fatal(err)
		}
		var stored string
		if err := db.QueryRow(t.Context(), `SELECT detail::text FROM audit_log WHERE action = $1`, action).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if want := cmp.Or(detail, "{}"); stored != want {
			t.Errorf("%s: detail = %s, want %s", action, stored, want)
		}
	}
}
