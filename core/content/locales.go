package content

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/validation"
)

// Spec: F-I18N-01, ADR-0091: the languages of a site.

// Locales are the languages a site is published in.
type Locales struct {
	// Default is the language of an entry created without one; its pages have no prefix.
	Default string `json:"default"`
	// Others are the other languages, whose pages are under /<locale>.
	Others []string `json:"others"`
}

// SingleLocale is the languages of a site that has not chosen any.
func SingleLocale() Locales { return Locales{Default: DefaultLocale, Others: []string{}} }

// OrSingle is the languages as stored, or one language when none were chosen.
func (l Locales) OrSingle() Locales {
	if l.Default == "" {
		return SingleLocale()
	}
	if l.Others == nil {
		l.Others = []string{}
	}
	return l
}

// All lists every language, the default one first.
func (l Locales) All() []string { return append([]string{l.Default}, l.Others...) }

// Multiple reports whether the site has more than one language.
func (l Locales) Multiple() bool { return len(l.Others) > 0 }

// Has reports whether the site is published in a language.
func (l Locales) Has(locale string) bool {
	return locale == l.Default || slices.Contains(l.Others, locale)
}

//go:embed locales.schema.json
var localesSchemaJSON []byte

var localesSchema = func() *validation.Schema {
	s, err := validation.Compile(localesSchemaJSON)
	if err != nil {
		panic(err)
	}
	return s
}()

// LocaleUse says in which languages there are entries.
type LocaleUse struct {
	// Entries are the languages of entries that are not deleted, on either copy; Online those of
	// entries that are online.
	Entries, Online []string
}

// Locales returns the languages of the site.
func (s *Service) Locales(ctx context.Context) (Locales, error) {
	l, err := s.repo.Locales(ctx)
	if err != nil {
		return Locales{}, err
	}
	return l.OrSingle(), nil
}

// SaveLocales replaces the languages of the site with raw, checked against their schema. It refuses
// with ErrConflict to remove a language that still has entries, and to change the default language
// while entries of the old one are online: either would take pages away (ADR 0091). It does not check
// permissions: its callers do (core/api).
func (s *Service) SaveLocales(ctx context.Context, raw json.RawMessage) (Locales, error) {
	if err := localesSchema.Validate(raw); err != nil {
		return Locales{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	next := Locales{Others: []string{}}
	_ = json.Unmarshal(raw, &next) // the schema accepted it, so it decodes
	if slices.Contains(next.Others, next.Default) {
		return Locales{}, fmt.Errorf("%w: the default language is not one of the others", ErrInvalid)
	}
	if err := s.checkLocaleChange(ctx, next); err != nil {
		return Locales{}, err
	}
	stored, _ := json.Marshal(next) // strings only: it always encodes
	event := audit.New(ctx, actorOf(ctx), "site.locales", "settings/locales")
	event.Detail = stored
	if err := s.repo.SaveLocales(ctx, next, event); err != nil {
		return Locales{}, err
	}
	if s.onLocales != nil {
		s.onLocales(context.WithoutCancel(ctx), next)
	}
	return next, nil
}

func (s *Service) checkLocaleChange(ctx context.Context, next Locales) error {
	now, err := s.Locales(ctx)
	if err != nil {
		return err
	}
	use, err := s.repo.LocaleUse(ctx)
	if err != nil {
		return err
	}
	for _, locale := range now.All() {
		if !next.Has(locale) && slices.Contains(use.Entries, locale) {
			return fmt.Errorf("%w: there are entries in %q: keep that language", ErrConflict, locale)
		}
	}
	if next.Default != now.Default && slices.Contains(use.Online, now.Default) {
		return fmt.Errorf("%w: entries in %q are online at addresses without a prefix: take them offline before changing the default language", ErrConflict, now.Default)
	}
	return nil
}

// WithOnLocales registers a function called once a change of the site's languages has committed.
func WithOnLocales(f func(context.Context, Locales)) Option {
	return func(s *Service) { s.onLocales = f }
}
