package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/api"
)

// The server's middleware (ADR 0011, ADR 0012, ADR 0013): headers, request IDs, unknown routes, panics and the
// authentication seam.
// The API itself is tested end to end in core/api.

func serve(h http.Handler, method, target string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if len(header) == 2 {
		req.Header.Set(header[0], header[1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestUnknownRoutesAreProblems(t *testing.T) {
	h := Handler(Config{})
	for _, target := range []string{"/", "/api/v1/nowhere"} {
		rec := serve(h, http.MethodGet, target)
		if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "application/problem+json" ||
			!strings.Contains(rec.Body.String(), `"code":"not_found"`) || rec.Header().Get(api.RequestIDHeader) == "" {
			t.Fatalf("GET %s = %d %v %s, want a 404 problem with a request ID", target, rec.Code, rec.Header(), rec.Body)
		}
	}
	if rec := serve(h, http.MethodPost, "/api/v1/collections/x"); rec.Code != http.StatusNotFound {
		t.Fatalf("wrong method = %d, want 404 (ADR 0011 has no 405)", rec.Code)
	}
	if rec := serve(h, http.MethodGet, "/api/v1/collections"); rec.Header().Get("Cache-Control") != "private, no-store" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Code != http.StatusUnauthorized {
		t.Fatalf("headers %v (%d), want no shared caching, nosniff, and a 401 without an authorizer", rec.Header(), rec.Code)
	}
}

// The authentication seam runs before every route, and a panic is a 500 problem that says nothing
// about its cause.
func TestAuthenticationSeamAndPanics(t *testing.T) {
	var seen []string
	authenticate := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = append(seen, r.URL.Path)
			if r.Header.Get("X-Panic") != "" {
				panic("boom: secret detail")
			}
			next.ServeHTTP(w, r)
		})
	}
	h := Handler(Config{Authenticate: authenticate})
	serve(h, http.MethodGet, "/api/v1/collections")
	rec := serve(h, http.MethodGet, "/api/v1/collections", "X-Panic", "1")
	if len(seen) != 2 || rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") ||
		!strings.Contains(rec.Body.String(), `"code":"internal_error"`) {
		t.Fatalf("seen %v; panic response %d %s, want a 500 problem without the panic value", seen, rec.Code, rec.Body)
	}
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Fatal("http.ErrAbortHandler was swallowed")
		}
	}()
	recovering(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestServeShutsDownWhenTheContextEnds(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, listener, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	}()
	client := &http.Client{} // the test's own server on a loopback address
	res, err := client.Get("http://" + listener.Addr().String() + "/")
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("GET = %v, %v", res, err)
	}
	_ = res.Body.Close()
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Serve() = %v, want nil after a graceful shutdown", err)
	}
	if err := Serve(t.Context(), listener, http.NotFoundHandler()); err == nil {
		t.Fatal("Serve() on a closed listener = nil, want an error")
	}
}

// The theme's pages answer every path outside the API, without authentication; the API keeps its
// problems (rendering plan, milestone 6, ADR 0038).
func TestSiteServesPathsOutsideTheAPI(t *testing.T) {
	var authenticated []string
	authenticate := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authenticated = append(authenticated, r.URL.Path)
			next.ServeHTTP(w, r)
		})
	}
	var pages []string
	site := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages = append(pages, r.URL.Path)
		_, _ = io.WriteString(w, "page")
	})
	h := Handler(Config{Authenticate: authenticate, Site: site})
	for _, target := range []string{"/", "/blog/hello", "/api", "/api/v10"} {
		if rec := serve(h, http.MethodGet, target); rec.Body.String() != "page" || pages[len(pages)-1] != target || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("GET %s = %d %s", target, rec.Code, rec.Body)
		}
	}
	for _, target := range []string{"/api/v1", "/api/v1/nowhere"} {
		if rec := serve(h, http.MethodGet, target); rec.Header().Get("Content-Type") != "application/problem+json" {
			t.Errorf("GET %s = %d %s, want an API problem", target, rec.Code, rec.Body)
		}
	}
	if len(authenticated) != 2 {
		t.Errorf("only API requests are authenticated: %v", authenticated)
	}
}

// /ready answers outside authentication and ahead of the site, and tells degraded from down.
func TestReadyReportsTheChecks(t *testing.T) {
	result := "ok"
	site := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	auth := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	}
	h := Handler(Config{Site: site, Authenticate: auth, Checks: map[string]func(context.Context) string{
		"renderer": func(context.Context) string { return result },
		"always":   func(context.Context) string { return "ok" },
	}})
	for r, want := range map[string]struct {
		code   int
		status string
	}{"ok": {200, "ok"}, "degraded": {200, "degraded"}, "down": {503, "down"}, "weird": {503, "down"}} {
		result = r
		rec := serve(h, http.MethodGet, "/ready")
		if rec.Code != want.code || !strings.Contains(rec.Body.String(), `"status":"`+want.status+`"`) || !strings.Contains(rec.Body.String(), `"renderer":"`+r+`"`) {
			t.Errorf("%s: %d %s", r, rec.Code, rec.Body)
		}
	}
	if rec := serve(Handler(Config{}), http.MethodGet, "/ready"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Errorf("no checks: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, http.MethodPost, "/ready"); rec.Code != http.StatusTeapot {
		t.Errorf("only GET and HEAD: %d", rec.Code)
	}
}

// /preview/<token> reaches the preview handler without authentication; everything else is untouched.
func TestPreviewPagesAreReachedByTheirTokenAlone(t *testing.T) {
	authenticated := 0
	authenticate := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authenticated++
			next.ServeHTTP(w, r)
		})
	}
	preview := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "draft") })
	site := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "page") })
	h := Handler(Config{Authenticate: authenticate, Site: site, Preview: preview})
	if rec := serve(h, http.MethodGet, "/preview/abc.def"); rec.Body.String() != "draft" || authenticated != 0 {
		t.Errorf("%d %s, %d authenticated", rec.Code, rec.Body, authenticated)
	}
	if rec := serve(h, http.MethodGet, "/blog/x"); rec.Body.String() != "page" {
		t.Errorf("%s", rec.Body)
	}
	if rec := serve(h, http.MethodGet, "/api/v1/nowhere"); authenticated != 1 || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("the API stays authenticated: %d", authenticated)
	}
}

// ADR 0046: the admin is served at /admin, ahead of the site; the API keeps its own routes.
func TestAdminIsServedAheadOfTheSite(t *testing.T) {
	name := func(s string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(s)) })
	}
	h := Handler(Config{Site: name("site"), Admin: name("admin")})
	for path, want := range map[string]string{"/admin": "admin", "/admin/assets/a.js": "admin", "/administration": "site", "/": "site"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if rec.Body.String() != want {
			t.Errorf("%s = %q, want %q", path, rec.Body, want)
		}
	}
}

// F-SEO-01, ADR-0051: every response carries the security headers; HSTS only on an https site.
func TestSecurityHeaders(t *testing.T) {
	for https, want := range map[bool]string{true: "max-age=31536000", false: ""} {
		h := serve(Handler(Config{HTTPS: https, Site: http.NotFoundHandler()}), http.MethodGet, "/x").Header()
		if h.Get("Strict-Transport-Security") != want || h.Get("X-Frame-Options") != "SAMEORIGIN" || h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("Cross-Origin-Opener-Policy") != "same-origin" || !strings.Contains(h.Get("Permissions-Policy"), "camera=()") {
			t.Errorf("https %v: %v", https, h)
		}
	}
}
