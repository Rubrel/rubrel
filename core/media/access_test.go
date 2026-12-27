package media

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Spec: F-USR-01, ADR-0013, ADR-0049: every operation of the library checks the caller, own scope
// included.

func grant(resource, qualifier string, action capability.Action, scope permission.Scope) permission.Grant {
	return permission.Grant{Permission: capability.Permission{Resource: resource, Qualifier: qualifier, Action: action}, Scope: scope}
}

func as(t *testing.T, user string, grants []permission.Grant, rules ...permission.FieldRule) context.Context {
	t.Helper()
	set := permission.Compile(permission.Role{Handle: "r", Grants: grants, FieldRules: rules})
	return auth.WithPrincipal(t.Context(), auth.UserPrincipal(user, set))
}

func TestPermissionsOverTheLibrary(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	mine := ingestImage(t, f, 2, 2) // uploaded by user-1
	nobody := as(t, "user-2", nil)
	author := as(t, "user-1", []permission.Grant{
		grant("assets", "", capability.Read, permission.All), grant("assets", "", capability.Update, permission.Own),
		grant("assets", "", capability.Create, permission.All),
	})
	other := as(t, "user-2", []permission.Grant{
		grant("assets", "", capability.Read, permission.Own), grant("assets", "", capability.Update, permission.Own),
	})

	_, ingest := f.svc.Ingest(nobody, upload("a.png", pngImage(t, 2, 2)))
	_, read := f.svc.Asset(nobody, mine.ID)
	_, list := f.svc.Assets(nobody, Query{})
	_, ownList := f.svc.Assets(other, Query{})
	_, open := f.svc.Open(other, mine.ID)
	_, _, usages := f.svc.Usages(nobody, mine.ID)
	_, edit := f.svc.SetFocalPoint(other, mine.ID, Center)
	for name, err := range map[string]error{
		"upload": ingest, "read": read, "list": list, "list with an own grant": ownList, "open": open, "usages": usages,
		"update another's file": edit, "delete": f.svc.Delete(author, mine.ID), "force": f.svc.ForceDelete(author, mine.ID),
	} {
		if !errors.Is(err, ErrForbidden) {
			t.Errorf("%s = %v, want ErrForbidden", name, err)
		}
	}
	if _, err := f.svc.SetFocalPoint(author, mine.ID, Center); err != nil {
		t.Errorf("updating one's own file = %v", err)
	}
	a, err := f.svc.Ingest(author, upload("b.png", pngImage(t, 2, 2)))
	if err != nil {
		t.Fatalf("Ingest() with assets.create = %v", err)
	}
	if last := f.repo.Events[len(f.repo.Events)-1]; last.Actor.ID != "user-1" || last.Target != "assets/"+a.ID {
		t.Errorf("audit line = %+v, want the uploader", last)
	}
}

func TestUsagesShowOnlyWhatTheCallerMayRead(t *testing.T) {
	f := newFixture(t, DefaultLimits())
	a := ingestImage(t, f, 2, 2)
	f.repo.Used = map[string][]Usage{a.ID: {
		{Collection: "articles", EntryID: "1", Title: "Mine", AuthorID: "user-2"},
		{Collection: "articles", EntryID: "2", Title: "Theirs", AuthorID: "user-9"},
		{Collection: "pages", EntryID: "3", Title: "Secret title"},
		{Collection: "secrets", EntryID: "4", Title: "Hidden"},
	}}
	ctx := as(t, "user-2", []permission.Grant{
		grant("assets", "", capability.Read, permission.All),
		grant("entries", "articles", capability.Read, permission.Own),
		grant("entries", "pages", capability.Read, permission.All),
	}, permission.FieldRule{Collection: "pages", Field: "title", Access: permission.Hidden})
	usages, hidden, err := f.svc.Usages(ctx, a.ID)
	if err != nil || hidden != 2 || len(usages) != 2 || usages[0].Title != "Mine" || usages[1].Title != "" {
		t.Fatalf("Usages() = %+v, %d hidden, %v", usages, hidden, err)
	}
}

type owners struct{ set *permission.Set }

func (o owners) For(context.Context, string) (*permission.Set, error)     { return o.set, nil }
func (owners) RolesOf(context.Context, string) ([]permission.Role, error) { return nil, nil }

type oneToken struct {
	auth.TokenStore
	credential auth.Credential
}

func (o oneToken) CredentialByHash(context.Context, []byte) (auth.Credential, error) {
	return o.credential, nil
}

func (oneToken) UseToken(context.Context, string, time.Time, netip.Addr, audit.Event) error {
	return nil
}

func TestAnAgentNeverDeletes(t *testing.T) {
	set := permission.Compile(permission.Role{Handle: "r", Grants: []permission.Grant{grant("assets", "", capability.Delete, permission.All)}})
	// An agent token, authenticated as a request would.
	raw := "rbl_" + string(auth.Agent) + "_" + strings.Repeat("a", 52)
	hash := sha256.Sum256([]byte(raw))
	service := auth.NewService(oneToken{credential: auth.Credential{Token: auth.Token{ID: "t", Kind: auth.Agent, OwnerID: "u"}, Hash: hash[:]}}, owners{set})
	agent, err := service.Authenticate(t.Context(), raw, netip.Addr{})
	if err != nil {
		t.Fatalf("Authenticate() = %v", err)
	}
	ctx := auth.WithPrincipal(t.Context(), agent)
	if err := permit(ctx, capability.Delete, "u"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("an agent deleting = %v, want ErrForbidden", err)
	}
}

// F-MED-06: what a file says of the right to use it.
func TestRights(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for days, want := range map[int]string{-1: RightsExpired, 5: RightsExpiring, 40: ""} {
		day := now.AddDate(0, 0, days)
		if got := (Asset{ExpiresOn: &day}).Rights(now); got != want {
			t.Errorf("rights ending in %d days = %q, want %q", days, got, want)
		}
	}
	if got := (Asset{}).Rights(now); got != "" {
		t.Errorf("rights without an end = %q", got)
	}
}
