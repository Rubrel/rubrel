package seo_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// Spec: F-I18N-01, F-SEO-01, ADR-0091: the sitemap, llms.txt and redirects of a multilingual site.

func TestSitemapAndRedirectsOfTwoLanguages(t *testing.T) {
	s := newSite(t)
	ctx := t.Context()
	if _, err := s.content.SaveLocales(ctx, json.RawMessage(`{"default": "en", "others": ["fr"]}`)); err != nil {
		t.Fatal(err)
	}
	publish := func(e content.Entry, err error) content.Entry {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.content.Publish(ctx, e.Collection, e.ID, content.Transition{}); err != nil {
			t.Fatal(err)
		}
		return e
	}
	before := s.get("/sitemap.xml").Body.String()
	if strings.Contains(before, "xhtml:link") && !strings.Contains(before, "xmlns:xhtml") {
		t.Errorf("%s", before)
	}
	english := publish(s.content.CreateEntry(ctx, content.Entry{Collection: "articles", Slug: "hello", Data: json.RawMessage(`{"title": "Hello"}`)}))
	french := publish(s.content.CreateTranslation(ctx, "articles", english.ID, "fr", "bonjour"))
	publish(s.content.CreateEntry(ctx, content.Entry{Collection: "articles", Slug: "alone", Data: json.RawMessage(`{}`)}))

	sitemap := s.get("/sitemap.xml").Body.String()
	for _, want := range []string{
		`xmlns:xhtml="http://www.w3.org/1999/xhtml"`,
		`<loc>https://site.example/fr/blog/bonjour</loc>`,
		`<xhtml:link rel="alternate" hreflang="en" href="https://site.example/blog/hello"></xhtml:link>`,
		`<xhtml:link rel="alternate" hreflang="fr" href="https://site.example/fr/blog/bonjour"></xhtml:link>`,
		`<xhtml:link rel="alternate" hreflang="x-default" href="https://site.example/blog/hello"></xhtml:link>`,
		`<loc>https://site.example/fr</loc>`, `<loc>https://site.example/fr/blog</loc>`,
	} {
		if !strings.Contains(sitemap, want) {
			t.Errorf("%s missing from %s", want, sitemap)
		}
	}
	if !strings.Contains(sitemap, "<loc>https://site.example/blog/alone</loc><lastmod>") {
		t.Errorf("%s", sitemap)
	}
	if llms := s.get("/llms.txt").Body.String(); !strings.Contains(llms, "(https://site.example/fr/blog/bonjour)") {
		t.Errorf("%s", llms)
	}
	store := s.service.Store
	s.service.Store, s.public.Cache = failing{store, "Alternates"}, nil
	if rec := s.get("/sitemap.xml"); rec.Code != http.StatusInternalServerError {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	s.service.Store = store
	checkTranslatedRedirect(t, s, french)

}

func checkTranslatedRedirect(t *testing.T, s *site, french content.Entry) {
	t.Helper()
	ctx := t.Context()
	if _, err := s.content.UpdateEntry(ctx, content.Entry{Collection: "articles", ID: french.ID, Slug: "salut", Data: french.Data}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.content.Publish(ctx, "articles", french.ID, content.Transition{}); err != nil {
		t.Fatal(err)
	}
	to, status, err := s.service.Redirect(context.Background(), "/fr/blog/bonjour")
	if err != nil || to != "/fr/blog/salut" || status != http.StatusMovedPermanently {
		t.Errorf("Redirect() = %q %d %v", to, status, err)
	}
	all, err := s.service.Redirects(ctx)
	if err != nil || len(all) != 1 || all[0].From != "/fr/blog/bonjour" {
		t.Errorf("Redirects() = %+v, %v", all, err)
	}
}
