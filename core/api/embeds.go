package api

import (
	"context"
	"errors"
	"slices"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/embeds"
	"github.com/rubrel/rubrel/core/problem"
)

// Videos hosted elsewhere (F-EDIT-01, ADR 0102): the providers an administrator turned on, and what an
// editor is told of an address.

// WithEmbeds turns on the routes of embeds. Without it they answer 404.
func WithEmbeds(service *embeds.Service) HandlerOption {
	return func(h *Handlers) { h.embeds = service }
}

func (h *Handlers) embedsAccess(ctx context.Context, p capability.Permission) error {
	if h.embeds == nil {
		return Problem(ctx, problem.New(problem.NotFound, ""))
	}
	return h.authorize(ctx, p)
}

// EmbedProvider is a site whose videos pages can show.
type EmbedProvider struct {
	Name    string `json:"name" doc:"What the settings take, such as youtube."`
	Title   string `json:"title"`
	Origin  string `json:"origin" doc:"The origin its player loads from once a visitor asked for a video, the only one pages may then frame."`
	Enabled bool   `json:"enabled"`
}

// EmbedSettingsOutput lists the providers.
type EmbedSettingsOutput struct {
	Body struct {
		Providers []EmbedProvider `json:"providers"`
	}
}

func (h *Handlers) embedSettings(ctx context.Context) (*EmbedSettingsOutput, error) {
	enabled, err := h.embeds.Enabled(ctx)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &EmbedSettingsOutput{}
	for _, p := range embeds.Providers {
		out.Body.Providers = append(out.Body.Providers, EmbedProvider{Name: p.Name, Title: p.Title, Origin: p.Origin, Enabled: slices.Contains(enabled, p.Name)})
	}
	return out, nil
}

// GetEmbedSettingsInput has no parameter.
type GetEmbedSettingsInput struct{}

// GetEmbedSettings lists the providers Rubrel knows and whether each is turned on.
func (h *Handlers) GetEmbedSettings(ctx context.Context, _ *GetEmbedSettingsInput) (*EmbedSettingsOutput, error) {
	if err := h.embedsAccess(ctx, readSettings); err != nil {
		return nil, err
	}
	return h.embedSettings(ctx)
}

// PutEmbedSettingsInput replaces the providers turned on.
type PutEmbedSettingsInput struct {
	Body struct {
		Providers []string `json:"providers" maxItems:"20" doc:"Names of the providers to turn on. The others are off: their videos are links."`
	}
}

// PutEmbedSettings replaces the providers turned on.
func (h *Handlers) PutEmbedSettings(ctx context.Context, in *PutEmbedSettingsInput) (*EmbedSettingsOutput, error) {
	if err := h.embedsAccess(ctx, manageSettings); err != nil {
		return nil, err
	}
	err := h.embeds.Enable(ctx, in.Body.Providers)
	if errors.Is(err, embeds.ErrUnknownProvider) {
		return nil, Problem(ctx, problem.New(problem.ValidationFailed, err.Error()).With(problem.InvalidField{Pointer: "/providers", Code: "enum", Detail: err.Error()}))
	}
	if err != nil {
		return nil, Problem(ctx, err)
	}
	return h.embedSettings(ctx)
}

// DescribeEmbedInput is the address an editor typed.
type DescribeEmbedInput struct {
	URL string `query:"url" maxLength:"2048" doc:"The address of a video's page."`
}

// DescribeEmbedOutput is what a page would show of it.
type DescribeEmbedOutput struct {
	Body struct {
		Provider string `json:"provider" doc:"The name people know the provider by."`
		Page     string `json:"page" doc:"The address of the video's page."`
		Enabled  bool   `json:"enabled" doc:"Whether visitors get a player. A provider that is turned off gives a link."`
		Title    string `json:"title,omitempty" doc:"The video's title, when its provider is turned on and gives it."`
	}
}

// DescribeEmbed says which provider has an address and what the video is called. The server asks the
// provider, at an address fixed in the code; it takes the permission to add files, as writing does.
func (h *Handlers) DescribeEmbed(ctx context.Context, in *DescribeEmbedInput) (*DescribeEmbedOutput, error) {
	if err := h.embedsAccess(ctx, assetPermission(capability.Create)); err != nil {
		return nil, err
	}
	d, err := h.embeds.Describe(ctx, in.URL)
	if errors.Is(err, embeds.ErrUnknownAddress) {
		return nil, Problem(ctx, problem.New(problem.ValidationFailed, "No provider has a video at this address."))
	}
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &DescribeEmbedOutput{}
	out.Body.Provider, out.Body.Page, out.Body.Enabled, out.Body.Title = d.Provider.Title, d.Page, d.Enabled, d.Title
	return out, nil
}
