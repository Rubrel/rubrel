// Package ai is the layer between the CMS and the models of an AI provider (F-IA-01, F-IA-05; ADR 0098,
// ADR 0099). It is off until an administrator adds a provider and consents, for that provider, to the
// kinds of data that may be sent to it. Connect is the only way to a provider: it reads the consent each
// time, so that revoking it stops the next call.
//
// Every request goes out through core/outbound. A model is given data and answers with JSON that follows
// a schema; it is given no tool, and nothing it answers is applied without a person.
package ai

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/permission"
)

// Kind is the protocol a provider speaks.
type Kind string

const (
	// Anthropic is the Messages API.
	Anthropic Kind = "anthropic"
	// OpenAI is the Chat Completions API, which OpenAI, Mistral and local servers (Ollama, vLLM) speak.
	OpenAI Kind = "openai"
)

// Kinds lists the protocols with where each goes and what it uses unless told otherwise, in the order
// the admin shows them. The models are a starting point for the form, never a fallback at call time.
var Kinds = []KindInfo{
	{Kind: Anthropic, Name: "Anthropic", BaseURL: "https://api.anthropic.com", Model: "claude-haiku-5-5"},
	{Kind: OpenAI, Name: "OpenAI-compatible", BaseURL: "https://api.openai.com/v1"},
}

// KindInfo describes a protocol.
type KindInfo struct {
	Kind    Kind   `json:"kind"`
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
}

// Class is a kind of data a consent covers. Nothing else is ever sent: accounts, e-mail addresses,
// tokens and the audit log belong to no class.
type Class string

const (
	// Text is the text of entries.
	Text Class = "text"
	// Media is the files of the media library.
	Media Class = "media"
)

// Classes lists the kinds of data one can consent to.
var Classes = []Class{Text, Media}

// Consent is what an administrator agreed to send to a provider.
type Consent struct {
	Classes []Class
	// GivenBy is the user's identifier, and GivenByName their name while the account exists.
	GivenBy, GivenByName string
	GivenAt              time.Time
}

// Covers reports whether every class was agreed to. No consent covers nothing, not even a request
// that would carry no data.
func (c *Consent) Covers(classes ...Class) bool {
	return c != nil && !slices.ContainsFunc(classes, func(class Class) bool { return !slices.Contains(c.Classes, class) })
}

// Provider is a destination an administrator configured.
type Provider struct {
	ID      string
	Name    string
	Kind    Kind
	BaseURL string
	// Model is used by the tasks whose profile names none.
	Model string
	// KeyHint is the end of the stored key, HasKey whether there is one.
	KeyHint string
	HasKey  bool
	// Consent is nil until it is given and once it is revoked.
	Consent   *Consent
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Input is what a person gives to add or change a provider.
type Input struct {
	Name    string
	Kind    Kind
	BaseURL string
	Model   string
}

// Refusals to call a provider. Nothing has left the server when one is returned.
var (
	ErrNoConsent = errors.New("no consent covers sending this data to the AI provider")
	ErrNoKey     = errors.New("the AI provider has no API key")
	// ErrUnavailable is a server that has nothing to seal keys with.
	ErrUnavailable = errors.New("API keys cannot be stored: the server has no RUBREL_SECRET_KEY")
)

const (
	maxName  = 100
	maxURL   = 2048
	maxModel = 200
)

// refusal is an input the person must change: a validation failure to the routes, in its own words.
type refusal struct{ words string }

func (r refusal) Error() string { return r.words }

func (refusal) Unwrap() error { return permission.ErrInvalid }

func invalid(format string, args ...any) error { return refusal{fmt.Sprintf(format, args...)} }

// check cleans and validates an input. It opens no connection.
func (in Input) check(clients Clients) (Input, error) {
	in.Name, in.Model = strings.TrimSpace(in.Name), strings.TrimSpace(in.Model)
	in.BaseURL = strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	switch {
	case in.Name == "" || utf8.RuneCountInString(in.Name) > maxName:
		return in, invalid("the name must have 1 to %d characters", maxName)
	case !slices.ContainsFunc(Kinds, func(k KindInfo) bool { return k.Kind == in.Kind }):
		return in, invalid("%q is not a kind of provider", in.Kind)
	case len(in.Model) > maxModel || strings.ContainsFunc(in.Model, unprintable):
		return in, invalid("the model must be a name of at most %d characters", maxModel)
	case len(in.BaseURL) > maxURL:
		return in, invalid("the address is longer than %d characters", maxURL)
	}
	client, u, err := clients.For(in.BaseURL)
	if err == nil {
		_, err = client.Check(in.BaseURL)
	}
	if err != nil {
		return in, invalid("%v", err)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return in, invalid("the address must have no query and no fragment")
	}
	return in, nil
}

func unprintable(r rune) bool { return r <= ' ' || r > '~' }

// checkClasses validates what a consent names, and puts it in order.
func checkClasses(asked []Class) ([]Class, error) {
	if len(asked) == 0 {
		return nil, invalid("choose at least one kind of data")
	}
	for _, class := range asked {
		if !slices.Contains(Classes, class) {
			return nil, invalid("%q is not a kind of data", class)
		}
	}
	return slices.DeleteFunc(slices.Clone(Classes), func(c Class) bool { return !slices.Contains(asked, c) }), nil
}

// originOf is the scheme, host and port of an address, written one way.
func originOf(u *url.URL) string {
	return strings.TrimSuffix(strings.ToLower(u.Scheme+"://"+u.Host), ":443")
}
