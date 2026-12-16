package render

import (
	"cmp"
	"context"
	"strings"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-I18N-01, F-SEO-01, ADR-0091: the addresses of a site's languages and the alternates of a page.

// Languages tells what languages the site has and which entries translate each other. The content
// service is one; a Content that is not has one language.
type Languages interface {
	Locales(ctx context.Context) (content.Locales, error)
	PublishedTranslations(ctx context.Context, groups []string) ([]content.Entry, error)
}

// Alternate is the address of a page in one language.
type Alternate struct{ Locale, URL string }

// languagesOf reads the site's languages from what it renders.
func languagesOf(ctx context.Context, reader Content) (content.Locales, error) {
	if l, ok := reader.(Languages); ok {
		return l.Locales(ctx)
	}
	return content.SingleLocale(), nil
}

// SplitLocale reads the language a path is in: "/fr/blog" is "/blog" in French when the site has
// French beside its default language. Any other path is in the default language, as written.
func SplitLocale(l content.Locales, path string) (locale, rest string) {
	first, rest, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	for _, other := range l.Others {
		if first == other {
			return other, "/" + rest
		}
	}
	return l.Default, path
}

// prefixed is a path of the default language written in another one.
func prefixed(l content.Locales, locale, path string) string {
	if locale == l.Default || !l.Has(locale) {
		return path
	}
	return "/" + locale + strings.TrimSuffix(path, "/")
}

// Route is Match on a site with languages: the placeholders always say the language. A pattern that
// names {locale} is used as written; another one matches under the prefix of each language.
func (p Pattern) Route(l content.Locales, path string) (map[string]string, bool) {
	if p.Localized() {
		return p.Match(path)
	}
	locale, rest := SplitLocale(l, path)
	params, ok := p.Match(rest)
	if ok {
		params["locale"] = locale
	}
	return params, ok
}

// Serves reports whether entries of a language have a page under the pattern.
func (p Pattern) Serves(l content.Locales, locale string) bool { return p.Localized() || l.Has(locale) }

// PathIn is the URL of an entry on a site with languages.
func (p Pattern) PathIn(l content.Locales, e content.Entry) string {
	if p.Localized() {
		return p.Path(e)
	}
	return prefixed(l, e.Locale, p.Path(e))
}

// HomePath is the address of the home page in a language.
func HomePath(l content.Locales, locale string) string { return prefixed(l, locale, "/") }

// translationsTag is on every page that depends on which translations an entry has.
func translationsTag(group string) string { return "translations:" + group }

// entryAlternates are the published translations of an entry that have a page to be found at, itself
// included; none when there is no other.
func (b *Builder) entryAlternates(ctx context.Context, built *Built, l content.Locales, pattern Pattern, e content.Entry) ([]Alternate, error) {
	source, ok := b.Content.(Languages)
	if !ok || !l.Multiple() {
		return nil, nil
	}
	group := cmp.Or(e.Group, e.ID)
	built.Tags.Add(translationsTag(group))
	found, err := source.PublishedTranslations(ctx, []string{group})
	if err != nil {
		return nil, err
	}
	var out []Alternate
	self := false
	for _, t := range found {
		built.Tags.Add("entry:" + t.ID)
		seo := content.SEOOf(t.Data)
		if !l.Has(t.Locale) || seo.NoIndex || seo.Canonical != "" {
			continue
		}
		self = self || t.ID == e.ID
		out = append(out, Alternate{Locale: t.Locale, URL: pattern.PathIn(l, t)})
	}
	if !self || len(out) < 2 {
		return nil, nil
	}
	return out, nil
}

// pageAlternates are the addresses of a page every language has, such as the home page.
func pageAlternates(l content.Locales, address func(locale string) string) []Alternate {
	if !l.Multiple() {
		return nil
	}
	out := make([]Alternate, 0, len(l.Others)+1)
	for _, locale := range l.All() {
		out = append(out, Alternate{Locale: locale, URL: address(locale)})
	}
	return out
}
