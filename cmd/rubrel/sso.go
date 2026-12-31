package main

import (
	"cmp"
	"strings"

	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/auth/sso"
	"github.com/rubrel/rubrel/core/outbound"
)

// ssoConfig reads the settings of the single sign-on provider; nil without one.
func ssoConfig(getenv func(string) string) (*sso.Config, error) {
	return sso.FromEnv(getenv, cmp.Or(getenv(webauthnOriginEnv), getenv(siteURLEnv)))
}

// newSSO reads the single sign-on provider (ADR 0097); nil without one. The server does not wait for it.
func newSSO(getenv func(string) string, store *authpg.Store, sessions *auth.Sessions) (*sso.Service, error) {
	config, err := ssoConfig(getenv)
	if err != nil || config == nil {
		return nil, err
	}
	policy, err := outbound.PolicyFromEnv(getenv)
	if err != nil {
		return nil, err
	}
	client := outbound.New(outbound.SignIn(policy, strings.HasPrefix(config.Issuer, "http://")))
	return sso.New(config, client, store, sessions), nil
}
