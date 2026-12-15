package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/media/public"
	"github.com/rubrel/rubrel/core/media/s3store"
	"github.com/rubrel/rubrel/core/media/s3store/s3test"
	"github.com/rubrel/rubrel/core/media/tus"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: F-MED-01, ADR 0083, ADR 0049: with a bucket, the originals and the renditions are in it, the
// server answers for them, and the bucket needs no public access.

func s3Env(cfg s3store.Config, dir string) map[string]string {
	return map[string]string{
		mediaDirEnv: dir, s3EndpointEnv: cfg.Endpoint, s3BucketEnv: cfg.Bucket, s3PrefixEnv: cfg.Prefix, s3RegionEnv: cfg.Region,
		s3AccessKeyEnv: cfg.AccessKey, s3SecretKeyEnv: cfg.SecretKey,
	}
}

// bucketView lists what the server keeps in the bucket, as an administrator of the bucket sees it.
type bucketView struct {
	admin  *minio.Client
	bucket string
}

func newBucketView(t *testing.T, cfg s3store.Config) bucketView {
	t.Helper()
	admin, err := minio.New(strings.TrimPrefix(cfg.Endpoint, "http://"), &minio.Options{Creds: credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, "")})
	if err != nil {
		t.Fatal(err)
	}
	return bucketView{admin, cfg.Bucket}
}

func (b bucketView) keys() []string {
	var out []string
	for o := range b.admin.ListObjects(context.Background(), b.bucket, minio.ListObjectsOptions{Recursive: true}) {
		out = append(out, o.Key)
	}
	return out
}

// count returns how many objects have a key that starts with prefix.
func (b bucketView) count(prefix string) int {
	n := 0
	for _, k := range b.keys() {
		if strings.HasPrefix(k, prefix) {
			n++
		}
	}
	return n
}

// uploadFile sends a file the way the admin does, resumable, and returns the id of its asset.
func uploadFile(p *person, name string, body []byte) string {
	p.t.Helper()
	headers := map[string]string{"Cookie": p.cookie.Name + "=" + p.cookie.Value, "X-CSRF-Token": p.csrf, "Tus-Resumable": "1.0.0",
		"Upload-Length": strconv.Itoa(len(body)), "Upload-Metadata": "filename " + base64.StdEncoding.EncodeToString([]byte(name))}
	location := p.tus(http.MethodPost, server.UploadPath, "", headers, http.StatusCreated).Get("Location")
	delete(headers, "Upload-Length")
	headers["Upload-Offset"], headers["Content-Type"] = "0", "application/offset+octet-stream"
	return p.tus(http.MethodPatch, location[strings.Index(location, server.UploadPath):], string(body), headers, http.StatusNoContent).Get(tus.AssetHeader)
}

// bucketSite assembles a server on the bucket and signs an administrator in.
func bucketSite(t *testing.T, bucket s3store.Config) (*person, string) {
	t.Helper()
	databaseURL := testDatabaseURL(t)
	db, err := openDatabase(t.Context(), env(map[string]string{databaseURLEnv: databaseURL}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	cfg, closeSite, err := assemble(t.Context(), env(s3Env(bucket, t.TempDir())), db, "key", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeSite)
	site := httptest.NewServer(server.Handler(cfg))
	t.Cleanup(site.Close)
	var printed bytes.Buffer
	if err := createAdmin(t.Context(), []string{"bucket-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "@example.com"}, env(map[string]string{databaseURLEnv: databaseURL}), &printed); err != nil {
		t.Fatal(err)
	}
	p := &person{t: t, url: site.URL, token: strings.TrimSpace(printed.String())}
	p.signInWithoutTheme()
	return p, site.URL
}

func TestMediaInABucket(t *testing.T) {
	bucket := s3test.Config(t)
	bucket.Prefix = "site/"
	p, siteURL := bucketSite(t, bucket)
	view := newBucketView(t, bucket)

	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	imageID := uploadFile(p, "dot.png", picture.Bytes())
	document := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("0123456789"), 5000)...)
	documentID := uploadFile(p, "manual.pdf", document)

	// What the server holds is in the bucket, under the site's prefix, and nowhere on the disk.
	if got := view.count("site/originals/"); got != 2 || len(view.keys()) != 2 {
		t.Fatalf("%d originals in the bucket, want 2, and nothing else: %v", got, view.keys())
	}

	// A rendition is made once and kept in the bucket.
	thumbnail := p.admin(http.MethodGet, "/assets/"+imageID, "", http.StatusOK)["thumbnail_url"].(string)
	p.page(thumbnail, http.StatusOK)
	if got := view.count("site/" + public.CacheDir(imageID) + "/"); got != 1 {
		t.Fatalf("%d renditions kept in the bucket: %v", got, view.keys())
	}

	// A file that is no image is served by the server, in ranges, with the headers that make it safe.
	file := "/media/" + documentID + "/" + media.FileRendition + "/manual.pdf"
	status, _, _ := p.send(http.MethodGet, file, "", map[string]string{"Range": "bytes=100-199"})
	if status != http.StatusPartialContent || p.lastRaw != string(document[100:200]) {
		t.Fatalf("a range of the file = %d, %d bytes", status, len(p.lastRaw))
	}
	checkSafeFile(t, siteURL+file)

	// The files go with their asset, renditions included.
	p.admin(http.MethodDelete, "/assets/"+imageID, "", http.StatusNoContent)
	p.admin(http.MethodDelete, "/assets/"+documentID, "", http.StatusNoContent)
	p.page(thumbnail, http.StatusNotFound)
	if left := view.keys(); len(left) != 0 {
		t.Errorf("the bucket keeps %v after the files were deleted", left)
	}
	if status, _, _ := p.send(http.MethodGet, "/ready", "", nil); status != http.StatusOK || !strings.Contains(p.lastRaw, `"storage":"ok"`) {
		t.Errorf("/ready = %d %s", status, p.lastRaw)
	}
}

// checkSafeFile reads a file of the library and checks the headers that keep it from running.
func checkSafeFile(t *testing.T, url string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	for header, want := range map[string]string{"X-Content-Type-Options": "nosniff", "Content-Security-Policy": "default-src 'none'; sandbox",
		"Content-Type": "application/pdf", "Content-Disposition": `attachment; filename=manual.pdf`} {
		if got := res.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestBucketConfigurationIsCheckedAtStart(t *testing.T) {
	good := s3test.Config(t)
	dir := t.TempDir()
	db, err := openDatabase(t.Context(), env(map[string]string{databaseURLEnv: testDatabaseURL(t)}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for name, change := range map[string]func(map[string]string){
		"a bucket without the directory": func(v map[string]string) { delete(v, mediaDirEnv) },
		"half of the variables":          func(v map[string]string) { delete(v, s3SecretKeyEnv) },
		"a bad endpoint":                 func(v map[string]string) { v[s3EndpointEnv] = "minio:9000" },
		"a bucket that does not exist":   func(v map[string]string) { v[s3BucketEnv] = "rubrel-not-there-at-all" },
		"a wrong secret":                 func(v map[string]string) { v[s3SecretKeyEnv] = "not-the-secret-at-all" },
	} {
		vars := s3Env(good, dir)
		change(vars)
		_, closeSite, err := assemble(t.Context(), env(vars), db, "key", false)
		if err == nil {
			closeSite()
			t.Errorf("%s: assembled", name)
			continue
		}
		if !strings.Contains(err.Error(), "RUBREL_") || strings.Contains(err.Error(), good.SecretKey) || strings.Contains(err.Error(), "not-the-secret-at-all") {
			t.Errorf("%s: %q does not name the variable, or shows a secret", name, err)
		}
	}
}
