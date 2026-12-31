package render

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/render/pagecache"
)

// Spec: F-EDIT-01, ADR-0102: what a page shows of a video hosted elsewhere, and the policy it is served with.

type oneProvider struct {
	off bool
	err error
}

func (p *oneProvider) Embeds(context.Context) (func(string) (Embed, bool), error) {
	return func(address string) (Embed, bool) {
		e := Embed{Page: address, Provider: "Example"}
		if !p.off {
			e.Player, e.Origin = "https://player.example/1", "https://player.example"
		}
		return e, address != ""
	}, p.err
}

type still struct{ err error }

func (s still) Media(context.Context, string, string) (Media, bool, error) {
	return Media{Image: true, Src: "/media/still"}, true, s.err
}

const embedBody = `{"title":"Hello","body":{"type":"doc","content":[{"type":"section","content":[` +
	`{"type":"embed","attrs":{"url":"https://video.example/1","title":"Tour","poster":"aaaaaaaa-0000-0000-0000-000000000001"}},` +
	`{"type":"embed","attrs":{"url":""}}]}]}}`

func TestResolveEmbeds(t *testing.T) {
	out, files, tags, err := ResolveEmbeds(t.Context(), &oneProvider{}, still{}, json.RawMessage(embedBody))
	if err != nil || !slices.Equal(files, []string{"aaaaaaaa-0000-0000-0000-000000000001"}) || !slices.Equal(tags, []string{"embeds", "frame:https://player.example"}) {
		t.Errorf("%v %v %v", files, tags, err)
	}
	if want := `"embed":{"page":"https://video.example/1","player":"https://player.example/1","title":"Tour","label":"Tour (Example)","image":"/media/still"}`; strings.Count(string(out), `"embed":{`) != 1 || !strings.Contains(string(out), want) {
		t.Errorf("%s", out)
	}
	// Turned off, only the link is left, and no picture is read.
	out, files, tags, err = ResolveEmbeds(t.Context(), &oneProvider{off: true}, still{}, json.RawMessage(embedBody))
	if err != nil || len(files) != 0 || !slices.Equal(tags, []string{"embeds"}) || strings.Contains(string(out), "player.example") || strings.Contains(string(out), "still") {
		t.Errorf("%s %v %v %v", out, files, tags, err)
	}
	// A page is never cached without its videos because the database did not answer.
	for name, err := range map[string]error{
		"settings": second(ResolveEmbeds(t.Context(), &oneProvider{err: errors.New("down")}, still{}, json.RawMessage(embedBody))),
		"picture":  second(ResolveEmbeds(t.Context(), &oneProvider{}, still{errors.New("down")}, json.RawMessage(embedBody))),
		"fields":   second(ResolveEmbeds(t.Context(), &oneProvider{}, still{}, json.RawMessage(`["embed"]`))),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func second(_ json.RawMessage, _, _ []string, err error) error { return err }

func TestOnlyAPageWithPlayersMayFrameThem(t *testing.T) {
	provider := &oneProvider{}
	reader := sampleContent()
	cache := pagecache.New(pagecache.Config{})
	site := &Site{Builder: &Builder{Content: reader, Manifest: demoManifest(t), Embeds: provider, Media: still{}},
		Engine: &stubEngine{page: Page{Body: []byte("<p>body</p>")}}, Mode: Public, Cache: cache}
	policy := func() (string, string) {
		rec := get(site, http.MethodGet, "/blog/hello")
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return rec.Header().Get("Content-Security-Policy"), rec.Body.String()
	}
	if csp, body := policy(); strings.Contains(csp, "frame-src") || strings.Contains(body, playerScript) {
		t.Errorf("a page without an embed: %s\n%s", csp, body)
	}
	for i := range reader.entries {
		reader.entries[i].Data = json.RawMessage(embedBody)
	}
	cache.Purge("collection:articles", TagCollections)
	// Built, then read from the cache: the same policy, and a script that carries the nonce of the request.
	for _, state := range []string{"built", "cached"} {
		csp, body := policy()
		_, rest, _ := strings.Cut(csp, "'nonce-")
		nonce, _, _ := strings.Cut(rest, "'")
		if !strings.HasSuffix(csp, "; frame-src https://player.example") || !strings.Contains(body, `<script nonce="`+nonce+`">`+playerScript+"</script></body>") {
			t.Errorf("%s: %s\n%s", state, csp, body)
		}
	}
	// Turning the provider off purges the page, and closes its policy again.
	provider.off = true
	cache.Purge(TagEmbeds)
	if csp, body := policy(); strings.Contains(csp, "frame-src") || strings.Contains(body, playerScript) {
		t.Errorf("a provider turned off: %s\n%s", csp, body)
	}
	provider.err = errors.New("down")
	cache.Purge(TagEmbeds)
	if rec := get(site, http.MethodGet, "/blog/hello"); rec.Code != http.StatusInternalServerError {
		t.Errorf("settings that cannot be read: %d", rec.Code)
	}
}
