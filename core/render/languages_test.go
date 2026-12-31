package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/search"
)

// Spec: F-I18N-01, F-SEO-01, ADR-0091: the addresses of a site's languages and its alternates.

type multilingual struct {
	*fakeContent
	locales content.Locales
	err     error
}

func (m multilingual) Locales(context.Context) (content.Locales, error) { return m.locales, m.err }

func (m multilingual) PublishedTranslations(_ context.Context, groups []string) ([]content.Entry, error) {
	var out []content.Entry
	for _, e := range m.entries {
		if e.Group != "" && slices.Contains(groups, e.Group) {
			out = append(out, e)
		}
	}
	return out, nil
}

var bilingual = content.Locales{Default: "en", Others: []string{"fr"}}

func translated(id, collection, slug, locale, group, title string) content.Entry {
	data, _ := json.Marshal(map[string]string{"title": title})
	return content.Entry{ID: id, Collection: collection, Slug: slug, Locale: locale, Group: group, Status: content.Published, Data: data}
}

func multilingualSite(t *testing.T) (*Site, multilingual) {
	t.Helper()
	site, c := publicSite(t, 0)
	c.entries = append(c.entries,
		translated("e1", "articles", "hello", "en", "e1", "Hello"),
		translated("f1", "articles", "bonjour", "fr", "e1", "Bonjour"),
		translated("e2", "articles", "alone", "en", "", "Alone"),
		translated("n1", "news", "launch", "en", "n1", "Launch"),
		translated("n2", "news", "lancement", "fr", "n1", "Lancement"))
	m := multilingual{fakeContent: c, locales: bilingual}
	site.Builder.Content = m
	return site, m
}

func TestAddressesPerLanguage(t *testing.T) {
	site, _ := multilingualSite(t)
	wants(t, getAccept(site, "/fr/blog/bonjour", "text/html"), http.StatusOK, `<html lang="fr">`,
		`<link rel="canonical" href="https://site.example/fr/blog/bonjour">`,
		`<link rel="alternate" hreflang="en" href="https://site.example/blog/hello">`,
		`<link rel="alternate" hreflang="fr" href="https://site.example/fr/blog/bonjour">`,
		`<link rel="alternate" hreflang="x-default" href="https://site.example/blog/hello">`)
	wants(t, getAccept(site, "/blog/hello", "text/html"), http.StatusOK, `<html lang="en">`, `hreflang="fr" href="https://site.example/fr/blog/bonjour"`)
	if body := getAccept(site, "/blog/alone", "text/html").Body.String(); strings.Contains(body, "hreflang") {
		t.Errorf("a page without translation has alternates: %s", body)
	}
	// Each language has its slugs, its home and its index; a {locale} pattern is used as written.
	for _, path := range []string{"/blog/bonjour", "/fr/blog/hello", "/de/blog/hello"} {
		if rec := getAccept(site, path, "text/html"); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	wants(t, getAccept(site, "/fr", "text/html"), http.StatusOK, `<html lang="fr">`, `href="https://site.example/fr"`, `hreflang="en" href="https://site.example/"`)
	wants(t, getAccept(site, "/fr", "text/markdown"), http.StatusOK, "/fr/blog/bonjour)", "/fr/news/lancement)")
	home := getAccept(site, "/", "text/markdown").Body.String()
	if !strings.Contains(home, "/blog/hello)") || strings.Contains(home, "bonjour") {
		t.Errorf("the home of the default language: %s", home)
	}
	wants(t, getAccept(site, "/fr/blog", "text/html"), http.StatusOK, `hreflang="en" href="https://site.example/blog"`, `href="https://site.example/fr/blog"`)
	wants(t, getAccept(site, "/fr/news/lancement", "text/html"), http.StatusOK, `hreflang="en" href="https://site.example/en/news/launch"`)
}

func TestMenusAndLinksFollowTheLanguage(t *testing.T) {
	_, m := multilingualSite(t)
	linked, err := translationsIn(t.Context(), m, bilingual, "fr", []content.Entry{m.entries[len(m.entries)-5]}, &Tags{})
	if err != nil || linked["e1"].Slug != "bonjour" {
		t.Fatalf("%+v, %v", linked, err)
	}
	if got := ChangeTags(content.Change{Collection: "articles", EntryID: "f1", Group: "e1"}); !slices.Contains(got, "translations:e1") {
		t.Errorf("tags %v", got)
	}
	if got := ChangeTags(content.Change{Collection: "articles", EntryID: "e1", Group: "e1"}); slices.Contains(got, "translations:e1") {
		t.Errorf("the entry the group is named after purges by its own tag: %v", got)
	}
}

func TestLanguagesThatCannotBeRead(t *testing.T) {
	site, m := multilingualSite(t)
	m.err = errors.New("database down")
	site.Builder.Content = m
	if rec := getAccept(site, "/blog/hello", "text/html"); rec.Code != http.StatusInternalServerError {
		t.Errorf("%d", rec.Code)
	}
	if _, err := site.Builder.ForEntry(t.Context(), m.entries[0], ""); err == nil {
		t.Error("a preview without the languages")
	}
}

func TestPathsOfLanguages(t *testing.T) {
	for _, c := range []struct {
		path, locale, rest string
	}{{"/fr/blog", "fr", "/blog"}, {"/fr", "fr", "/"}, {"/blog", "en", "/blog"}, {"/en/blog", "en", "/en/blog"}, {"/de", "en", "/de"}} {
		if locale, rest := SplitLocale(bilingual, c.path); locale != c.locale || rest != c.rest {
			t.Errorf("%s: %s %s", c.path, locale, rest)
		}
	}
	if got, ok := PathOf(bilingual, "/blog/{slug}", "a", "fr"); !ok || got != "/fr/blog/a" {
		t.Errorf("%q %v", got, ok)
	}
	if _, ok := PathOf(bilingual, "/blog/{slug}", "a", "de"); ok {
		t.Error("a language the site has not")
	}
}

func TestSearchPageOfALanguage(t *testing.T) {
	site, _ := multilingualSite(t)
	index := &searchIndex{counts: map[string]int{"articles": 1}}
	site.Search = &search.Service{Index: index, Scopes: searchScopes{site.Builder.Content.(multilingual).collections}, Path: PathOf,
		Languages: site.Builder.Content.(multilingual).Locales}
	wants(t, getAccept(site, "/fr/search?q=bonjour", "text/html"), http.StatusOK, `<html lang="fr">`)
	if len(index.asked) == 0 || index.asked[0].Locale != "fr" {
		t.Errorf("searched %+v", index.asked)
	}
	if got := pageURL("/fr/search", "a", "", 2); got != "/fr/search?page=2&q=a" {
		t.Error(got)
	}
}

// brokenTranslations knows the languages and not the translations.
type brokenTranslations struct{ multilingual }

func (brokenTranslations) PublishedTranslations(context.Context, []string) ([]content.Entry, error) {
	return nil, errors.New("database down")
}

func TestTranslationsThatCannotBeRead(t *testing.T) {
	site, m := multilingualSite(t)
	site.Builder.Content = brokenTranslations{m}
	if rec := getAccept(site, "/blog/hello", "text/html"); rec.Code != http.StatusInternalServerError {
		t.Errorf("%d", rec.Code)
	}
	if _, err := translationsIn(t.Context(), brokenTranslations{m}, bilingual, "fr", []content.Entry{{ID: "e1", Locale: "en"}}, &Tags{}); err == nil {
		t.Error("a menu without its translations")
	}
	m.err = errors.New("database down")
	if _, _, err := Menu(t.Context(), m, MenuQuery{Menu: "header", Locale: "en"}, &Tags{}); err != nil {
		t.Logf("no menu to read: %v", err)
	}
	if _, _, err := single(t.Context(), m, []content.Collection{{Handle: "site", Kind: content.KindGlobal}}, content.KindGlobal, "site", "en", &Tags{}); err == nil {
		t.Error("a global without the languages")
	}
	site.Builder.Content = m
	site.Search = &search.Service{Index: &searchIndex{}, Scopes: searchScopes{m.collections}, Path: PathOf, DefaultLocale: "en"}
	if rec := getAccept(site, "/search", "text/html"); rec.Code != http.StatusOK {
		t.Errorf("the search page of the default language: %d %s", rec.Code, rec.Body)
	}
}

func TestAlternatesLeaveOutWhatIsNotIndexed(t *testing.T) {
	site, m := multilingualSite(t)
	for i := range m.entries {
		if m.entries[i].ID == "f1" {
			m.entries[i].Data = json.RawMessage(`{"seo": {"noindex": true}}`)
		}
	}
	for _, path := range []string{"/blog/hello", "/fr/blog/bonjour"} {
		if body := getAccept(site, path, "text/html").Body.String(); strings.Contains(body, "hreflang") {
			t.Errorf("%s: %s", path, body)
		}
	}
}

// Spec: ADR-0103: a reader changes language from any page that has another one.
func TestThePageListsItsLanguages(t *testing.T) {
	site, m := multilingualSite(t)
	hidden := translated("f2", "articles", "discret", "fr", "e2", "Discret")
	hidden.Data = json.RawMessage(`{"title": "Discret", "seo": {"noindex": true}}`)
	for i := range m.entries {
		if m.entries[i].ID == "e2" {
			m.entries[i].Group = "e2"
		}
	}
	for i := range 21 {
		m.entries = append(m.entries, translated(fmt.Sprint("p", i), "articles", fmt.Sprint("page-", i), "en", "", "Page"))
	}
	m.entries = append(m.entries, hidden, translated("g1", "articles", "hallo", "de", "e1", "Hallo"))
	site.Builder.Content = m
	english := func(url string, current bool) LanguageLink { return LanguageLink{"en", "English", url, current} }
	french := func(url string, current bool) LanguageLink { return LanguageLink{"fr", "Français", url, current} }
	for path, want := range map[string][]LanguageLink{
		"/":                {english("/", true), french("/fr", false)},
		"/fr/blog":         {english("/blog", false), french("/fr/blog", true)},
		"/blog/page/2":     {english("/blog", true), french("/fr/blog", false)},
		"/fr/blog/bonjour": {english("/blog/hello", false), french("/fr/blog/bonjour", true)},
		"/blog/alone":      {english("/blog/alone", true), french("/fr/blog/discret", false)},
		"/blog/page-1":     nil,
		"/en/news/launch":  {english("/en/news/launch", true), french("/fr/news/lancement", false)},
	} {
		built, err := site.Builder.Build(t.Context(), Request{Path: path, Mode: Public})
		if err != nil || !slices.Equal(built.View.Languages, want) {
			t.Errorf("%s: %+v, %v", path, built.View.Languages, err)
		}
	}
	// A page kept from search engines is offered to readers, and not to search engines.
	if body := getAccept(site, "/blog/alone", "text/html").Body.String(); strings.Contains(body, "hreflang") {
		t.Errorf("an alternate that is not to be indexed: %s", body)
	}
	m.locales = content.SingleLocale()
	site.Builder.Content = m
	if built, err := site.Builder.Build(t.Context(), Request{Path: "/", Mode: Public}); err != nil || built.View.Languages != nil {
		t.Errorf("a site with one language: %+v, %v", built.View.Languages, err)
	}
}

func TestLanguagesAreNamedInTheirOwnLanguage(t *testing.T) {
	for tag, want := range map[string]string{"fr": "Français", "fr-CA": "Français (CA)", "zh-Hant": "中文 (Hant)", "tlh": "tlh"} {
		if got := languageName(tag); got != want {
			t.Errorf("%s: %q", tag, got)
		}
	}
}
