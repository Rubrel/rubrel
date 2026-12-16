package server_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/server"
)

// area answers with its name and with the request as its handler received it.
func area(name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Area", name)
		w.Header().Set("X-Received", fmt.Sprintf("%s %s host=%s from=%s forwarded=%q body=%d",
			r.Method, r.URL.String(), r.Host, r.RemoteAddr, r.Header.Get("X-Forwarded-For"), len(body)))
	})
}

func everyArea(t *testing.T, proxies string) http.Handler {
	t.Helper()
	trusted, err := server.ParseTrustedProxies(proxies)
	if err != nil {
		t.Fatal(err)
	}
	return server.Handler(server.Config{
		Site: area("site"), Admin: area("admin"), Preview: area("preview"), MCP: area("mcp"),
		Media:          &server.Library{Uploads: area("uploads"), Files: area("media")},
		Authenticate:   func(http.Handler) http.Handler { return area("api") },
		TrustedProxies: trusted,
	})
}

// wantArea is the rule of the areas, on the path as it was sent.
func wantArea(method, path string) string {
	probe := method == http.MethodGet || method == http.MethodHead
	switch {
	case probe && path == "/health", probe && path == "/ready":
		return ""
	case path == "/mcp":
		return "mcp"
	case strings.HasPrefix(path, "/media/"):
		return "media"
	case path == "/admin", strings.HasPrefix(path, "/admin/"):
		return "admin"
	case strings.HasPrefix(path, "/preview/"):
		return "preview"
	case path == "/api/v1", strings.HasPrefix(path, "/api/v1/"):
		return "api"
	}
	return "site"
}

// TestEveryPathReachesItsAreaAsItWasSent: the router picks the area by the path as sent (no redirect, no
// cleaning, no trailing slash dropped), and the area receives the request unchanged.
func TestEveryPathReachesItsAreaAsItWasSent(t *testing.T) {
	h := everyArea(t, "")
	paths := []string{
		"/", "/a", "/a/", "//a", "/a//b", "/a/../b", "/./a", "/a/.", "/%2e%2e/a", "/a%20b", "/%7Bx%7D", "/x?q=1&q=2",
		"/api", "/api/", "/api/v1", "/api/v1/", "/api/v1/collections", "/api/v1/collections/", "/api/v1//x",
		"//api/v1/x", "/api/v1/../x", "/x/../api/v1/y", "/api%2Fv1/x", "/api/v1%2Fx", "/api/v2/x",
		"/api/v1/uploads", "/api/v1/uploads/", "/api/v1/uploads/abc", "/api/v1/auth/x", "/api/v1/admin/users",
		"/admin", "/admin/", "/admin/x", "/admin/x/", "//admin", "/admin/../x", "/Admin", "/administrator",
		"/preview", "/preview/", "/preview/token", "/preview/a/b/", "/previews",
		"/media", "/media/", "/media/a.jpg", "/media/%2e%2e/x", "/mediathek",
		"/mcp", "/mcp/", "/mcp/x", "/health", "/health/", "/ready", "/ready/", "/up",
		// The framework mounts its own files here unless told not to.
		"/storage", "/storage/x", "/storage/a/b", "/storage/private/local/x", "/broadcasting/auth",
	}
	methods := []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions, "PROPFIND"}
	for _, target := range paths {
		for _, method := range methods {
			req := httptest.NewRequestWithContext(t.Context(), method, "http://cms.test"+target, strings.NewReader("12345"))
			path, sent := req.URL.Path, req.URL.String()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			want := wantArea(method, path)
			if got := rec.Header().Get("X-Area"); got != want || rec.Code != http.StatusOK {
				t.Errorf("%s %s: area %q status %d, want %q 200", method, target, got, rec.Code, want)
				continue
			}
			if want == "" {
				continue
			}
			received := fmt.Sprintf("%s %s host=cms.test from=192.0.2.1:1234 forwarded=\"\" body=5", method, sent)
			if got := rec.Header().Get("X-Received"); got != received {
				t.Errorf("%s %s: received %q, want %q", method, target, got, received)
			}
		}
	}
}

// TestForwardedHeadersReachTheAreas: the framework drops them from the copy it routes, never from the
// request Rubrel reads, and only a trusted proxy is believed.
func TestForwardedHeadersReachTheAreas(t *testing.T) {
	for proxies, from := range map[string]string{"": "192.0.2.1:1234", "192.0.2.1": "203.0.113.7:0"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://cms.test/a", nil)
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		req.Header.Set("X-Forwarded-Host", "elsewhere.test")
		rec := httptest.NewRecorder()
		everyArea(t, proxies).ServeHTTP(rec, req)
		want := `GET http://cms.test/a host=cms.test from=` + from + ` forwarded="203.0.113.7" body=0`
		if got := rec.Header().Get("X-Received"); got != want {
			t.Errorf("trusting %q: received %q, want %q", proxies, got, want)
		}
	}
}

// TestBodiesAreNotLimitedByTheRouter: an upload is larger than the framework's default limits, and the
// limits are the handlers' own.
func TestBodiesAreNotLimitedByTheRouter(t *testing.T) {
	const size = 20 << 20
	for _, contentType := range []string{"application/offset+octet-stream", "multipart/form-data; boundary=b"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/v1/uploads/abc", strings.NewReader(strings.Repeat("x", size)))
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		everyArea(t, "").ServeHTTP(rec, req)
		if got := rec.Header().Get("X-Received"); !strings.HasSuffix(got, " body="+strconv.Itoa(size)) {
			t.Errorf("%s: received %q, want the whole body", contentType, got)
		}
	}
}

// TestAPanicInAnAreaIsAProblemWithTheSecurityHeaders: recovery wraps the application, the router included.
func TestAPanicInAnAreaIsAProblemWithTheSecurityHeaders(t *testing.T) {
	h := server.Handler(server.Config{Site: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))
	if rec.Code != http.StatusInternalServerError || rec.Header().Get("Content-Type") != "application/problem+json" ||
		rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" || strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}
