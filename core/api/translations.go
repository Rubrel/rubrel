package api

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/problem"
)

// The languages of a site and the translations of an entry (F-I18N-01, ADR 0091).

// LocalesOutput is the languages of the site.
type LocalesOutput struct {
	Body content.Locales
}

// GetLocalesInput has no parameter.
type GetLocalesInput struct{}

// GetLocales returns the languages of the site to anyone signed in: whoever writes needs them.
func (h *Handlers) GetLocales(ctx context.Context, _ *GetLocalesInput) (*LocalesOutput, error) {
	refused := h.authorize(ctx, readSettings)
	if _, known := auth.PrincipalFrom(ctx); refused != nil && !known {
		return nil, refused
	}
	return localesOutput(ctx)(h.content.Locales(ctx))
}

// PutLocalesInput replaces the languages of the site. Their JSON Schema,
// core/content/locales.schema.json, is what validates them.
type PutLocalesInput struct {
	Body map[string]any
}

// PutLocales replaces the languages of the site.
func (h *Handlers) PutLocales(ctx context.Context, in *PutLocalesInput) (*LocalesOutput, error) {
	if err := h.authorize(ctx, manageSettings); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(in.Body)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	saved, err := h.content.SaveLocales(ctx, raw)
	if errors.Is(err, content.ErrConflict) {
		return nil, Problem(ctx, problem.New(problem.Conflict, err.Error()))
	}
	return localesOutput(ctx)(saved, err)
}

func localesOutput(ctx context.Context) func(content.Locales, error) (*LocalesOutput, error) {
	return func(l content.Locales, err error) (*LocalesOutput, error) {
		if err != nil {
			return nil, Problem(ctx, err)
		}
		return &LocalesOutput{Body: l}, nil
	}
}

// Translation is an entry in one language.
type Translation struct {
	ID        string    `json:"id"`
	Locale    string    `json:"locale"`
	Slug      string    `json:"slug"`
	Title     string    `json:"title,omitempty"`
	Status    string    `json:"status"`
	Online    bool      `json:"online" doc:"A version of it is published."`
	Outdated  bool      `json:"outdated,omitempty" doc:"The entry it was made from got new text after it."`
	UpdatedAt time.Time `json:"updated_at"`
}

// TranslationsOutput lists an entry and its translations.
type TranslationsOutput struct {
	Body struct {
		Translations []Translation `json:"translations"`
	}
}

// ListTranslations lists an entry and its translations, as the caller may read them.
func (h *Handlers) ListTranslations(ctx context.Context, in *EntryPath) (*TranslationsOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Read)); err != nil {
		return nil, err
	}
	found, err := h.content.Translations(ctx, in.Collection, in.ID)
	if err != nil {
		return nil, Problem(ctx, err)
	}
	out := &TranslationsOutput{}
	out.Body.Translations = make([]Translation, 0, len(found))
	for _, e := range found {
		var fields struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal(e.Data, &fields) // a title that is not a string is not shown
		out.Body.Translations = append(out.Body.Translations, Translation{
			ID: e.ID, Locale: e.Locale, Slug: e.Slug, Title: fields.Title, Status: e.Status,
			Online: e.Publication.PublishedRevision > 0, Outdated: e.Outdated, UpdatedAt: e.UpdatedAt,
		})
	}
	return out, nil
}

// CreateTranslationInput names the language of the translation to make.
type CreateTranslationInput struct {
	EntryPath
	Body struct {
		Locale string `json:"locale" maxLength:"35" doc:"One of the other languages of the site."`
		Slug   string `json:"slug,omitempty" doc:"Absent takes the slug of the entry, with a number when it is taken."`
	}
}

// CreateTranslation makes a draft copy of an entry in another language, to be translated by hand.
func (h *Handlers) CreateTranslation(ctx context.Context, in *CreateTranslationInput) (*EntryOutput, error) {
	if err := h.authorize(ctx, entriesPermission(in.Collection, capability.Create)); err != nil {
		return nil, err
	}
	return entryOutput(ctx)(h.content.CreateTranslation(ctx, in.Collection, in.ID, in.Body.Locale, in.Body.Slug))
}
