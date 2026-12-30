package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/auth/sso"
	"github.com/rubrel/rubrel/core/server"
)

// Spec: ADR 0083: the configuration is read whole at start and every mistake is reported at once, by the
// variable and without a secret; the process logs structured lines and stops gracefully.

func TestCheckReportsEveryMistakeAtOnce(t *testing.T) {
	vars := map[string]string{
		addrEnv: "nowhere", databaseURLEnv: "mysql://user:" + "hunter2" + "@host/db", valkeyURLEnv: "http://cache", trustedProxiesEnv: "private",
		mediaDirEnv: "x", s3BucketEnv: "b", searchRateEnv: "fast", siteURLEnv: "example.com", webauthnOriginEnv: "cms",
		processesEnv: "0", queueEnv: "many", engineEnv: "fancy", mcpEnv: "yes", logFormatEnv: "xml", logLevelEnv: "loud",
		drainDelayEnv: "soon", shutdownTimeoutEnv: "1h", accessLogEnv: "maybe", unauthenticatedEnv: "sure", "RUBREL_OUTBOUND_PORTS": "http",
		sso.IssuerEnv: "http://id.example.test", sso.ClientIDEnv: "rubrel",
		auditRetentionEnv: "29", importRetentionEnv: "a year", webhookRetentionEnv: "-1",
	}
	err := checkConfig(env(vars))
	if err == nil {
		t.Fatal("a configuration full of mistakes is valid")
	}
	for _, name := range []string{addrEnv, databaseURLEnv, valkeyURLEnv, trustedProxiesEnv, s3BucketEnv, searchRateEnv, siteURLEnv,
		webauthnOriginEnv, processesEnv, queueEnv, engineEnv, mcpEnv, logFormatEnv, logLevelEnv, drainDelayEnv, shutdownTimeoutEnv, accessLogEnv,
		unauthenticatedEnv, "RUBREL_OUTBOUND_PORTS", auditRetentionEnv, importRetentionEnv, webhookRetentionEnv, sso.IssuerEnv} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the report does not mention %s:\n%v", name, err)
		}
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Errorf("the report shows a secret:\n%v", err)
	}
	// A configuration that works is valid, and the server refuses to start on the other.
	good := map[string]string{databaseURLEnv: "postgres://db.example:5432/rubrel?sslmode=disable", valkeyURLEnv: "valkey://cache:6379",
		trustedProxiesEnv: "10.0.0.0/8", logFormatEnv: "json", logLevelEnv: "debug", drainDelayEnv: "5s", accessLogEnv: "off",
		auditRetentionEnv: "0", importRetentionEnv: "30"}
	if err := checkConfig(env(good)); err != nil {
		t.Fatalf("a good configuration: %v", err)
	}
	if err := run(t.Context(), []string{"serve"}, env(vars), io.Discard); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Errorf("serve on a bad configuration = %v", err)
	}
	for name, vars := range map[string]map[string]string{
		"no engine without theme": {databaseURLEnv: good[databaseURLEnv], engineEnv: "templ"},
		"a socket URL":            {databaseURLEnv: "postgres:///rubrel?host=/var/run/postgresql"},
	} {
		if err := checkConfig(env(vars)); (err != nil) == (name == "a socket URL") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheCheckCommand(t *testing.T) {
	var out bytes.Buffer
	good := map[string]string{databaseURLEnv: "postgres://db.example/rubrel"}
	if err := run(t.Context(), []string{"check"}, env(good), &out); err != nil || !strings.Contains(out.String(), "valid") {
		t.Fatalf("check = %v %q", err, out.String())
	}
	if err := run(t.Context(), []string{"check"}, env(nil), io.Discard); err == nil || !strings.Contains(err.Error(), databaseURLEnv) {
		t.Errorf("check without a database = %v", err)
	}
	if err := run(t.Context(), []string{"check", "now"}, env(good), io.Discard); err == nil {
		t.Error("check takes no argument")
	}
}

func TestSecretsComeFromFilesToo(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "database")
	if err := os.WriteFile(secret, []byte("postgres://db.example/rubrel\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	getenv, err := newGetenv([]string{"RUBREL_DATABASE_URL_FILE=" + secret, "RUBREL_HTTP_ADDR=direct", "RUBREL_HTTP_ADDR_FILE=" + secret, "PATH=/bin", "OTHER_FILE=" + secret, "RUBREL_EMPTY_FILE="})
	if err != nil {
		t.Fatal(err)
	}
	if getenv(databaseURLEnv) != "postgres://db.example/rubrel" {
		t.Errorf("the value of the file is %q: the trailing newline stays, or the file was not read", getenv(databaseURLEnv))
	}
	if getenv("RUBREL_HTTP_ADDR") != "direct" || getenv("PATH") != "/bin" || getenv("OTHER") != "" || getenv("RUBREL_EMPTY") != "" {
		t.Error("a variable that is set wins over its file; only RUBREL_ variables are read from files")
	}
	_, err = newGetenv([]string{"RUBREL_DATABASE_URL_FILE=" + filepath.Join(dir, "missing")})
	if err == nil || !strings.Contains(err.Error(), "RUBREL_DATABASE_URL_FILE") {
		t.Errorf("a missing file = %v", err)
	}
}

func TestLogsAreStructured(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	var out bytes.Buffer
	setupLogging(env(map[string]string{logFormatEnv: "json"}), &out)
	slog.Info("hello", "k", "v")
	slog.Debug("not shown at the default level")
	if !strings.HasPrefix(out.String(), `{"time":`) || !strings.Contains(out.String(), `"msg":"hello"`) || strings.Contains(out.String(), "not shown") {
		t.Errorf("json log: %q", out.String())
	}
	out.Reset()
	setupLogging(env(map[string]string{logFormatEnv: "text", logLevelEnv: "debug"}), &out)
	slog.Debug("shown")
	if !strings.Contains(out.String(), "level=DEBUG msg=shown") {
		t.Errorf("text log at debug: %q", out.String())
	}
	// Mistakes fall back to the defaults, and are reported by the check.
	out.Reset()
	setupLogging(env(map[string]string{logFormatEnv: "xml", logLevelEnv: "loud"}), &out)
	slog.Info("still readable")
	if !strings.HasPrefix(out.String(), "{") {
		t.Errorf("a bad format: %q", out.String())
	}
	if format, _, err := logSettings(env(nil)); err != nil || (format != "json" && format != "text") {
		t.Errorf("the default format is %q, %v", format, err)
	}
}

func TestHealthAsksTheServerHere(t *testing.T) {
	site := httptest.NewServer(server.Handler(server.Config{Lifecycle: &server.Lifecycle{}, Checks: nil}))
	t.Cleanup(site.Close)
	addr := strings.TrimPrefix(site.URL, "http://")
	if err := run(t.Context(), []string{"health"}, env(map[string]string{addrEnv: addr}), io.Discard); err != nil {
		t.Fatalf("health = %v", err)
	}
	if err := run(t.Context(), []string{"health", "ready"}, env(map[string]string{addrEnv: addr}), io.Discard); err != nil {
		t.Fatalf("health ready = %v", err)
	}
	if err := run(t.Context(), []string{"health", "other"}, env(map[string]string{addrEnv: addr}), io.Discard); err == nil {
		t.Error("an unknown argument is accepted")
	}
	if err := run(t.Context(), []string{"health"}, env(map[string]string{addrEnv: "127.0.0.1:1"}), io.Discard); err == nil {
		t.Error("nobody listens, and the health check passes")
	}
}

// A stop signal ends a server that is serving: what main does with SIGTERM.
func TestServeStopsOnSIGTERMAndDrains(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	vars := map[string]string{databaseURLEnv: testDatabaseURL(t), addrEnv: addr, drainDelayEnv: "400ms", shutdownTimeoutEnv: "5s"}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"serve"}, env(vars), nil) }()
	waitFor(t, func() bool { return get(t, "http://"+addr+"/ready") == http.StatusOK })
	if code := get(t, "http://"+addr+"/health"); code != http.StatusOK {
		t.Fatalf("/health = %d", code)
	}
	stop()
	waitFor(t, func() bool { return get(t, "http://"+addr+"/ready") == http.StatusServiceUnavailable })
	if code := get(t, "http://"+addr+"/health"); code != http.StatusOK {
		t.Errorf("/health while draining = %d", code)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not return")
	}
}

func get(t *testing.T, url string) int {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	res, err := (&http.Client{Timeout: time.Second}).Do(req) // the test's own server, on loopback
	if err != nil {
		return 0
	}
	_ = res.Body.Close()
	return res.StatusCode
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if condition() {
			return
		}
	}
	t.Fatal("the condition never held")
}
