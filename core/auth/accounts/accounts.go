// Package accounts administers the people and agents of a site: invitations, roles, tokens, sessions
// and the audit log (F-USR-01..03, ADR 0052). It is what the admin's account routes call.
//
// Every method takes the open session of its caller and decides alone whether it may run: the
// permission, the full access and the fresh proof of identity a change needs, and the rule that nobody
// acts beyond what they hold. A refusal is written to the audit log.
package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
)

// ErrReauth refuses a sensitive action until the caller proves who they are again.
var ErrReauth = auth.ErrReauth

// Account is a person or a site agent.
type Account struct {
	ID    string
	Email string
	Name  string
	// Agent marks an agent's account: it holds agent roles only and never signs in (ADR 0016).
	Agent      bool
	DisabledAt time.Time
	CreatedAt  time.Time
	// Roles are role handles, sorted.
	Roles []string
	// SignedUp says the account has had a token, a passkey, a password or a link to the single sign-on provider.
	SignedUp bool
	// InvitedUntil is when its pending sign-in code expires, zero without one.
	InvitedUntil time.Time
}

// NewAccount is a request to add an account.
type NewAccount struct {
	Email string
	Name  string
	Agent bool
	Roles []string
}

// Invitation is a pending sign-in code, stored as its hash.
type Invitation struct {
	Hash      []byte
	ExpiresAt time.Time
}

// Store persists what the service administers. Every write appends its audit event in the same
// transaction.
type Store interface {
	PrivacyStore
	Accounts(ctx context.Context) ([]Account, error)
	// Account returns one account, or permission.ErrNotFound.
	Account(ctx context.Context, id string) (Account, error)
	// CreateAccount stores an account with its roles and, when set, its invitation. It sets the
	// event's target to the new ID, and returns permission.ErrConflict for an email already used.
	CreateAccount(ctx context.Context, a NewAccount, roleIDs []int64, invitation *Invitation, e audit.Event) (string, error)
	Rename(ctx context.Context, id, name string, e audit.Event) error
	// SetDisabled disables or enables an account; disabling ends its sessions and invitation. It returns
	// permission.ErrLastAdmin rather than disable the last technical administrator.
	SetDisabled(ctx context.Context, id string, disabled bool, e audit.Event) error
	// Invite replaces the pending invitation of an account.
	Invite(ctx context.Context, id string, invitation Invitation, e audit.Event) error
	RoleSummaries(ctx context.Context) ([]RoleSummary, error)
	// DeleteRole removes a role nobody holds, or returns permission.ErrConflict.
	DeleteRole(ctx context.Context, id int64, e audit.Event) error
	Sessions(ctx context.Context, userID string, now time.Time) ([]Session, error)
	// EndSession ends one session of a user, or returns permission.ErrNotFound.
	EndSession(ctx context.Context, userID, sessionID string, e audit.Event) error
	// EndSessions ends every session of a user but keep ("" ends all).
	EndSessions(ctx context.Context, userID, keep string, e audit.Event) error
	AuditLog(ctx context.Context, f Filter) ([]Line, error)
	Passkeys(ctx context.Context, userID string) ([]Passkey, error)
	// RemovePasskey removes one passkey of a user and ends its sessions, or returns permission.ErrNotFound,
	// or permission.ErrLastAdmin rather than leave no technical administrator able to sign in.
	RemovePasskey(ctx context.Context, userID, passkeyID string, e audit.Event) error
	SecondFactor(ctx context.Context, userID string) (SecondFactor, error)
	// RemoveSecondFactor removes the authenticator app of an account, with its recovery codes when it has no
	// passkey, and ends its sessions but keep. It returns permission.ErrNotFound without an app.
	RemoveSecondFactor(ctx context.Context, userID, keep string, e audit.Event) error
	// RequireSecondFactor sets whether the holders of a role need a second factor; nil follows the rule.
	RequireSecondFactor(ctx context.Context, roleID int64, required *bool, e audit.Event) error
	// Password returns when the password of an account was set, zero without one.
	Password(ctx context.Context, userID string) (time.Time, error)
	// RemovePassword removes the password of an account and ends the sessions it opened. It returns
	// permission.ErrNotFound without one, or permission.ErrLastAdmin like RemovePasskey.
	RemovePassword(ctx context.Context, userID string, e audit.Event) error
	// TurnPasswords lets the site use passwords, or not: then the sessions they opened end. It returns
	// permission.ErrLastAdmin like RemovePasskey.
	TurnPasswords(ctx context.Context, on bool, e audit.Event) error
	Identities(ctx context.Context, userID string) ([]Identity, error)
	// RemoveIdentity unlinks an account from the single sign-on provider and ends the sessions opened there. It
	// returns permission.ErrNotFound for one that is not there.
	RemoveIdentity(ctx context.Context, userID, identityID string, e audit.Event) error
	Record(ctx context.Context, e audit.Event) error
}

// Permissions manages roles; permission.Service implements it.
type Permissions interface {
	RolesOf(ctx context.Context, userID string) ([]permission.Role, error)
	CreateRole(ctx context.Context, by permission.Actor, r permission.Role) (permission.Role, error)
	UpdateRole(ctx context.Context, by permission.Actor, r permission.Role) (permission.Role, error)
	AssignRoles(ctx context.Context, by permission.Actor, userID string, handles ...string) error
}

// Tokens issues and revokes tokens; auth.Service implements it.
type Tokens interface {
	CreateToken(ctx context.Context, by *auth.Principal, req auth.NewToken) (auth.Token, auth.Secret, error)
	RevokeToken(ctx context.Context, by *auth.Principal, id string) error
}

// TokenReader reads stored tokens; the token store implements it.
type TokenReader interface {
	Token(ctx context.Context, id string) (auth.Token, error)
	Tokens(ctx context.Context, ownerID string) ([]auth.Token, error)
}

// Config is what the service works with.
type Config struct {
	Store       Store
	Roles       permission.Store
	Permissions Permissions
	Tokens      Tokens
	Issued      TokenReader
	Sessions    *auth.Sessions
}

// Service administers accounts. It is safe for concurrent use.
type Service struct {
	Config
	now func() time.Time
}

// NewService returns the account service.
func NewService(c Config) *Service { return &Service{Config: c, now: time.Now} }

var (
	readUsers    = capability.Permission{Resource: "users", Action: capability.Read}
	manageUsers  = capability.Permission{Resource: "users", Action: capability.Manage}
	manageAgents = capability.Permission{Resource: "agents", Action: capability.Manage}
	// manageSettings says who chooses which roles need a second factor.
	manageSettings = capability.Permission{Resource: "settings", Action: capability.Manage}
	readAudit      = capability.Permission{Resource: "audit", Action: capability.Read}
)

// action is one thing a caller asks for, as the audit log names it.
type action struct {
	name, target string
	// needs is the permission, with scope all; none for what concerns the caller alone.
	needs []capability.Permission
	// sensitive asks for full access and a fresh proof of identity: every change of accounts, roles
	// and credentials.
	sensitive bool
}

// run checks an action, does it, and records a refusal, whether it comes from the checks here or from
// the services underneath.
func (s *Service) run(ctx context.Context, by auth.Session, a action, do func() error) error {
	err := s.allow(by, a)
	if err == nil {
		err = do()
	}
	reason := refusal(err)
	if reason == "" {
		return err
	}
	e := audit.New(ctx, by.Principal.AuditActor(), a.name, a.target)
	e.Detail, _ = json.Marshal(map[string]string{"outcome": "refused", "reason": reason}) // strings always encode
	if lost := s.Store.Record(context.WithoutCancel(ctx), e); lost != nil {
		return errors.Join(err, lost)
	}
	return err
}

func refusal(err error) string {
	switch {
	case errors.Is(err, ErrReauth):
		return "reauthentication"
	case errors.Is(err, permission.ErrForbidden), errors.Is(err, auth.ErrForbidden):
		return "permission"
	case errors.Is(err, permission.ErrLastAdmin):
		return "last_administrator"
	}
	return ""
}

func (s *Service) allow(by auth.Session, a action) error {
	if len(a.needs) > 0 && !slices.ContainsFunc(a.needs, func(p capability.Permission) bool { return holds(by, p) }) {
		return fmt.Errorf("%s required: %w", a.needs[0], permission.ErrForbidden)
	}
	switch {
	case !a.sensitive:
		return nil
	case !by.Principal.FullAccess():
		return fmt.Errorf("this session is restricted by its token: %w", permission.ErrForbidden)
	case !s.Sessions.Fresh(by):
		return ErrReauth
	}
	return nil
}

func holds(by auth.Session, p capability.Permission) bool {
	scope, ok := by.Principal.Scope(p)
	return ok && scope == permission.All
}

// covers refuses to act on an account that holds more than the caller does (ADR 0052).
func (s *Service) covers(ctx context.Context, by auth.Session, id string) error {
	roles, err := s.Permissions.RolesOf(ctx, id)
	if err != nil {
		return err
	}
	for _, r := range roles {
		if err := permission.Covers(by.Principal, r); err != nil {
			return err
		}
	}
	return nil
}

// RefuseToken records that a token tried to administer accounts, which only signed-in people do.
func (s *Service) RefuseToken(ctx context.Context, by *auth.Principal, route string) error {
	e := audit.New(ctx, by.AuditActor(), "accounts.tokenRefused", route)
	e.Detail = json.RawMessage(`{"outcome":"refused","reason":"token"}`)
	return s.Store.Record(context.WithoutCancel(ctx), e)
}

// manage is a sensitive change of an account the caller covers.
func (s *Service) manage(ctx context.Context, by auth.Session, name, id string, do func(audit.Event) error) error {
	a := action{name: name, target: id, needs: []capability.Permission{manageUsers}, sensitive: true}
	return s.run(ctx, by, a, func() error {
		if err := s.covers(ctx, by, id); err != nil {
			return err
		}
		return do(audit.New(ctx, by.Principal.AuditActor(), name, id))
	})
}

// List returns every account.
func (s *Service) List(ctx context.Context, by auth.Session) (all []Account, err error) {
	err = s.run(ctx, by, action{name: "accounts.list", needs: []capability.Permission{readUsers}}, func() error {
		all, err = s.Store.Accounts(ctx)
		return err
	})
	return all, err
}

// Get returns one account; everyone may read their own.
func (s *Service) Get(ctx context.Context, by auth.Session, id string) (a Account, err error) {
	need := action{name: "accounts.get", target: id}
	if id != by.Principal.UserID() {
		need.needs = []capability.Permission{readUsers}
	}
	err = s.run(ctx, by, need, func() error {
		a, err = s.Store.Account(ctx, id)
		return err
	})
	return a, err
}

// Add creates an account with its roles. A person receives a sign-in code, returned once; an agent's
// account never signs in and gets none.
func (s *Service) Add(ctx context.Context, by auth.Session, n NewAccount) (id string, code auth.Secret, err error) {
	a := action{name: "accounts.create", needs: []capability.Permission{manageUsers}, sensitive: true}
	err = s.run(ctx, by, a, func() error {
		n.Email, n.Name = strings.TrimSpace(n.Email), strings.TrimSpace(n.Name)
		ids, err := s.rolesFor(ctx, by, n.Agent, n.Roles)
		if err != nil {
			return err
		}
		var invitation *Invitation
		if n.Agent {
			n.Email = "agent-" + strings.ToLower(randomName()) + "@agents.invalid"
		} else {
			var hash []byte
			code, hash = auth.NewInviteCode()
			invitation = &Invitation{Hash: hash, ExpiresAt: s.now().Add(auth.InvitationLifetime)}
		}
		if err := checkIdentity(n.Email, n.Name); err != nil {
			return err
		}
		id, err = s.Store.CreateAccount(ctx, n, ids, invitation, audit.New(ctx, by.Principal.AuditActor(), a.name, ""))
		return err
	})
	if err != nil {
		return "", auth.Secret{}, err
	}
	return id, code, nil
}

// rolesFor resolves the roles of a new assignment: the caller covers each of them, and they suit the
// kind of the account.
func (s *Service) rolesFor(ctx context.Context, by auth.Session, agent bool, handles []string) ([]int64, error) {
	ids := make([]int64, 0, len(handles))
	for _, h := range handles {
		r, err := s.Roles.RoleByHandle(ctx, h)
		if err != nil {
			return nil, err
		}
		if r.ForAgents != agent {
			return nil, fmt.Errorf("%w: agent roles are for agent accounts, and only for them", permission.ErrInvalid)
		}
		if err := permission.Covers(by.Principal, r); err != nil {
			return nil, err
		}
		if slices.Contains(ids, r.ID) {
			return nil, fmt.Errorf("%w: the role %s is listed twice", permission.ErrInvalid, h)
		}
		ids = append(ids, r.ID)
	}
	return ids, nil
}

// MaxName and MaxEmail bound the name, in characters, and the email of an account.
const MaxName, MaxEmail = 100, 254

func checkName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > MaxName {
		return fmt.Errorf("%w: the name must have 1 to %d characters", permission.ErrInvalid, MaxName)
	}
	return nil
}

// CheckEmail refuses what is not a bare email address, for every way an account is made.
func CheckEmail(email string) error {
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > MaxEmail {
		return fmt.Errorf("%w: enter an email address", permission.ErrInvalid)
	}
	return nil
}

func checkIdentity(email, name string) error {
	if err := CheckEmail(email); err != nil {
		return err
	}
	return checkName(name)
}

// Code gives a new sign-in code to a person, to invite them again or give access back.
func (s *Service) Code(ctx context.Context, by auth.Session, id string) (code auth.Secret, err error) {
	err = s.manage(ctx, by, "accounts.code", id, func(e audit.Event) error {
		account, err := s.Store.Account(ctx, id)
		if err != nil {
			return err
		}
		if account.Agent || !account.DisabledAt.IsZero() {
			return fmt.Errorf("%w: only an enabled person signs in", permission.ErrInvalid)
		}
		var hash []byte
		code, hash = auth.NewInviteCode()
		return s.Store.Invite(ctx, id, Invitation{Hash: hash, ExpiresAt: s.now().Add(auth.InvitationLifetime)}, e)
	})
	if err != nil {
		return auth.Secret{}, err
	}
	return code, nil
}

// Rename changes the name of an account. One's own name needs nothing more than a session.
func (s *Service) Rename(ctx context.Context, by auth.Session, id, name string) error {
	name = strings.TrimSpace(name)
	do := func(e audit.Event) error {
		if err := checkName(name); err != nil {
			return err
		}
		return s.Store.Rename(ctx, id, name, e)
	}
	if id != by.Principal.UserID() {
		return s.manage(ctx, by, "accounts.rename", id, do)
	}
	return do(audit.New(ctx, by.Principal.AuditActor(), "accounts.rename", id))
}

// Disable stops an account from signing in and using its tokens, at once.
func (s *Service) Disable(ctx context.Context, by auth.Session, id string) error {
	return s.setDisabled(ctx, by, "accounts.disable", id, true)
}

// Enable lets a disabled account work again.
func (s *Service) Enable(ctx context.Context, by auth.Session, id string) error {
	return s.setDisabled(ctx, by, "accounts.enable", id, false)
}

func (s *Service) setDisabled(ctx context.Context, by auth.Session, name, id string, disabled bool) error {
	return s.manage(ctx, by, name, id, func(e audit.Event) error {
		if id == by.Principal.UserID() {
			return fmt.Errorf("nobody disables their own account: %w", permission.ErrForbidden)
		}
		return s.Store.SetDisabled(ctx, id, disabled, e)
	})
}

// SetRoles replaces the roles of another account.
func (s *Service) SetRoles(ctx context.Context, by auth.Session, id string, handles []string) error {
	return s.manage(ctx, by, "roles.assign", id, func(audit.Event) error {
		if id == by.Principal.UserID() {
			return fmt.Errorf("nobody changes their own roles: %w", permission.ErrForbidden)
		}
		account, err := s.Store.Account(ctx, id)
		if err != nil {
			return err
		}
		if _, err := s.rolesFor(ctx, by, account.Agent, handles); err != nil {
			return err
		}
		return s.Permissions.AssignRoles(ctx, by.Principal, id, handles...)
	})
}
