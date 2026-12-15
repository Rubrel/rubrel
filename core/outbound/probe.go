package outbound

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"
)

// Probe is the one request the server makes to itself: the health check of a container, which has no curl
// to make it (`rubrel health`). It is here because this package is where connections are opened (ADR 0077),
// and it is the opposite of the guard: it reaches loopback and nothing else. addr is the address the server
// listens on; a wildcard one ("0.0.0.0:8080", ":8080") is reached through loopback, any other that is not
// loopback is refused, so that no setting can make the probe a request to somewhere else.
func Probe(ctx context.Context, addr, path string) error {
	target, err := loopback(addr)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+target+path, nil) // nosemgrep: go-ssrf (the target is checked to be loopback by loopback())
	if err != nil {
		return err
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("%s answered %d", path, res.StatusCode)
	}
	return nil
}

// loopback turns the listening address into the one to probe.
func loopback(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("the listening address %q: %w", addr, err)
	}
	if host == "" {
		return net.JoinHostPort("127.0.0.1", port), nil
	}
	ip, err := netip.ParseAddr(host)
	switch {
	case err != nil:
		return "", fmt.Errorf("the listening address %q is not an IP address", addr)
	case ip.IsUnspecified():
		if ip.Is6() {
			return net.JoinHostPort("::1", port), nil
		}
		return net.JoinHostPort("127.0.0.1", port), nil
	case !ip.IsLoopback():
		return "", fmt.Errorf("the listening address %q is not loopback or a wildcard: the probe reaches nothing else", addr)
	}
	return net.JoinHostPort(host, port), nil
}
