package sso

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func fromEnv(set map[string]string, origin string) (*Config, error) {
	return FromEnv(func(name string) string { return set[name] }, origin)
}

func with(more map[string]string) map[string]string {
	set := map[string]string{IssuerEnv: "https://id.example.test/realm", ClientIDEnv: "rubrel"}
	for name, value := range more {
		set[name] = value
	}
	return set
}

// ADR 0097: no provider unless the operator names one, and a setting that cannot work is refused at the start.
func TestFromEnv(t *testing.T) {
	const origin = "https://cms.example.test"
	if c, err := fromEnv(map[string]string{ClientIDEnv: "rubrel"}, origin); c != nil || err != nil {
		t.Fatalf("without an issuer = %+v, %v", c, err)
	}
	c, err := fromEnv(with(nil), origin+"/")
	if err != nil || c.Name != defaultName || c.Create || c.Origin != origin || !slices.Equal(c.Scopes, []string{"openid", "email", "profile"}) {
		t.Fatalf("FromEnv() = %+v, %v", c, err)
	}
	c, err = fromEnv(with(map[string]string{
		NameEnv: " Acme ", ScopesEnv: "email groups", CreateEnv: "true", RolesClaimEnv: "groups",
		RolesEnv: "cn=editors,ou=groups=editor; admins = technical_admin;",
	}), origin)
	want := []Mapping{{"cn=editors,ou=groups", "editor"}, {"admins", "technical_admin"}}
	if err != nil || c.Name != "Acme" || !c.Create || !slices.Equal(c.Scopes, []string{"openid", "email", "groups"}) || !reflect.DeepEqual(c.Roles, want) {
		t.Fatalf("FromEnv() = %+v, %v", c, err)
	}
	for name, bad := range map[string]map[string]string{
		"no client":             {ClientIDEnv: ""},
		"an issuer in clear":    {IssuerEnv: "http://id.example.test"},
		"an issuer with a user": {IssuerEnv: "https://user@id.example.test"},
		"no address":            {IssuerEnv: "https://"},
		"not an address":        {IssuerEnv: "https://id example%"},
		"a lasting token":       {ScopesEnv: "openid offline_access"},
		"a claim alone":         {RolesClaimEnv: "groups"},
		"roles alone":           {RolesEnv: "a=editor"},
		"a role of nobody":      {RolesClaimEnv: "groups", RolesEnv: "=editor"},
		"no role":               {RolesClaimEnv: "groups", RolesEnv: "editors"},
		"accounts of no role":   {CreateEnv: "true"},
		"neither yes nor no":    {CreateEnv: "maybe"},
	} {
		if c, err := fromEnv(with(bad), origin); err == nil || !strings.Contains(err.Error(), "RUBREL_OIDC_") {
			t.Errorf("%s = %+v, %v", name, c, err)
		}
	}
	for _, origin := range []string{"", "http://cms.example.test"} {
		if _, err := fromEnv(with(nil), origin); err == nil {
			t.Errorf("the origin %q was taken", origin)
		}
	}
	if _, err := fromEnv(with(map[string]string{IssuerEnv: "http://localhost:8080"}), "http://localhost:8094"); err != nil {
		t.Errorf("a provider on this machine = %v", err)
	}
}

func TestRolesOfClaims(t *testing.T) {
	c := Config{Roles: []Mapping{{"a", "editor"}, {"b", "author"}}}
	for name, tc := range map[string]struct {
		claim  string
		claims map[string]any
		want   []string
	}{
		"a list":              {"groups", map[string]any{"groups": []any{"b", 7, "c"}}, []string{"author"}},
		"one":                 {"groups", map[string]any{"groups": "a"}, []string{"editor"}},
		"a path":              {"realm_access.roles", map[string]any{"realm_access": map[string]any{"roles": []any{"a", "b"}}}, []string{"editor", "author"}},
		"a name with dots":    {"https://x.test/roles", map[string]any{"https://x.test/roles": []any{"a"}}, []string{"editor"}},
		"absent":              {"groups", map[string]any{}, nil},
		"absent inside":       {"realm_access.roles", map[string]any{"realm_access": "a"}, nil},
		"neither":             {"groups", map[string]any{"groups": map[string]any{"a": true}}, nil},
		"case is not ignored": {"groups", map[string]any{"groups": "A"}, nil},
	} {
		c.RolesClaim = tc.claim
		managed, given := c.roles(tc.claims)
		if !slices.Equal(given, tc.want) || len(managed) != 2 {
			t.Errorf("%s = %v among %v, want %v", name, given, managed, tc.want)
		}
	}
}

// Any configuration and any claims are read without a crash, and never give a role that is not configured.
func FuzzRoles(f *testing.F) {
	f.Add("writers=editor; cn=a,ou=b=site_admin", "groups", `{"groups": ["writers", 1, null]}`)
	f.Add("a=editor", "realm_access.roles", `{"realm_access": {"roles": "a"}}`)
	f.Add("=;==", "..", `{"": {"": {"": []}}}`)
	f.Fuzz(func(t *testing.T, roles, claim, token string) {
		mappings, err := parseRoles(roles)
		if err != nil {
			return
		}
		for _, m := range mappings {
			if m.Value == "" || m.Role == "" || strings.Contains(m.Role, "=") {
				t.Fatalf("parseRoles(%q) = %+v", roles, mappings)
			}
		}
		var claims map[string]any
		if json.Unmarshal([]byte(token), &claims) != nil {
			return
		}
		c := Config{RolesClaim: claim, Roles: mappings}
		managed, given := c.roles(claims)
		for _, role := range given {
			if !slices.Contains(managed, role) {
				t.Fatalf("%q given out of %q", role, managed)
			}
		}
	})
}
