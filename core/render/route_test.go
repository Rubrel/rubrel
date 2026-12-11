package render

import (
	"testing"

	"github.com/rubrel/rubrel/core/content"
)

// URL patterns of collections (F-CONT-01 "URLPattern") route paths to entries.

func TestParsePattern(t *testing.T) {
	for _, ok := range []string{"/blog/{slug}", "/{slug}", "/{locale}/news/{slug}", "/a-b/c1/{slug}"} {
		if _, valid := ParsePattern(ok); !valid {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "blog/{slug}", "/blog", "/blog/{id}", "/{slug}/{slug}", "/{locale}/{locale}/{slug}", "/Blog/{slug}", "/blog//{slug}", "/" + string(make([]byte, 200))} {
		if _, valid := ParsePattern(bad); valid {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestPatternMatchAndPath(t *testing.T) {
	p, _ := ParsePattern("/{locale}/news/{slug}")
	params, ok := p.Match("/fr/news/bonjour")
	if !ok || params["locale"] != "fr" || params["slug"] != "bonjour" {
		t.Errorf("%v %v", params, ok)
	}
	for _, miss := range []string{"/fr/blog/bonjour", "/fr/news", "/fr/news/bonjour/x", "/fr/news/", "//news/x"} {
		if _, ok := p.Match(miss); ok {
			t.Errorf("%q matched", miss)
		}
	}
	if got := p.Path(content.Entry{Slug: "salut", Locale: "fr"}); got != "/fr/news/salut" {
		t.Errorf("path %s", got)
	}
}
