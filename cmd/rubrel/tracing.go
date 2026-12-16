package main

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/outbound"
)

// tracingEndpointEnv is the base URL of an OpenTelemetry collector that takes OTLP over HTTP, such as
// https://collector.example.org, to which /v1/traces is added (ADR 0087). Unset, nothing is traced.
const tracingEndpointEnv = "RUBREL_TRACING_ENDPOINT"

const tracesPath = "/v1/traces"

// readTracing reads where traces are sent, nil when nowhere. No mistake repeats the value.
func readTracing(getenv func(string) string) (*foundation.Tracing, error) {
	raw := getenv(tracingEndpointEnv)
	if raw == "" {
		return nil, nil
	}
	endpoint, err := tracesURL(raw)
	if err != nil {
		return nil, err
	}
	policy, err := outbound.PolicyFromEnv(getenv)
	if err != nil {
		return nil, err
	}
	client := outbound.New(outbound.Traces(policy))
	if _, err := client.Check(endpoint); err != nil {
		return nil, fmt.Errorf("%s is refused by the policy of outgoing requests (%s, %s and %s widen it): %w",
			tracingEndpointEnv, outbound.NetworksEnv, outbound.PortsEnv, outbound.HostsEnv, err)
	}
	return &foundation.Tracing{Endpoint: endpoint, Client: client}, nil
}

// tracesURL is where spans are sent under the base URL. It takes no query and no user: errors of the
// network quote it, so a secret has no place in it.
func tracesURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || !plainHTTP(u) {
		return "", fmt.Errorf("%s must be an http or https URL without user or query, such as https://collector.example.org", tracingEndpointEnv)
	}
	if path := strings.TrimRight(u.Path, "/"); !strings.HasSuffix(path, tracesPath) {
		u.Path, u.RawPath = path+tracesPath, ""
	}
	return u.String(), nil
}

// plainHTTP reports whether a URL is a scheme, a host and a path, and nothing else.
func plainHTTP(u *url.URL) bool {
	web := u.Scheme == "http" || u.Scheme == "https"
	bare := u.User == nil && u.RawQuery == "" && !u.ForceQuery && u.Fragment == ""
	return web && bare && u.Host != ""
}
