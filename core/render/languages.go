package render

import (
	"cmp"
	"context"
	"slices"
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

// translated tells the page which languages its entry is published in, itself included, when there is
// another one: all of them for the readers, and for search engines those that want to be found there.
func (b *Builder) translated(ctx context.Context, built *Built, l content.Locales, pattern Pattern, e content.Entry) error {
	source, ok := b.Content.(Languages)
	if !ok || !l.Multiple() {
		return nil
	}
	group := cmp.Or(e.Group, e.ID)
	built.Tags.Add(translationsTag(group))
	found, err := source.PublishedTranslations(ctx, []string{group})
	if err != nil {
		return err
	}
	var pages, indexed []Alternate
	for _, t := range found {
		built.Tags.Add("entry:" + t.ID)
		if !l.Has(t.Locale) {
			continue
		}
		page := Alternate{Locale: t.Locale, URL: pattern.PathIn(l, t)}
		pages = append(pages, page)
		if seo := content.SEOOf(t.Data); !seo.NoIndex && seo.Canonical == "" {
			indexed = append(indexed, page)
		}
	}
	built.View.Languages = languageLinks(l, pages, e.Locale)
	itself := func(a Alternate) bool { return a.Locale == e.Locale }
	if len(indexed) > 1 && slices.ContainsFunc(indexed, itself) {
		built.Alternates = indexed
	}
	return nil
}

// LanguageLink is a page in one of the languages it can be read in (ADR 0103).
type LanguageLink struct {
	Locale string `json:"locale"`
	// Name is what the language calls itself, for the reader who looks for it.
	Name string `json:"name"`
	URL  string `json:"url"`
	// Current marks the language of the page.
	Current bool `json:"current,omitempty"`
}

// languageLinks are the languages a page offers its reader, in the order the site lists them; none when
// the page is not among several.
func languageLinks(l content.Locales, pages []Alternate, current string) []LanguageLink {
	var out []LanguageLink
	here := false
	for _, locale := range l.All() {
		for _, p := range pages {
			if p.Locale == locale {
				here = here || locale == current
				out = append(out, LanguageLink{Locale: locale, Name: languageName(locale), URL: p.URL, Current: locale == current})
			}
		}
	}
	if !here || len(out) < 2 {
		return nil
	}
	return out
}

// ownNames is what languages call themselves. The tables of golang.org/x/text would add 2.4 MB to the
// binary for the languages below.
var ownNames = map[string]string{
	"af": "Afrikaans", "ar": "العربية", "bg": "Български", "bn": "বাংলা", "br": "Brezhoneg", "ca": "Català",
	"co": "Corsu", "cs": "Čeština", "cy": "Cymraeg", "da": "Dansk", "de": "Deutsch", "el": "Ελληνικά",
	"en": "English", "eo": "Esperanto", "es": "Español", "et": "Eesti", "eu": "Euskara", "fa": "فارسی",
	"fi": "Suomi", "fr": "Français", "ga": "Gaeilge", "gl": "Galego", "he": "עברית", "hi": "हिन्दी",
	"hr": "Hrvatski", "hu": "Magyar", "hy": "Հայերեն", "id": "Indonesia", "is": "Íslenska", "it": "Italiano",
	"ja": "日本語", "ka": "ქართული", "ko": "한국어", "lb": "Lëtzebuergesch", "lt": "Lietuvių", "lv": "Latviešu",
	"mk": "Македонски", "ms": "Melayu", "mt": "Malti", "nb": "Norsk bokmål", "nl": "Nederlands", "nn": "Norsk nynorsk",
	"no": "Norsk", "oc": "Occitan", "pl": "Polski", "pt": "Português", "ro": "Română", "ru": "Русский",
	"sk": "Slovenčina", "sl": "Slovenščina", "sq": "Shqip", "sr": "Српски", "sv": "Svenska", "sw": "Kiswahili",
	"ta": "தமிழ்", "th": "ไทย", "tr": "Türkçe", "uk": "Українська", "ur": "اردو", "vi": "Tiếng Việt", "zh": "中文",
}

// languageName is the language's own name, with the rest of its tag to tell variants apart: "Français (CA)".
func languageName(tag string) string {
	base, variant, _ := strings.Cut(tag, "-")
	name, known := ownNames[base]
	switch {
	case !known:
		return tag
	case variant != "":
		return name + " (" + variant + ")"
	}
	return name
}

// inEveryLanguage are the addresses of a page every language has, such as the home page.
func inEveryLanguage(l content.Locales, address func(locale string) string) []Alternate {
	if !l.Multiple() {
		return nil
	}
	out := make([]Alternate, 0, len(l.Others)+1)
	for _, locale := range l.All() {
		out = append(out, Alternate{Locale: locale, URL: address(locale)})
	}
	return out
}
