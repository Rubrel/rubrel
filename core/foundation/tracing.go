package foundation

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/version"
)

// Tracing exports the framework's spans to an OpenTelemetry collector (ADR 0087). Nil in Config traces
// nothing and sends nothing.
type Tracing struct {
	// Endpoint is the full URL spans are sent to, such as https://collector.example.org/v1/traces.
	Endpoint string
	// Client is the guard the spans leave through (ADR 0077).
	Client *outbound.Client
}

// routeAttribute carries the route a handler matched within its area, for the span's name.
const routeAttribute = attribute.Key("rubrel.route")

// NameRoute tells the request's span which pattern of a handler's own router matched, such as
// "GET /api/v1/collections/{collection}". It takes a pattern, never a path: a pattern names no value.
func NameRoute(ctx context.Context, pattern string) {
	trace.SpanFromContext(ctx).SetAttributes(routeAttribute.String(pattern))
}

// exportTimeout bounds one export, retries included.
const exportTimeout = 10 * time.Second

// provider builds the tracer the framework is given. What matters is set here, so that the OTEL_* variables
// the OpenTelemetry libraries would read from the process decide neither where spans go, nor what is sent
// with them, nor which requests are kept.
func (t Tracing) provider() (*sdktrace.TracerProvider, error) {
	exporter, err := otlptracehttp.New(context.Background(),
		otlptracehttp.WithEndpointURL(t.Endpoint),
		otlptracehttp.WithHeaders(map[string]string{}),
		otlptracehttp.WithCompression(otlptracehttp.NoCompression),
		otlptracehttp.WithHTTPClient(t.Client.HTTPClient()),
		otlptracehttp.WithTimeout(exportTimeout),
	)
	if err != nil {
		return nil, err
	}
	own := resource.NewSchemaless(
		attribute.String("service.name", "rubrel"), attribute.String("service.version", version.String()))
	return sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(filtered{SpanExporter: exporter, resource: own, endpoint: t.Endpoint}),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	), nil
}

// filtered is the last thing a span goes through before it leaves: it sends what is listed here and
// nothing else, whatever the framework or a later version of it records.
type filtered struct {
	sdktrace.SpanExporter
	resource *resource.Resource
	endpoint string
}

// ExportSpans sends the spans, probes left out. A failure is logged and the spans are dropped.
func (f filtered) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	out := make([]sdktrace.ReadOnlySpan, 0, len(spans))
	for _, s := range spans {
		if !probe(s) {
			out = append(out, f.clean(s))
		}
	}
	if len(out) == 0 {
		return nil
	}
	if err := f.SpanExporter.ExportSpans(ctx, out); err != nil {
		// The URL may name a tenant of the collector in its path: it is not repeated.
		slog.Warn("traces could not be exported", "spans", len(out),
			"error", strings.ReplaceAll(err.Error(), f.endpoint, "the collector"))
	}
	return nil
}

// probe reports the span of a load balancer's question, which would drown the others.
func probe(s sdktrace.ReadOnlySpan) bool {
	return slices.ContainsFunc(s.Attributes(), func(a attribute.KeyValue) bool {
		return a.Key == "http.route" && (a.Value.AsString() == "/health" || a.Value.AsString() == "/ready")
	})
}

// exported are the attributes that leave: the method, the route, the status and what failed. The path of
// a request is not one of them: it holds preview tokens, and whatever a visitor typed.
var exported = []attribute.Key{"http.request.method", "http.route", "http.response.status_code", "url.scheme", "error.type"}

// clean is the span that leaves.
func (f filtered) clean(s sdktrace.ReadOnlySpan) sdktrace.ReadOnlySpan {
	out := cleanSpan{ReadOnlySpan: s, name: s.Name(), resource: f.resource}
	var matched string
	for _, a := range s.Attributes() {
		switch {
		case a.Key == routeAttribute:
			matched = a.Value.AsString()
		case slices.Contains(exported, a.Key):
			out.attributes = append(out.attributes, a)
		}
	}
	if matched != "" {
		out.rename(matched)
	}
	return out
}

// rename names a request's span by the pattern its handler matched rather than by the area of the site.
func (s *cleanSpan) rename(pattern string) {
	method, path, ok := strings.Cut(pattern, " ")
	if !ok {
		method, path = "", pattern
	}
	for i, a := range s.attributes {
		switch {
		case a.Key == "http.route":
			s.attributes[i] = a.Key.String(path)
		case a.Key == "http.request.method" && method == "":
			method = a.Value.AsString()
		}
	}
	s.name = method + " " + path
}

// cleanSpan is a span without its events (log lines and errors, which quote values), its links, the
// message of its status and the trace state.
type cleanSpan struct {
	sdktrace.ReadOnlySpan
	name       string
	attributes []attribute.KeyValue
	resource   *resource.Resource
}

func (s cleanSpan) Name() string                     { return s.name }
func (s cleanSpan) Attributes() []attribute.KeyValue { return s.attributes }
func (s cleanSpan) Events() []sdktrace.Event         { return nil }
func (s cleanSpan) Links() []sdktrace.Link           { return nil }
func (s cleanSpan) Resource() *resource.Resource     { return s.resource }

func (s cleanSpan) Status() sdktrace.Status {
	return sdktrace.Status{Code: s.ReadOnlySpan.Status().Code}
}

func (s cleanSpan) SpanContext() trace.SpanContext {
	return s.ReadOnlySpan.SpanContext().WithTraceState(trace.TraceState{})
}

func (s cleanSpan) Parent() trace.SpanContext {
	return s.ReadOnlySpan.Parent().WithTraceState(trace.TraceState{})
}
