package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"runtime"
	runtimemetrics "runtime/metrics"
	"time"

	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/metrics"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/version"
	webhookspg "github.com/rubrel/rubrel/core/webhooks/postgres"
)

// Metrics for Prometheus (ADR 0101, docs/MONITORING.md), on an address that serves nothing else. Unset, nothing is
// counted and nothing listens.
const (
	metricsAddrEnv = "RUBREL_METRICS_ADDR"
	// metricsTokenEnv is what the reader sends as a bearer token. An address that others can reach needs it.
	metricsTokenEnv = "RUBREL_METRICS_TOKEN" //nolint:gosec // the name of a variable, not a secret // nosemgrep: hardcoded-secret
	leastToken      = 32
	// collectTimeout bounds what is asked of the database and the other parts at each reading.
	collectTimeout = 2 * time.Second
)

// checkMetrics checks both settings and never repeats the token.
func checkMetrics(getenv func(string) string) error {
	addr, token := getenv(metricsAddrEnv), getenv(metricsTokenEnv)
	if addr == "" {
		return nil
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%s must be host:port, such as 127.0.0.1:9464, not %q", metricsAddrEnv, addr)
	}
	if token != "" && len(token) < leastToken {
		return fmt.Errorf("%s must be at least %d characters long", metricsTokenEnv, leastToken)
	}
	if ip := net.ParseIP(host); token == "" && host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("%s: others can reach %q, so it needs %s", metricsAddrEnv, addr, metricsTokenEnv)
	}
	return nil
}

// startMetrics counts what cfg serves and answers whoever reads it, until the returned function is called. It
// changes nothing when no address is configured.
func startMetrics(ctx context.Context, getenv func(string) string, cfg *server.Config, db *database.Pool) (stop func(), err error) {
	addr := getenv(metricsAddrEnv)
	if addr == "" {
		return func() {}, nil
	}
	registry := &metrics.Registry{}
	cfg.Metrics = server.NewMetrics(registry)
	countTasks(registry, cfg.Ticks)
	registry.Collect(collectProcess)
	registry.Collect(collectPages(*cfg))
	registry.Collect(collectOutbound)
	registry.Collect(collectDatabase(db))

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", metricsAddrEnv, err)
	}
	// It outlives the signal to stop, so that what happens while the server drains is seen.
	serving, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan error, 1)
	go func() { done <- server.Serve(serving, listener, registry.Handler(getenv(metricsTokenEnv))) }()
	slog.Info("serving metrics", "address", listener.Addr().String(), "path", metrics.Path)
	return func() {
		cancel()
		if err := <-done; err != nil {
			slog.Warn("metrics", "error", err)
		}
	}, nil
}

// countTasks counts the runs of each scheduled task, in place.
func countTasks(r *metrics.Registry, ticks []foundation.Tick) {
	runs := r.Counter("rubrel_task_runs_total", "Runs of a scheduled task.", "task", "result")
	seconds := r.Counter("rubrel_task_seconds_total", "Time spent in a scheduled task.", "task")
	for i := range ticks {
		name, run := ticks[i].Name, ticks[i].Run
		ticks[i].Run = func(ctx context.Context) (err error) {
			start, result := time.Now(), "failed" // unless it returns: a panic goes through
			defer func() {
				runs.Add(1, name, result)
				seconds.Add(time.Since(start).Seconds(), name)
			}()
			if err = run(ctx); err == nil {
				result = "ok"
			}
			return err
		}
	}
}

// collectProcess tells which version runs, since when, and what it holds.
func collectProcess(_ context.Context, s *metrics.Sink) {
	s.Gauge("rubrel_build_info", "Always 1; the label is the version.", 1, "version", version.String())
	s.Gauge("rubrel_start_time_seconds", "When the process started, in seconds since 1970.", float64(started.Unix()))
	s.Gauge("rubrel_goroutines", "Goroutines.", float64(runtime.NumGoroutine()))
	samples := []runtimemetrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"},
		{Name: "/memory/classes/heap/objects:bytes"}}
	runtimemetrics.Read(samples)
	s.Gauge("rubrel_memory_held_bytes", "Memory the process holds, without the Node renderer.", float64(samples[0].Value.Uint64()-samples[1].Value.Uint64()))
	s.Gauge("rubrel_memory_live_bytes", "Memory in use by objects.", float64(samples[2].Value.Uint64()))
}

var started = time.Now()

// collectPages tells the state of the page cache, and of the parts /ready reports.
func collectPages(cfg server.Config) func(context.Context, *metrics.Sink) {
	return func(ctx context.Context, s *metrics.Sink) {
		ctx, cancel := context.WithTimeout(ctx, collectTimeout)
		defer cancel()
		for name, check := range cfg.Checks {
			up := 0.0
			if check(ctx) == "ok" {
				up = 1
			}
			s.Gauge("rubrel_component_up", "1 when a part /ready reports is ok, 0 when it is degraded or down.", up, "component", name)
		}
		if cfg.PageCache == nil {
			return
		}
		stats := cfg.PageCache.Stats()
		const lookups, what = "rubrel_page_cache_lookups_total", "Pages looked up in the cache."
		s.Counter(lookups, what, float64(stats.Hits), "result", "hit")
		s.Counter(lookups, what, float64(stats.StaleHits), "result", "stale")
		s.Counter(lookups, what, float64(stats.Misses), "result", "miss")
		s.Counter("rubrel_page_renders_total", "Pages rendered to fill the cache.", float64(stats.Rebuilds))
		s.Counter("rubrel_page_render_failures_total", "Renders that failed.", float64(stats.RebuildFailures))
		s.Counter("rubrel_page_cache_purged_total", "Pages removed by a change of content.", float64(stats.Purged))
		s.Gauge("rubrel_page_cache_items", "Pages in the cache of this process; 0 with a shared cache.", float64(stats.Items))
		s.Gauge("rubrel_page_cache_bytes", "Size of the cache of this process; 0 with a shared cache.", float64(stats.Bytes))
	}
}

// collectOutbound tells how outgoing requests end, by what they are for and never by where they go.
func collectOutbound(_ context.Context, s *metrics.Sink) {
	counts := outbound.Counts()
	for _, c := range counts {
		s.Counter("rubrel_outbound_requests_total", "Requests sent by the server.", float64(c.Number), "purpose", c.Purpose, "outcome", c.Outcome)
	}
	for _, c := range counts {
		s.Counter("rubrel_outbound_seconds_total", "Time spent waiting for their answers.", c.Took.Seconds(), "purpose", c.Purpose, "outcome", c.Outcome)
	}
}

// collectDatabase tells the state of the pool and of the queue the database holds.
func collectDatabase(db *database.Pool) func(context.Context, *metrics.Sink) {
	queue := webhookspg.New(db)
	return func(ctx context.Context, s *metrics.Sink) {
		pool := db.Stat()
		const connections, what = "rubrel_database_connections", "Connections to PostgreSQL."
		s.Gauge(connections, what, float64(pool.AcquiredConns()), "state", "used")
		s.Gauge(connections, what, float64(pool.IdleConns()), "state", "idle")
		s.Gauge("rubrel_database_connections_max", "The most connections the pool opens.", float64(pool.MaxConns()))
		s.Counter("rubrel_database_waits_total", "Requests that waited for a connection.", float64(pool.EmptyAcquireCount()))

		ctx, cancel := context.WithTimeout(ctx, collectTimeout)
		defer cancel()
		waiting, late, err := queue.Backlog(ctx)
		up := 1.0
		if err != nil {
			up = 0
			if !errors.Is(err, context.Canceled) {
				slog.Warn("metrics: the database did not answer", "error", err)
			}
		}
		s.Gauge("rubrel_database_up", "1 when the database answered this reading.", up)
		if err == nil {
			s.Gauge("rubrel_webhook_deliveries_waiting", "Webhook deliveries to send, those to retry later included.", float64(waiting))
			s.Gauge("rubrel_webhook_late_seconds", "How long the oldest delivery has been due.", late.Seconds())
		}
	}
}
