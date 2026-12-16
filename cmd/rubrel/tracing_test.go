package main

import (
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/outbound"
)

// ADR 0087: tracing is off unless RUBREL_TRACING_ENDPOINT says where to, whatever OTEL_* says, and a
// setting that cannot work is refused at start without being repeated.
func TestTheTracingEndpoint(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://elsewhere.example")
	if tracing, err := readTracing(env(nil)); tracing != nil || err != nil {
		t.Fatalf("unset = %v, %v", tracing, err)
	}
	for raw, want := range map[string]string{
		"https://collector.example":           "https://collector.example/v1/traces",
		"https://collector.example/otlp/":     "https://collector.example/otlp/v1/traces",
		"https://collector.example/v1/traces": "https://collector.example/v1/traces",
	} {
		tracing, err := readTracing(env(map[string]string{tracingEndpointEnv: raw}))
		if err != nil || tracing.Endpoint != want {
			t.Errorf("%s = %+v, %v; want %s", raw, tracing, err, want)
		}
	}
	for _, raw := range []string{
		"collector.example:4318", "ftp://hidden.example", "https://hidden@collector.example", "https://collector.example?key=hidden",
		"https://collector.example#hidden", "http://127.0.0.1", "https://collector.example:4318", "https://%zz",
	} {
		vars := map[string]string{tracingEndpointEnv: raw, databaseURLEnv: "postgres://localhost/x"}
		err := checkConfig(env(vars))
		if err == nil || !strings.Contains(err.Error(), tracingEndpointEnv) || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%s: %v", raw, err)
		}
	}
	allowed := map[string]string{tracingEndpointEnv: "http://127.0.0.1:4318",
		outbound.NetworksEnv: "127.0.0.0/8", outbound.PortsEnv: "4318"}
	if _, err := readTracing(env(allowed)); err != nil {
		t.Errorf("a collector the operator allows: %v", err)
	}
}
