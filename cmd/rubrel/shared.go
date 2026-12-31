package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rubrel/rubrel/core/ratelimit"
	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/shared"
)

// Deployment behind several instances and proxies (ADR 0083).
const (
	// valkeyURLEnv is the Valkey the instances share: the page cache, the rate limits and the lockouts.
	// Unset, each instance keeps its own in memory, which is right for one instance.
	valkeyURLEnv = "RUBREL_VALKEY_URL"
	// trustedProxiesEnv lists the reverse proxies whose X-Forwarded-For is believed, as addresses and CIDR
	// blocks separated by commas. Unset, no header is: every client is the address it connects from.
	trustedProxiesEnv = "RUBREL_TRUSTED_PROXIES"
)

// sharing is where the limits and the page cache live: in this process, or in the Valkey the instances
// share.
type sharing struct {
	conn   *shared.Conn // nil without Valkey
	limits ratelimit.Store
	cache  pagecache.Store
	// trusted are the proxies in front of the instance.
	trusted server.TrustedProxies
}

// openSharing connects to Valkey when it is configured. A Valkey that is configured and cannot be reached
// stops the server: an operator who asked for shared limits does not get per-instance ones by surprise. One
// that goes away later costs speed, never correctness (ratelimit.Fallback, pagecache.Valkey).
func openSharing(ctx context.Context, getenv func(string) string) (*sharing, error) {
	trusted, err := trustedProxies(getenv)
	if err != nil {
		return nil, err
	}
	url := getenv(valkeyURLEnv)
	if url == "" {
		return &sharing{limits: ratelimit.NewMemory(nil), cache: pagecache.New(pagecache.Config{MaxBytes: pageCacheBytes()}), trusted: trusted}, nil
	}
	conn, err := shared.Open(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", valkeyURLEnv, err)
	}
	slog.Info("limits and page cache are shared through Valkey")
	return &sharing{
		conn:    conn,
		limits:  &ratelimit.Fallback{Shared: ratelimit.NewValkey(conn), Local: ratelimit.NewMemory(nil)},
		cache:   pagecache.NewValkey(conn, pagecache.ValkeyConfig{}),
		trusted: trusted,
	}, nil
}

func (s *sharing) close() {
	if s.conn != nil {
		s.conn.Close()
	}
}

// checks adds Valkey to what /ready reports: without it the instance still serves, with its own limits
// and uncached pages, so it is degraded, not down.
func (s *sharing) checks(checks map[string]func(context.Context) string) map[string]func(context.Context) string {
	if s.conn == nil {
		return checks
	}
	out := map[string]func(context.Context) string{"valkey": func(ctx context.Context) string {
		if s.conn.Ping(ctx) != nil {
			return "degraded"
		}
		return "ok"
	}}
	for name, check := range checks {
		out[name] = check
	}
	return out
}

// trustedProxies reads RUBREL_TRUSTED_PROXIES.
func trustedProxies(getenv func(string) string) (server.TrustedProxies, error) {
	proxies, err := server.ParseTrustedProxies(getenv(trustedProxiesEnv))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", trustedProxiesEnv, err)
	}
	return proxies, nil
}
