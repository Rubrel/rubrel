package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/media/tus"
	"github.com/rubrel/rubrel/core/modules"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-MED-01, F-MED-03, ADR-0049: the media library on the server as `rubrel serve` assembles it.

func TestMediaConfiguration(t *testing.T) {
	if mc, err := readMediaConfig(env(nil)); mc != nil || err != nil {
		t.Fatalf("without a directory: %+v, %v", mc, err)
	}
	mc, err := readMediaConfig(env(map[string]string{
		mediaDirEnv: "/srv/media", mediaURLEnv: "https://media.example.com/files", mediaMaxSizeEnv: "1000",
		imgproxyURLEnv: "http://localhost:8082", "RUBREL_IMGPROXY_KEY": "aa", "RUBREL_IMGPROXY_SALT": "bb",
		"RUBREL_IMGPROXY_SOURCE": "local:///",
	}))
	if err != nil || mc.limits.MaxSize != 1000 || mc.staging != filepath.Join("/srv/media", "staging") ||
		strings.Join(mc.origins, " ") != "https://media.example.com http://localhost:8082" {
		t.Fatalf("readMediaConfig() = %+v, %v", mc, err)
	}
	for name, vars := range map[string]map[string]string{
		"a size that is not a number": {mediaMaxSizeEnv: "big"},
		"a negative size":             {mediaMaxSizeEnv: "-1"},
		"a media URL without scheme":  {mediaURLEnv: "media.example.com"},
		"imgproxy without a key":      {imgproxyURLEnv: "http://localhost:8082"},
		"imgproxy with a query": {imgproxyURLEnv: "http://localhost:8082?x", "RUBREL_IMGPROXY_KEY": "aa",
			"RUBREL_IMGPROXY_SALT": "bb", "RUBREL_IMGPROXY_SOURCE": "local:///"},
	} {
		vars[mediaDirEnv] = "/srv/media"
		if _, err := readMediaConfig(env(vars)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSweepRunsUntilTheServerStops(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * staleUpload)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	sweepUploads(ctx, dir, time.Millisecond)
	if _, err := os.Stat(old); err == nil {
		t.Error("the abandoned upload is still there")
	}
	sweepUploads(ctx, filepath.Join(dir, "missing"), time.Millisecond) // only logged
}

func TestUploadingServingAndDeletingAFile(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfg, closeSite, err := assemble(t.Context(), env(map[string]string{mediaDirEnv: dir}), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	email := "media-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"
	if err := createAdmin(t.Context(), []string{email}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()

	var content bytes.Buffer
	if err := png.Encode(&content, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	// The resumable upload, as the admin makes it: the session cookie and its CSRF value.
	headers := func(more map[string]string) map[string]string {
		h := map[string]string{"Cookie": p.cookie.Name + "=" + p.cookie.Value, "X-CSRF-Token": p.csrf, "Tus-Resumable": "1.0.0"}
		for k, v := range more {
			h[k] = v
		}
		return h
	}
	create := map[string]string{"Upload-Length": strconv.Itoa(content.Len()),
		"Upload-Metadata": "filename " + base64.StdEncoding.EncodeToString([]byte("dot.png"))}
	// Without the CSRF value, a page of another site could upload on the person's behalf.
	forged := headers(create)
	delete(forged, "X-CSRF-Token")
	if status, _, _ := p.send(http.MethodPost, server.UploadPath, "", forged); status != http.StatusForbidden {
		t.Fatalf("POST without CSRF = %d %s", status, p.lastRaw)
	}
	if status, _, _ := p.send(http.MethodPost, server.UploadPath, "", map[string]string{"Tus-Resumable": "1.0.0", "Upload-Length": "1"}); status != http.StatusForbidden {
		t.Fatalf("anonymous POST = %d %s", status, p.lastRaw)
	}
	location := p.tus(http.MethodPost, server.UploadPath, "", headers(create), http.StatusCreated).Get("Location")
	path := location[strings.Index(location, server.UploadPath):]
	done := p.tus(http.MethodPatch, path, content.String(), headers(map[string]string{
		"Upload-Offset": "0", "Content-Type": "application/offset+octet-stream"}), http.StatusNoContent)
	id := done.Get(tus.AssetHeader)

	asset := p.admin(http.MethodGet, "/assets/"+id, "", http.StatusOK)
	thumbnail := asset["thumbnail_url"].(string)
	p.page(thumbnail, http.StatusOK)
	if _, err := os.ReadDir(filepath.Join(dir, "renditions", strings.ReplaceAll(id, "-", ""))); err != nil {
		t.Fatalf("no rendition kept: %v", err)
	}
	// A public read token reads a file it knows, and neither the list nor where files are used.
	bearer := map[string]string{"Authorization": "Bearer " + publicToken(t, db, p.token)}
	for path, want := range map[string]int{"/assets/" + id: 200, "/assets": 403, "/assets/" + id + "/usages": 403} {
		if status, _, _ := p.send(http.MethodGet, "/api/v1"+path, "", bearer); status != want {
			t.Errorf("GET %s with a public token = %d %s, want %d", path, status, p.lastRaw, want)
		}
	}
	noMetadataForTheFrontEnd(t, p, id, bearer)
	heldByAField(t, p, id)
	p.admin(http.MethodDelete, "/assets/"+id, "", http.StatusNoContent)
	p.page(thumbnail, http.StatusNotFound)
	if _, err := os.ReadDir(filepath.Join(dir, "renditions", strings.ReplaceAll(id, "-", ""))); err == nil {
		t.Error("the renditions outlived their file")
	}
}

// Spec: F-MED-03, ADR-0049: an image placed in an entry is published with its sizes and alternative,
// in the theme's page and in its Markdown.
func TestAPublishedPageShowsItsImage(t *testing.T) {
	databaseURL := testDatabaseURL(t)
	db, err := postgres.Open(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	cfg, closeSite, err := assemble(t.Context(), env(map[string]string{
		mediaDirEnv: t.TempDir(), mediaURLEnv: "https://media.example.com",
		themeDirEnv: "../../themes/demo", engineEnv: "templ",
	}), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	unique := strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := createAdmin(t.Context(), []string{"page-" + unique + "@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 800, 400))); err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Cookie": p.cookie.Name + "=" + p.cookie.Value, "X-CSRF-Token": p.csrf,
		"Tus-Resumable": "1.0.0", "Upload-Length": strconv.Itoa(picture.Len()),
		"Upload-Metadata": "filename " + base64.StdEncoding.EncodeToString([]byte("sea.png"))}
	location := p.tus(http.MethodPost, server.UploadPath, "", headers, http.StatusCreated).Get("Location")
	delete(headers, "Upload-Length")
	headers["Upload-Offset"], headers["Content-Type"] = "0", "application/offset+octet-stream"
	id := p.tus(http.MethodPatch, location[strings.Index(location, server.UploadPath):], picture.String(), headers,
		http.StatusNoContent).Get(tus.AssetHeader)

	handle := "media" + unique
	p.admin(http.MethodPost, "/collections", `{"handle": "`+handle+`", "name": "Media", "url_pattern": "/`+handle+`/{slug}",
		"schema": {"type": "object", "properties": {"title": {"type": "string"}, "body": {"type": "object"}}}}`, http.StatusCreated)
	body := func(alt string) string {
		return `{"title": "Sea", "body": {"type": "doc", "content": [{"type": "image", "attrs": {"asset": "` + id + `", "alt": "` + alt + `"}}]}}`
	}
	entry := p.admin(http.MethodPost, "/collections/"+handle+"/entries", `{"slug": "sea", "data": `+body("")+`}`, http.StatusCreated)
	path := "/collections/" + handle + "/entries/" + entry["id"].(string)
	p.admin(http.MethodPost, path+"/publish", `{"revision": 1}`, http.StatusUnprocessableEntity)
	p.admin(http.MethodPut, path, `{"data": `+body("The sea")+`}`, http.StatusOK)
	p.admin(http.MethodPost, path+"/publish", `{"revision": 2}`, http.StatusOK)

	p.page("/"+handle+"/sea", http.StatusOK)
	for _, want := range []string{`<img src="https://media.example.com/media/` + id + `/800/sea.png?v=`, `alt="The sea"`,
		`width="800" height="400"`, `640w`} {
		if !strings.Contains(p.lastRaw, want) {
			t.Errorf("the page lacks %s: %s", want, p.lastRaw)
		}
	}
	status, _, _ := p.send(http.MethodGet, "/"+handle+"/sea", "", map[string]string{"Accept": "text/markdown"})
	if status != http.StatusOK || !strings.Contains(p.lastRaw, "![The sea](https://media.example.com/media/"+id) {
		t.Errorf("markdown %d: %s", status, p.lastRaw)
	}
	// Deleting the file purges the page that shows it.
	p.admin(http.MethodDelete, "/assets/"+id+"?force=true", "", http.StatusNoContent)
	p.page("/"+handle+"/sea", http.StatusOK)
	if strings.Contains(p.lastRaw, id) {
		t.Errorf("the page still shows the deleted file: %s", p.lastRaw)
	}
}

func TestAssembleRefusesAnUnusableMediaDirectory(t *testing.T) {
	db, err := postgres.Open(t.Context(), testDatabaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, vars := range []map[string]string{{mediaDirEnv: file}, {mediaDirEnv: "x", mediaMaxSizeEnv: "no"}} {
		if _, _, err := assemble(t.Context(), env(vars), db, "key", false); err == nil {
			t.Errorf("%v: assembled", vars)
		}
	}
}

func (p *person) signInWithoutTheme() {
	p.t.Helper()
	status, view, cookies := p.send(http.MethodPost, "/api/v1/session", `{"token": "`+p.token+`"}`, nil)
	if status != http.StatusOK || len(cookies) != 1 {
		p.t.Fatalf("sign in = %d %s", status, p.lastRaw)
	}
	p.cookie, p.csrf = cookies[0], view["csrf_token"].(string)
}

// tus sends a request of the upload protocol and answers its response headers.
func (p *person) tus(method, path, body string, headers map[string]string, want int) http.Header {
	p.t.Helper()
	req, err := http.NewRequestWithContext(p.t.Context(), method, p.url+path, strings.NewReader(body))
	if err != nil {
		p.t.Fatal(err)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != want {
		p.t.Fatalf("%s %s = %d, want %d", method, path, res.StatusCode, want)
	}
	return res.Header
}

// F-MED-02, F-USR-01: a library's metadata is served to the people who run the site, not to a public read
// token, which does not list libraries either.
func noMetadataForTheFrontEnd(t *testing.T, p *person, id string, bearer map[string]string) {
	t.Helper()
	handle := "press" + strconv.FormatInt(time.Now().UnixNano(), 36)
	p.admin(http.MethodPost, "/asset-libraries", `{"handle": "`+handle+`", "name": "Press", "fields": [{"key": "agency", "type": "text"}]}`, http.StatusCreated)
	p.admin(http.MethodPatch, "/assets/"+id, `{"library": "`+handle+`", "data": {"agency": "Wire"}}`, http.StatusOK)
	if status, _, _ := p.send(http.MethodGet, "/api/v1/assets/"+id, "", bearer); status != http.StatusOK || strings.Contains(p.lastRaw, "Wire") {
		t.Errorf("a public read token got %d %s", status, p.lastRaw)
	}
	if status, _, _ := p.send(http.MethodGet, "/api/v1/asset-libraries", "", bearer); status != http.StatusForbidden {
		t.Errorf("a public read token lists the libraries: %d", status)
	}
}

// publicToken makes a public read token, as the holder of secret would.
func publicToken(t *testing.T, db *database.Pool, secret string) string {
	t.Helper()
	store := authpg.NewStore(db)
	permissions := permission.NewService(store)
	tokens := auth.NewService(store, permissions)
	owner, err := tokens.Authenticate(t.Context(), secret, netip.MustParseAddr("127.0.0.1"))
	if err != nil {
		t.Fatal(err)
	}
	set, err := permissions.For(t.Context(), owner.UserID())
	if err != nil {
		t.Fatal(err)
	}
	// Only a signed-in person creates tokens, not the holder of one.
	_, public, err := tokens.CreateToken(t.Context(), auth.UserPrincipal(owner.UserID(), set), auth.NewToken{Kind: auth.PublicRead, Name: "front", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	return public.Reveal()
}

// Spec: F-CONT-04, F-CONT-08, F-MED-06: a file a media field holds is used, so it is not deleted
// without saying so.
func heldByAField(t *testing.T, p *person, id string) {
	t.Helper()
	handle := "covers" + strconv.FormatInt(time.Now().UnixNano(), 36)
	p.admin(http.MethodPost, "/collections", `{"handle": "`+handle+`", "name": "Covers", "model": {"blueprints": [{"key": "default",
		"fields": [{"key": "cover", "type": "media", "accept": "image"}]}]}}`, http.StatusCreated)
	entries := "/collections/" + handle + "/entries"
	p.admin(http.MethodPost, entries, `{"slug": "gone", "data": {"cover": "00000000-0000-0000-0000-000000000000"}}`, http.StatusUnprocessableEntity)
	entry := p.admin(http.MethodPost, entries, `{"slug": "cover", "data": {"cover": "`+id+`"}}`, http.StatusCreated)
	p.admin(http.MethodDelete, "/assets/"+id, "", http.StatusConflict)
	p.admin(http.MethodDelete, entries+"/"+entry["id"].(string), "", http.StatusNoContent)
}

// F-MED-06: the server looks for ending rights as long as it runs, from its start.
func TestRightsAlertsAreATick(t *testing.T) {
	library, err := media.NewService(media.NewMemoryRepository(), nil, media.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	core := modules.New()
	core.MediaRights.Library = library
	host, err := extension.NewHost(extension.Config{Core: core.List()})
	if err != nil {
		t.Fatal(err)
	}
	tick := host.Ticks()[0]
	if tick.Every != media.AlertInterval || !tick.Immediately || tick.Run(t.Context()) != nil {
		t.Errorf("tick = %+v", tick)
	}
}
