package accounts

import (
	"context"
	"encoding/json"
	"net/netip"
	"time"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// Session is an open admin session, as a list shows it.
type Session struct {
	ID         string
	Method     string
	UserAgent  string
	Address    netip.Addr
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// read lets everyone see their own credentials, holders of users.read those of others, and holders of
// agents.manage those of agents only.
func (s *Service) read(ctx context.Context, by auth.Session, name, userID string) (action, error) {
	a := action{name: name, target: userID}
	if userID == by.Principal.UserID() {
		return a, nil
	}
	a.needs = []capability.Permission{readUsers}
	if !holds(by, manageAgents) {
		return a, nil
	}
	account, err := s.Store.Account(ctx, userID)
	if err != nil {
		return a, err
	}
	if account.Agent {
		a.needs = append(a.needs, manageAgents)
	}
	return a, nil
}

// Tokens lists the tokens of an account; their secrets are never available again.
func (s *Service) Tokens(ctx context.Context, by auth.Session, userID string) ([]auth.Token, error) {
	return listed(ctx, s, by, "tokens.list", userID, func() ([]auth.Token, error) { return s.Issued.Tokens(ctx, userID) })
}

// CreateToken creates a token and returns its secret once. The token service decides who may create
// which kind.
func (s *Service) CreateToken(ctx context.Context, by auth.Session, req auth.NewToken) (t auth.Token, secret auth.Secret, err error) {
	a := action{name: "tokens.create", target: req.OwnerID, sensitive: true}
	err = s.run(ctx, by, a, func() error {
		t, secret, err = s.Config.Tokens.CreateToken(ctx, by.Principal, req)
		return err
	})
	return t, secret, err
}

// RevokeToken revokes a token at once. Revoking one's own only takes access away and asks for nothing
// more; another account's needs users.manage, or agents.manage for an agent's.
func (s *Service) RevokeToken(ctx context.Context, by auth.Session, id string) error {
	t, err := s.Issued.Token(ctx, id)
	if err != nil {
		return err
	}
	a := action{name: "tokens.revoke", target: id}
	if t.OwnerID != by.Principal.UserID() {
		a.sensitive, a.needs = true, []capability.Permission{manageUsers}
		if t.Kind == auth.Agent {
			a.needs = append(a.needs, manageAgents)
		}
	}
	return s.run(ctx, by, a, func() error {
		if t.OwnerID != by.Principal.UserID() {
			if err := s.covers(ctx, by, t.OwnerID); err != nil {
				return err
			}
		}
		return s.Config.Tokens.RevokeToken(ctx, by.Principal, id)
	})
}

// OpenSessions lists the sessions of an account that still open.
func (s *Service) OpenSessions(ctx context.Context, by auth.Session, userID string) ([]Session, error) {
	return listed(ctx, s, by, "sessions.list", userID, func() ([]Session, error) { return s.Store.Sessions(ctx, userID, s.now()) })
}

// EndSession ends one session of an account.
func (s *Service) EndSession(ctx context.Context, by auth.Session, userID, sessionID string) error {
	return s.end(ctx, by, "sessions.end", userID, func(e audit.Event) error {
		e.Target = sessionID
		return s.Store.EndSession(ctx, userID, sessionID, e)
	})
}

// EndSessions ends every session of an account; of one's own, every other one.
func (s *Service) EndSessions(ctx context.Context, by auth.Session, userID string) error {
	keep := ""
	if userID == by.Principal.UserID() {
		keep = by.ID
	}
	return s.end(ctx, by, "sessions.endAll", userID, func(e audit.Event) error {
		return s.Store.EndSessions(ctx, userID, keep, e)
	})
}

func (s *Service) end(ctx context.Context, by auth.Session, name, userID string, do func(audit.Event) error) error {
	if userID != by.Principal.UserID() {
		return s.manage(ctx, by, name, userID, do)
	}
	return do(audit.New(ctx, by.Principal.AuditActor(), name, userID))
}

// listed loads something of an account the caller may read.
func listed[T any](ctx context.Context, s *Service, by auth.Session, name, userID string, load func() ([]T, error)) (all []T, err error) {
	a, err := s.read(ctx, by, name, userID)
	if err != nil {
		return nil, err
	}
	err = s.run(ctx, by, a, func() error {
		all, err = load()
		return err
	})
	return all, err
}

// Passkey is a passkey as its list shows it.
type Passkey struct {
	ID         string
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time
}

// Passkeys lists the passkeys of an account.
func (s *Service) Passkeys(ctx context.Context, by auth.Session, userID string) ([]Passkey, error) {
	return listed(ctx, s, by, "passkeys.list", userID, func() ([]Passkey, error) { return s.Store.Passkeys(ctx, userID) })
}

// RemovePasskey removes a passkey, one's own or of an account the caller covers: a credential change,
// which asks for a fresh proof of identity.
func (s *Service) RemovePasskey(ctx context.Context, by auth.Session, userID, passkeyID string) error {
	do := func(e audit.Event) error {
		e.Target = passkeyID
		return s.Store.RemovePasskey(ctx, userID, passkeyID, e)
	}
	const name = "passkeys.remove"
	if userID != by.Principal.UserID() {
		return s.manage(ctx, by, name, userID, do)
	}
	return s.run(ctx, by, action{name: name, target: userID, sensitive: true}, func() error {
		keys, err := s.Store.Passkeys(ctx, userID)
		if err != nil {
			return err
		}
		app, err := s.Store.SecondFactor(ctx, userID)
		if err != nil {
			return err
		}
		if err := s.keepsAFactor(ctx, userID, len(keys) != 1 || !app.Since.IsZero()); err != nil {
			return err
		}
		return do(audit.New(ctx, by.Principal.AuditActor(), name, userID))
	})
}

// Identity is a link to the single sign-on provider as its list shows it.
type Identity struct {
	ID         string
	Issuer     string
	Email      string
	CreatedAt  time.Time
	LastUsedAt time.Time
}

// Identities lists the links of an account to the single sign-on provider (ADR 0097).
func (s *Service) Identities(ctx context.Context, by auth.Session, userID string) ([]Identity, error) {
	load := func() ([]Identity, error) { return s.Store.Identities(ctx, userID) }
	return listed(ctx, s, by, "accounts.identities", userID, load)
}

// RemoveIdentity unlinks an account, one's own or one the caller covers.
func (s *Service) RemoveIdentity(ctx context.Context, by auth.Session, userID, identityID string) error {
	return s.removeOwn(ctx, by, "accounts.ssoUnlink", userID, func(e audit.Event) error {
		e.Detail, _ = json.Marshal(map[string]string{"identity": identityID}) // strings always encode
		return s.Store.RemoveIdentity(ctx, userID, identityID, e)
	})
}

// removeOwn removes a credential of the caller, or of an account they cover, with a fresh proof of identity.
func (s *Service) removeOwn(ctx context.Context, by auth.Session, name, userID string, do func(audit.Event) error) error {
	if userID != by.Principal.UserID() {
		return s.manage(ctx, by, name, userID, do)
	}
	return s.run(ctx, by, action{name: name, target: userID, sensitive: true}, func() error {
		return do(audit.New(ctx, by.Principal.AuditActor(), name, userID))
	})
}

// Line is one line of the audit log, with the name of its actor when it is still known.
type Line struct {
	ID        int64
	At        time.Time
	ActorKind audit.ActorKind
	ActorID   string
	ActorName string
	Action    string
	Target    string
	// TargetName names a target that is an account.
	TargetName string
	RequestID  string
	Address    netip.Addr
	Detail     []byte
}

// Category groups the actions F-USR-03 asks to see.
type Category string

// The categories of the viewer.
const (
	SignIns    Category = "sign-ins"
	Publishing Category = "publishing"
	Accounts   Category = "accounts"
	Schema     Category = "schema"
	AI         Category = "ai"
)

var categories = map[Category]bool{"": true, SignIns: true, Publishing: true, Accounts: true, Schema: true, AI: true}

// Filter narrows the audit log. Zero values do not filter.
type Filter struct {
	// Actor is the identifier or a part of the name of who acted.
	Actor string
	// Action is the start of an action, such as "tokens.".
	Action string
	// Target is a part of the target.
	Target   string
	Category Category
	Refused  bool
	Since    time.Time
	// Until is excluded.
	Until time.Time
	// Before returns the lines older than this one, for the next page.
	Before int64
}

// AuditPage is how many lines one page holds.
const AuditPage = 50

// AuditLog returns a page of the log, newest first, and the line to continue from, 0 at the end
// (F-USR-03).
func (s *Service) AuditLog(ctx context.Context, by auth.Session, f Filter) (lines []Line, next int64, err error) {
	err = s.run(ctx, by, action{name: "audit.read", needs: []capability.Permission{readAudit}}, func() error {
		if !categories[f.Category] {
			return permission.ErrInvalid
		}
		lines, err = s.Store.AuditLog(ctx, f)
		return err
	})
	if len(lines) > AuditPage {
		lines, next = lines[:AuditPage], lines[AuditPage-1].ID
	}
	return lines, next, err
}
