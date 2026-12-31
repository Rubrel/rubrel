package sso

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// The environment variables of the provider: only the operator chooses who vouches for people.
const (
	IssuerEnv     = "RUBREL_OIDC_ISSUER"
	ClientIDEnv   = "RUBREL_OIDC_CLIENT_ID"
	ClientKeyEnv  = "RUBREL_OIDC_CLIENT_SECRET"
	NameEnv       = "RUBREL_OIDC_NAME"
	ScopesEnv     = "RUBREL_OIDC_SCOPES"
	RolesClaimEnv = "RUBREL_OIDC_ROLES_CLAIM"
	RolesEnv      = "RUBREL_OIDC_ROLES"
	CreateEnv     = "RUBREL_OIDC_CREATE_ACCOUNTS"
)

const defaultName = "single sign-on"

// ReturnPath is where the provider sends people back, on the origin of the admin.
const ReturnPath = "/admin/"

// Config is how the site knows its provider.
type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// Name is what the sign-in button calls the provider.
	Name string
	// Origin is the public origin of the admin, from the configuration and never from a request.
	Origin string
	Scopes []string
	// RolesClaim names the claim that Roles reads: its name, or its path with dots.
	RolesClaim string
	// Roles gives a role of the site for a value of the claim.
	Roles []Mapping
	// Create makes an account for a person who has none.
	Create bool
}

// Mapping gives the holders of a value of the claim a role of the site, by its handle.
type Mapping struct{ Value, Role string }

// FromEnv reads the provider, nil without one. origin is the public origin of the admin.
func FromEnv(getenv func(string) string, origin string) (*Config, error) {
	c := &Config{
		Issuer: getenv(IssuerEnv), ClientID: getenv(ClientIDEnv), ClientSecret: getenv(ClientKeyEnv),
		Name: strings.TrimSpace(getenv(NameEnv)), Origin: strings.TrimSuffix(origin, "/"), RolesClaim: getenv(RolesClaimEnv),
	}
	if c.Issuer == "" {
		return nil, nil
	}
	if c.Name == "" {
		c.Name = defaultName
	}
	var err error
	if c.Roles, err = parseRoles(getenv(RolesEnv)); err != nil {
		return nil, err
	}
	if c.Scopes, err = parseScopes(getenv(ScopesEnv)); err != nil {
		return nil, err
	}
	switch v := getenv(CreateEnv); v {
	case "", "false":
	case "true":
		c.Create = true
	default:
		return nil, fmt.Errorf("%s: %q is neither true nor false", CreateEnv, v)
	}
	return c, c.check()
}

func (c *Config) check() error {
	switch {
	case c.ClientID == "":
		return fmt.Errorf("%s is set without %s", IssuerEnv, ClientIDEnv)
	case !safeOrigin(c.Issuer):
		return fmt.Errorf("%s: the issuer is an https address, or http on localhost, with no user or query", IssuerEnv)
	case c.Origin == "" || !safeOrigin(c.Origin):
		return errors.New(IssuerEnv + " is set without the public https address of the admin: set RUBREL_PASSKEY_ORIGIN or RUBREL_SITE_URL")
	case (c.RolesClaim == "") != (len(c.Roles) == 0):
		return fmt.Errorf("%s and %s go together", RolesClaimEnv, RolesEnv)
	case c.Create && len(c.Roles) == 0:
		return fmt.Errorf("%s needs %s: an account with no role could do nothing", CreateEnv, RolesEnv)
	}
	return nil
}

// safeOrigin accepts an address whose requests nobody reads on the way: https, or this machine.
func safeOrigin(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && slices.Contains([]string{"localhost", "127.0.0.1"}, u.Hostname()))
}

// parseRoles reads "value=role; other=role". The last equals sign separates, and commas are free, so that a
// value may be a distinguished name such as cn=editors,ou=groups.
func parseRoles(s string) ([]Mapping, error) {
	var out []Mapping
	for part := range strings.SplitSeq(s, ";") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		at := strings.LastIndex(part, "=")
		m := Mapping{}
		if at > 0 {
			m = Mapping{Value: strings.TrimSpace(part[:at]), Role: strings.TrimSpace(part[at+1:])}
		}
		if m.Value == "" || m.Role == "" {
			return nil, fmt.Errorf("%s: %q is not value=role", RolesEnv, part)
		}
		out = append(out, m)
	}
	return out, nil
}

func parseScopes(s string) ([]string, error) {
	scopes := strings.Fields(s)
	if len(scopes) == 0 {
		return []string{"openid", "email", "profile"}, nil
	}
	if slices.Contains(scopes, "offline_access") {
		return nil, fmt.Errorf("%s: offline_access asks for a token that outlives the sign-in, which nothing here uses", ScopesEnv)
	}
	if !slices.Contains(scopes, "openid") {
		scopes = append([]string{"openid"}, scopes...)
	}
	return scopes, nil
}

// roles splits the roles the provider decides into all of them and those these claims give.
func (c *Config) roles(claims map[string]any) (managed, given []string) {
	values := valuesOf(claims, c.RolesClaim)
	for _, m := range c.Roles {
		managed = append(managed, m.Role)
		if slices.Contains(values, m.Value) {
			given = append(given, m.Role)
		}
	}
	return managed, given
}

// valuesOf reads a claim that holds a text or a list of them. A claim with exactly this name comes first (some
// are URLs), then the path its dots make, such as realm_access.roles.
func valuesOf(claims map[string]any, name string) []string {
	v, ok := claims[name]
	if !ok {
		first, rest, nested := strings.Cut(name, ".")
		inner, isObject := claims[first].(map[string]any)
		if !nested || !isObject {
			return nil
		}
		return valuesOf(inner, rest)
	}
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, one := range v {
			if s, ok := one.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
