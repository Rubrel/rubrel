package accountshttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/problem"
)

// optional writes a date that may be unset as null.
func optional(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// each shows every item of a list.
func each[T, V any](all []T, view func(T) V) []V {
	views := make([]V, len(all))
	for i, one := range all {
		views[i] = view(one)
	}
	return views
}

// listing serves everything of one kind, under its name.
func listing[T, V any](name string, all func(context.Context, auth.Session) ([]T, error), view func(T) V) SignedIn {
	return func(r *http.Request, by auth.Session) (any, error) {
		found, err := all(r.Context(), by)
		if err != nil {
			return nil, err
		}
		return map[string]any{name: each(found, view)}, nil
	}
}

// target is the account a route names; "me" is the caller's.
func target(r *http.Request, by auth.Session) string {
	if id := r.PathValue("id"); id != "me" {
		return id
	}
	return by.Principal.UserID()
}

type accountView struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	Agent        bool       `json:"agent"`
	DisabledAt   *time.Time `json:"disabled_at"`
	CreatedAt    time.Time  `json:"created_at"`
	Roles        []string   `json:"roles"`
	SignedUp     bool       `json:"signed_up"`
	InvitedUntil *time.Time `json:"invited_until"`
}

func viewAccount(a accounts.Account) accountView {
	return accountView{ID: a.ID, Email: a.Email, Name: a.Name, Agent: a.Agent, DisabledAt: optional(a.DisabledAt),
		CreatedAt: a.CreatedAt, Roles: append([]string{}, a.Roles...), SignedUp: a.SignedUp,
		InvitedUntil: optional(a.InvitedUntil)}
}

func (h *handler) me(r *http.Request, by auth.Session) (any, error) {
	a, err := h.accounts.Get(r.Context(), by, by.Principal.UserID())
	if err != nil {
		return nil, err
	}
	return map[string]any{"account": viewAccount(a), "session_id": by.ID, "full_access": by.Principal.FullAccess()}, nil
}

func (h *handler) reauth(r *http.Request, by auth.Session) (any, error) {
	var body struct {
		Token string `json:"token"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	err := h.sessions.Reauthenticate(r.Context(), by, body.Token, auth.RemoteAddr(r))
	// Not a 401, which would say that the session ended.
	if errors.Is(err, auth.ErrInvalidToken) {
		return nil, problem.New(problem.Forbidden, "This token does not confirm your identity: use one of your own, without restrictions, or a code of your authenticator app if you have one.")
	}
	return nil, err
}

func (h *handler) getAccount(r *http.Request, by auth.Session) (any, error) {
	a, err := h.accounts.Get(r.Context(), by, target(r, by))
	if err != nil {
		return nil, err
	}
	return viewAccount(a), nil
}

type codeView struct {
	ID        string    `json:"id"`
	Code      string    `json:"code,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

func invitation(id string, code auth.Secret) codeView {
	v := codeView{ID: id, ExpiresAt: time.Now().Add(auth.InvitationLifetime)}
	if code != (auth.Secret{}) {
		v.Code = code.Reveal()
	}
	return v
}

func (h *handler) addAccount(r *http.Request, by auth.Session) (any, error) {
	var body struct {
		Email string   `json:"email"`
		Name  string   `json:"name"`
		Agent bool     `json:"agent"`
		Roles []string `json:"roles"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	id, code, err := h.accounts.Add(r.Context(), by, accounts.NewAccount{Email: body.Email, Name: body.Name, Agent: body.Agent, Roles: body.Roles})
	if err != nil {
		return nil, err
	}
	return invitation(id, code), nil
}

func (h *handler) code(r *http.Request, by auth.Session) (any, error) {
	id := target(r, by)
	code, err := h.accounts.Code(r.Context(), by, id)
	if err != nil {
		return nil, err
	}
	return invitation(id, code), nil
}

func (h *handler) rename(r *http.Request, by auth.Session) (any, error) {
	var body struct {
		Name string `json:"name"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	return nil, h.accounts.Rename(r.Context(), by, target(r, by), body.Name)
}

func (h *handler) setRoles(r *http.Request, by auth.Session) (any, error) {
	var body struct {
		Roles []string `json:"roles"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	return nil, h.accounts.SetRoles(r.Context(), by, target(r, by), body.Roles)
}

func (h *handler) disable(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.Disable(r.Context(), by, target(r, by))
}

func (h *handler) enable(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.Enable(r.Context(), by, target(r, by))
}

// export answers what the site knows of a person, as a file to hand over.
func (h *handler) export(r *http.Request, by auth.Session) (any, error) {
	data, err := h.accounts.Export(r.Context(), by, target(r, by))
	return json.RawMessage(data), err
}

type erasureView struct {
	Pseudonym string           `json:"pseudonym,omitempty"`
	Changed   map[string]int64 `json:"changed"`
}

func (h *handler) previewErasure(r *http.Request, by auth.Session) (any, error) {
	e, err := h.accounts.PreviewErasure(r.Context(), by, target(r, by))
	return erasureView(e), err
}

func (h *handler) erase(r *http.Request, by auth.Session) (any, error) {
	var body struct {
		Confirm string `json:"confirm"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	e, err := h.accounts.Erase(r.Context(), by, target(r, by), body.Confirm)
	return erasureView(e), err
}

type tokenView struct {
	ID         string            `json:"id"`
	Kind       auth.Kind         `json:"kind"`
	OwnerID    string            `json:"owner_id"`
	Name       string            `json:"name"`
	Prefix     string            `json:"prefix"`
	Limits     auth.Restrictions `json:"restrictions"`
	ExpiresAt  *time.Time        `json:"expires_at"`
	RevokedAt  *time.Time        `json:"revoked_at"`
	LastUsedAt *time.Time        `json:"last_used_at"`
	CreatedAt  time.Time         `json:"created_at"`
}

func viewToken(t auth.Token) tokenView {
	return tokenView{ID: t.ID, Kind: t.Kind, OwnerID: t.OwnerID, Name: t.Name, Prefix: t.DisplayPrefix, Limits: t.Restrictions,
		ExpiresAt: optional(t.ExpiresAt), RevokedAt: optional(t.RevokedAt), LastUsedAt: optional(t.LastUsedAt), CreatedAt: t.CreatedAt}
}

func (h *handler) tokens(r *http.Request, by auth.Session) (any, error) {
	all, err := h.accounts.Tokens(r.Context(), by, target(r, by))
	if err != nil {
		return nil, err
	}
	return map[string]any{"tokens": each(all, viewToken)}, nil
}

func (h *handler) createToken(r *http.Request, by auth.Session) (any, error) {
	var body struct {
		Kind        auth.Kind           `json:"kind"`
		Name        string              `json:"name"`
		OwnerID     string              `json:"owner_id"`
		ExpiresAt   time.Time           `json:"expires_at"`
		Collections []string            `json:"collections"`
		Actions     []capability.Action `json:"actions"`
		Networks    []netip.Prefix      `json:"networks"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	t, secret, err := h.accounts.CreateToken(r.Context(), by, auth.NewToken{Kind: body.Kind, Name: body.Name, OwnerID: body.OwnerID,
		ExpiresAt:    body.ExpiresAt,
		Restrictions: auth.Restrictions{Collections: body.Collections, Actions: body.Actions, Networks: body.Networks}})
	if err != nil {
		return nil, err
	}
	return map[string]any{"token": viewToken(t), "secret": secret.Reveal()}, nil
}

func (h *handler) revokeToken(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.RevokeToken(r.Context(), by, r.PathValue("id"))
}

type sessionView struct {
	ID         string    `json:"id"`
	Current    bool      `json:"current"`
	Method     string    `json:"method"`
	UserAgent  string    `json:"user_agent"`
	Address    string    `json:"address"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

func address(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	return a.String()
}

func (h *handler) openSessions(r *http.Request, by auth.Session) (any, error) {
	all, err := h.accounts.OpenSessions(r.Context(), by, target(r, by))
	if err != nil {
		return nil, err
	}
	views := make([]sessionView, len(all))
	for i, s := range all {
		views[i] = sessionView{ID: s.ID, Current: s.ID == by.ID, Method: s.Method, UserAgent: s.UserAgent,
			Address: address(s.Address), CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt}
	}
	return map[string]any{"sessions": views}, nil
}

func (h *handler) endSession(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.EndSession(r.Context(), by, target(r, by), r.PathValue("session"))
}

func (h *handler) endSessions(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.EndSessions(r.Context(), by, target(r, by))
}

type passkeyView struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (h *handler) passkeys(r *http.Request, by auth.Session) (any, error) {
	all, err := h.accounts.Passkeys(r.Context(), by, target(r, by))
	if err != nil {
		return nil, err
	}
	return map[string]any{"passkeys": each(all, func(p accounts.Passkey) passkeyView {
		return passkeyView{ID: p.ID, Name: p.Name, CreatedAt: p.CreatedAt, LastUsedAt: optional(p.LastUsedAt)}
	})}, nil
}

func (h *handler) removePasskey(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.RemovePasskey(r.Context(), by, target(r, by), r.PathValue("passkey"))
}

type secondFactorView struct {
	// Since is when the authenticator app was added, null without one.
	Since         *time.Time `json:"since"`
	RecoveryCodes int        `json:"recovery_codes"`
	Required      bool       `json:"required"`
}

func (h *handler) secondFactor(r *http.Request, by auth.Session) (any, error) {
	f, err := h.accounts.SecondFactor(r.Context(), by, target(r, by))
	if err != nil {
		return nil, err
	}
	return secondFactorView{Since: optional(f.Since), RecoveryCodes: f.RecoveryCodes, Required: f.Required}, nil
}

func (h *handler) removeSecondFactor(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.RemoveSecondFactor(r.Context(), by, target(r, by))
}

func (h *handler) requireSecondFactor(r *http.Request, by auth.Session) (any, error) {
	var body struct {
		// Required is null to follow the rule.
		Required *bool `json:"required"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	return nil, h.accounts.RequireSecondFactor(r.Context(), by, r.PathValue("handle"), body.Required)
}

type identityView struct {
	ID         string     `json:"id"`
	Issuer     string     `json:"issuer"`
	Email      string     `json:"email"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

func (h *handler) identities(r *http.Request, by auth.Session) (any, error) {
	all, err := h.accounts.Identities(r.Context(), by, target(r, by))
	if err != nil {
		return nil, err
	}
	return map[string]any{"identities": each(all, func(i accounts.Identity) identityView {
		return identityView{ID: i.ID, Issuer: i.Issuer, Email: i.Email, CreatedAt: i.CreatedAt, LastUsedAt: optional(i.LastUsedAt)}
	})}, nil
}

func (h *handler) removeIdentity(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.RemoveIdentity(r.Context(), by, target(r, by), r.PathValue("identity"))
}

func (h *handler) password(r *http.Request, by auth.Session) (any, error) {
	since, err := h.accounts.Password(r.Context(), by, target(r, by))
	if err != nil {
		return nil, err
	}
	return map[string]any{"since": optional(since)}, nil
}

func (h *handler) removePassword(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.RemovePassword(r.Context(), by, target(r, by))
}

func (h *handler) turnPasswords(r *http.Request, by auth.Session) (any, error) {
	var body struct {
		Passwords *bool `json:"passwords"`
	}
	if err := Read(r, &body); err != nil {
		return nil, err
	}
	if body.Passwords == nil {
		return nil, problem.New(problem.ValidationFailed, `Send {"passwords": true} or {"passwords": false}.`)
	}
	return nil, h.accounts.TurnPasswords(r.Context(), by, *body.Passwords)
}

type grantView struct {
	Permission string           `json:"permission"`
	Scope      permission.Scope `json:"scope"`
}

type fieldRuleView struct {
	Collection string                 `json:"collection"`
	Field      string                 `json:"field"`
	Access     permission.FieldAccess `json:"access"`
}

type roleBody struct {
	Handle     string          `json:"handle"`
	Name       string          `json:"name"`
	ForAgents  bool            `json:"for_agents"`
	Version    int             `json:"version"`
	Grants     []grantView     `json:"grants"`
	FieldRules []fieldRuleView `json:"field_rules"`
}

type roleView struct {
	roleBody
	Unrestricted bool `json:"unrestricted"`
	Default      bool `json:"default"`
	Accounts     int  `json:"accounts"`
	// SecondFactor is the choice made for the role, null when it follows the rule.
	SecondFactor      *bool `json:"second_factor"`
	NeedsSecondFactor bool  `json:"needs_second_factor"`
}

func viewRole(r accounts.RoleSummary) roleView {
	v := roleView{Unrestricted: r.Unrestricted, Default: accounts.IsDefaultRole(r.Handle), Accounts: r.Accounts,
		SecondFactor: r.SecondFactor, NeedsSecondFactor: r.NeedsSecondFactor,
		roleBody: roleBody{Handle: r.Handle, Name: r.Name, ForAgents: r.ForAgents, Version: r.Version,
			Grants: []grantView{}, FieldRules: []fieldRuleView{}}}
	for _, g := range r.Grants {
		v.Grants = append(v.Grants, grantView{Permission: g.Permission.String(), Scope: g.Scope})
	}
	for _, f := range r.FieldRules {
		v.FieldRules = append(v.FieldRules, fieldRuleView(f))
	}
	return v
}

// role reads a role from the request; the service validates it.
func role(r *http.Request) (permission.Role, error) {
	var body roleBody
	if err := Read(r, &body); err != nil {
		return permission.Role{}, err
	}
	out := permission.Role{Handle: body.Handle, Name: body.Name, ForAgents: body.ForAgents, Version: body.Version}
	for _, g := range body.Grants {
		p, err := capability.ParsePermission(g.Permission)
		if err != nil {
			return permission.Role{}, problem.New(problem.ValidationFailed, err.Error())
		}
		out.Grants = append(out.Grants, permission.Grant{Permission: p, Scope: g.Scope})
	}
	for _, f := range body.FieldRules {
		out.FieldRules = append(out.FieldRules, permission.FieldRule(f))
	}
	return out, nil
}

func (h *handler) createRole(r *http.Request, by auth.Session) (any, error) {
	in, err := role(r)
	if err != nil {
		return nil, err
	}
	out, err := h.accounts.CreateRole(r.Context(), by, in)
	if err != nil {
		return nil, err
	}
	return viewRole(accounts.RoleSummary{Role: out}), nil
}

func (h *handler) updateRole(r *http.Request, by auth.Session) (any, error) {
	in, err := role(r)
	if err != nil {
		return nil, err
	}
	in.Handle = r.PathValue("handle")
	out, err := h.accounts.UpdateRole(r.Context(), by, in)
	if err != nil {
		return nil, err
	}
	return viewRole(accounts.RoleSummary{Role: out}), nil
}

func (h *handler) deleteRole(r *http.Request, by auth.Session) (any, error) {
	return nil, h.accounts.DeleteRole(r.Context(), by, r.PathValue("handle"))
}

type lineView struct {
	ID         int64           `json:"id"`
	At         time.Time       `json:"at"`
	ActorKind  string          `json:"actor_kind"`
	ActorID    string          `json:"actor_id"`
	ActorName  string          `json:"actor_name"`
	Action     string          `json:"action"`
	Target     string          `json:"target"`
	TargetName string          `json:"target_name"`
	RequestID  string          `json:"request_id"`
	Address    string          `json:"address"`
	Detail     json.RawMessage `json:"detail"`
}

// filter reads the query of the viewer: dates are RFC 3339.
func filter(r *http.Request) (accounts.Filter, error) {
	q := r.URL.Query()
	f := accounts.Filter{Actor: q.Get("actor"), Action: q.Get("action"), Target: q.Get("target"),
		Category: accounts.Category(q.Get("category")), Refused: q.Get("refused") == "true"}
	var err error
	bad := func(name string) (accounts.Filter, error) {
		return accounts.Filter{}, problem.New(problem.InvalidQuery, "The parameter "+name+" is invalid.")
	}
	if since := q.Get("since"); since != "" {
		if f.Since, err = time.Parse(time.RFC3339, since); err != nil {
			return bad("since")
		}
	}
	if until := q.Get("until"); until != "" {
		if f.Until, err = time.Parse(time.RFC3339, until); err != nil {
			return bad("until")
		}
	}
	if before := q.Get("before"); before != "" {
		if f.Before, err = strconv.ParseInt(before, 10, 64); err != nil || f.Before < 0 {
			return bad("before")
		}
	}
	return f, nil
}

func (h *handler) auditLog(r *http.Request, by auth.Session) (any, error) {
	f, err := filter(r)
	if err != nil {
		return nil, err
	}
	lines, next, err := h.accounts.AuditLog(r.Context(), by, f)
	if err != nil {
		return nil, err
	}
	views := make([]lineView, len(lines))
	for i, l := range lines {
		views[i] = lineView{ID: l.ID, At: l.At, ActorKind: string(l.ActorKind), ActorID: l.ActorID, ActorName: l.ActorName,
			Action: l.Action, Target: l.Target, TargetName: l.TargetName, RequestID: l.RequestID, Address: address(l.Address),
			Detail: l.Detail}
	}
	return map[string]any{"lines": views, "next": next}, nil
}
