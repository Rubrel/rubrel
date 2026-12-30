package sso

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/outbound"
)

const (
	// The provider's description is read again after a day, and after a failure not before a few seconds:
	// whoever presses the button should not send requests at will.
	descriptionLifetime = 24 * time.Hour
	failureLifetime     = 10 * time.Second
	maxSubject          = 255
)

// errUnreachable reports a provider that does not answer as OpenID Connect says. The cause is for the log.
var errUnreachable = errors.New("the single sign-on provider does not answer")

// provider talks to the OpenID Connect provider, through the guard of core/outbound alone.
type provider struct {
	config *Config
	client *outbound.Client
	now    func() time.Time

	mu    sync.Mutex
	known *described
	until time.Time
	err   error
}

// described is a provider once it has described itself.
type described struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// person is who the provider says has signed in.
type person struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	// ProvenAt is when they gave the provider their credentials, zero when it does not say.
	ProvenAt time.Time
	claims   map[string]any
}

// guarded hands the client of core/outbound to the libraries, which look for theirs in the context.
func (p *provider) guarded(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, p.client.HTTPClient())
}

// describe asks the provider for its addresses and keys, or remembers them. Not when the server starts: a
// provider that is down only closes its own way in.
func (p *provider) describe(ctx context.Context) (*described, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now().Before(p.until) {
		return p.known, p.err
	}
	// Not cancelled with the request that happens to ask: others wait for the answer.
	known, err := p.discover(p.guarded(context.WithoutCancel(ctx)))
	if err != nil {
		p.until = p.now().Add(failureLifetime)
		if p.known == nil { // else what it said before serves meanwhile
			p.err = fmt.Errorf("%w: %w", errUnreachable, err)
		}
		return p.known, p.err
	}
	p.known, p.err, p.until = known, nil, p.now().Add(descriptionLifetime)
	return known, nil
}

func (p *provider) discover(ctx context.Context) (*described, error) {
	found, err := oidc.NewProvider(ctx, p.config.Issuer)
	if err != nil {
		return nil, err
	}
	var more struct {
		Methods []string `json:"token_endpoint_auth_methods_supported"`
	}
	if err := found.Claims(&more); err != nil {
		return nil, err
	}
	endpoint := found.Endpoint()
	// People are sent there: a javascript: address, or one without TLS, is not followed.
	if !safeAddress(endpoint.AuthURL) {
		return nil, errors.New("its authorization address is not https")
	}
	// Said, so that the library does not try one after the other: the code works once.
	endpoint.AuthStyle = oauth2.AuthStyleInHeader
	if len(more.Methods) > 0 && !slices.Contains(more.Methods, "client_secret_basic") {
		endpoint.AuthStyle = oauth2.AuthStyleInParams
	}
	return &described{
		oauth: oauth2.Config{
			ClientID: p.config.ClientID, ClientSecret: p.config.ClientSecret, Endpoint: endpoint,
			RedirectURL: p.config.Origin + ReturnPath, Scopes: p.config.Scopes,
		},
		verifier: found.Verifier(&oidc.Config{ClientID: p.config.ClientID, Now: p.now}),
	}, nil
}

// safeAddress is safeOrigin for an address that may have a query.
func safeAddress(address string) bool {
	address, _, _ = strings.Cut(address, "?")
	return safeOrigin(address)
}

// address is where to send someone to sign in: with a proof key (PKCE), and asking for their credentials
// again if they gave them longer ago than a sensitive action accepts.
func (d *described) address(state, nonce, verifier string) string {
	return d.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("max_age", fmt.Sprint(int(auth.ReauthWindow.Seconds()))))
}

// redeem exchanges a code for an identity token and verifies it. The access token that comes along is
// forgotten: nothing here calls the provider in the name of the person.
func (p *provider) redeem(ctx context.Context, code, nonce, verifier string) (person, error) {
	d, err := p.describe(ctx)
	if err != nil {
		return person{}, err
	}
	ctx = p.guarded(ctx)
	tokens, err := d.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return person{}, exchangeError(err)
	}
	raw, _ := tokens.Extra("id_token").(string)
	// The signature, the issuer, the audience and the dates.
	token, err := d.verifier.Verify(ctx, raw)
	if err != nil {
		return person{}, err
	}
	if subtle.ConstantTimeCompare([]byte(token.Nonce), []byte(nonce)) != 1 {
		return person{}, errors.New("the token answers another request")
	}
	return p.personOf(token)
}

func (p *provider) personOf(token *oidc.IDToken) (person, error) {
	out := person{Subject: token.Subject}
	if err := token.Claims(&out.claims); err != nil {
		return person{}, err
	}
	// A token for several clients says which one asked for it.
	azp, named := out.claims["azp"]
	if (named || len(token.Audience) > 1) && azp != p.config.ClientID {
		return person{}, errors.New("the token was made for another client")
	}
	if out.Subject == "" || len(out.Subject) > maxSubject {
		return person{}, errors.New("the token names nobody")
	}
	out.Email, _ = out.claims["email"].(string)
	out.Name, _ = out.claims["name"].(string)
	out.EmailVerified = out.claims["email_verified"] == true || out.claims["email_verified"] == "true"
	if at, ok := out.claims["auth_time"].(float64); ok && at > 0 {
		out.ProvenAt = time.Unix(int64(at), 0)
	}
	if out.ProvenAt.After(p.now()) { // its clock is ahead
		out.ProvenAt = p.now()
	}
	return out, nil
}

// exchangeError keeps what the log needs of a refused exchange. The library's own message holds the whole
// answer of the provider, which may hold more.
func exchangeError(err error) error {
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) {
		return fmt.Errorf("the code was refused: %q", refused.ErrorCode)
	}
	return fmt.Errorf("%w: %w", errUnreachable, err)
}
