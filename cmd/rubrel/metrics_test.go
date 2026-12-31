package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/metrics"
	"github.com/rubrel/rubrel/core/server"
)

const metricsToken = "metrics-token-of-thirty-two-chars"

// Spec: ADR 0101: metrics are off by default, and an address others can reach needs a token, which no message repeats.
func TestTheMetricsSettings(t *testing.T) {
	for _, c := range []struct {
		addr, token string
		ok          bool
	}{
		{"", "", true}, {"127.0.0.1:9464", "", true}, {"[::1]:9464", "", true}, {"localhost:9464", "", true},
		{"0.0.0.0:9464", metricsToken, true}, {"0.0.0.0:9464", "", false}, {":9464", "", false}, {"10.0.0.1:9464", "", false},
		{"metrics.example.org:9464", "", false}, {"9464", metricsToken, false}, {"0.0.0.0:9464", "hidden", false},
	} {
		vars := map[string]string{metricsAddrEnv: c.addr, metricsTokenEnv: c.token, databaseURLEnv: "postgres://localhost/x"}
		err := checkConfig(env(vars))
		if (err == nil) != c.ok || err != nil && strings.Contains(err.Error(), "hidden") {
			t.Errorf("%q with a token of %d characters: %v", c.addr, len(c.token), err)
		}
	}
	cfg := &server.Config{}
	stop, err := startMetrics(t.Context(), env(nil), cfg, nil)
	if err != nil || cfg.Metrics != nil {
		t.Fatalf("unset: %v, %v", cfg.Metrics, err)
	}
	stop()
}

// freeAddr is a loopback address nobody listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

// Spec: ADR 0101: `rubrel serve` answers its metrics on their own address, to who holds the token, and not on the site's.
func TestServeAnswersItsMetrics(t *testing.T) {
	addr, side := freeAddr(t), freeAddr(t)
	vars := map[string]string{databaseURLEnv: testDatabaseURL(t), addrEnv: addr, metricsAddrEnv: side, metricsTokenEnv: metricsToken}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- run(ctx, []string{"serve"}, env(vars), nil) }()
	waitFor(t, func() bool { return get(t, "http://"+addr+"/ready") == http.StatusOK })
	if code := get(t, "http://"+addr+metrics.Path); code == http.StatusOK {
		t.Error("the site's address answers the metrics")
	}
	if code := get(t, "http://"+side+metrics.Path); code != http.StatusUnauthorized {
		t.Errorf("without the token = %d", code)
	}
	var body string
	waitFor(t, func() bool { // the first run of a task
		body = readMetrics(t, side)
		return strings.Contains(body, `rubrel_task_runs_total{task="publish-due",result="ok"}`)
	})
	for _, want := range []string{"rubrel_build_info{version=", `rubrel_http_requests_total{method="GET",route=`, "rubrel_page_cache_items 0",
		"rubrel_database_up 1", "rubrel_webhook_deliveries_waiting 0", `rubrel_database_connections{state="idle"}`, "rubrel_memory_held_bytes "} {
		if !strings.Contains(body, want) {
			t.Errorf("no %s in\n%s", want, body)
		}
	}
	// The same address twice cannot be listened on: the server says so and does not start.
	vars[addrEnv] = freeAddr(t)
	if err := run(ctx, []string{"serve"}, env(vars), nil); err == nil || !strings.Contains(err.Error(), metricsAddrEnv) {
		t.Errorf("an address in use = %v", err)
	}
	stop()
	if err := <-done; err != nil {
		t.Errorf("serve = %v", err)
	}
	if code := get(t, "http://"+side+metrics.Path); code != 0 {
		t.Errorf("after the stop = %d", code)
	}
}

func readMetrics(t *testing.T, addr string) string {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+metrics.Path, nil)
	req.Header.Set("Authorization", "Bearer "+metricsToken)
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req) // the test's own server, on loopback
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("%d, %v", res.StatusCode, err)
	}
	return string(body)
}

// Spec: ADR 0101: a task that fails or panics is counted as failed, and what it did is unchanged.
func TestTasksAreCounted(t *testing.T) {
	var registry metrics.Registry
	broken := errors.New("broken")
	ticks := []foundation.Tick{
		{Name: "good", Run: func(context.Context) error { return nil }},
		{Name: "bad", Run: func(context.Context) error { return broken }},
		{Name: "worse", Run: func(context.Context) error { panic("worse") }},
	}
	countTasks(&registry, ticks)
	if err := ticks[0].Run(t.Context()); err != nil {
		t.Error(err)
	}
	if err := ticks[1].Run(t.Context()); !errors.Is(err, broken) {
		t.Errorf("the error became %v", err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic was swallowed")
			}
		}()
		_ = ticks[2].Run(t.Context())
	}()
	expect(t, &registry, `runs_total{task="good",result="ok"} 1`, `runs_total{task="bad",result="failed"} 1`, `runs_total{task="worse",result="failed"} 1`)
}

func expect(t *testing.T, r *metrics.Registry, want ...string) {
	t.Helper()
	var b strings.Builder
	if err := r.Write(t.Context(), &b); err != nil {
		t.Fatal(err)
	}
	for _, line := range want {
		if !strings.Contains(b.String(), line) {
			t.Errorf("no %s in\n%s", line, b.String())
		}
	}
}

// Spec: ADR 0101: metrics are read when a part is down, and say so.
func TestMetricsSayWhatIsDown(t *testing.T) {
	db, err := openDatabase(t.Context(), env(map[string]string{databaseURLEnv: testDatabaseURL(t)}))
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	var registry metrics.Registry
	registry.Collect(collectDatabase(db))
	registry.Collect(collectPages(server.Config{Checks: map[string]func(context.Context) string{
		"valkey": func(context.Context) string { return "degraded" }}}))
	expect(t, &registry, "rubrel_database_up 0", `rubrel_component_up{component="valkey"} 0`)
}
