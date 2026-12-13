// Package support defines technology-neutral telemetry contracts.
package support

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type RequestMetadata struct {
	RequestID string
	TraceID   string
	UserID    string
	Method    string
	Endpoint  string
}

// contextKey is private to this package, so only these functions can read or write the metadata.
// Every layer must go through them instead of calling context.WithValue itself.
type contextKey struct{}

func AddMetadataToContext(ctx context.Context, metadata RequestMetadata) context.Context {
	return context.WithValue(ctx, contextKey{}, metadata)
}

// GetMetadataFromContext returns the request metadata, or an empty value if there is none
// (for example in a background job), so callers never panic.
func GetMetadataFromContext(ctx context.Context) RequestMetadata {
	metadata, _ := ctx.Value(contextKey{}).(RequestMetadata)
	return metadata
}

// WithUserID retains authenticated identity metadata for existing callers. The logger
// deliberately omits it from exported telemetry.
func WithUserID(ctx context.Context, userID string) context.Context {
	metadata := GetMetadataFromContext(ctx)
	metadata.UserID = userID
	return AddMetadataToContext(ctx, metadata)
}

func AddPersistentAttributes(ctx context.Context, logger *slog.Logger, layer string) *slog.Logger {
	metadata := GetMetadataFromContext(ctx)
	return logger.With(
		"layer", layer,
		"request_id", metadata.RequestID,
		"trace_id", metadata.TraceID,
		"http_method", metadata.Method,
		"http_endpoint", metadata.Endpoint,
	)
}

// EndSpan records err on the span (if any) and ends it.
func EndSpan(span trace.Span, err error) {
	if err != nil {
		// Provider/database errors may contain credentials, SQL values or URL queries.
		span.SetAttributes(attribute.String("error.type", fmt.Sprintf("%T", err)))
		span.SetStatus(codes.Error, "operation failed")
	}
	span.End()
}

// NewLogger keeps existing JSON stdout logging, but never serializes arbitrary errors
// or business objects. Trace/request IDs correlate failures without logging identities.
func NewLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		switch a.Key {
		case slog.MessageKey:
			if strings.HasPrefix(a.Value.String(), "http:") {
				return slog.String(a.Key, "http server error")
			}
			return a
		case "error":
			return slog.String("error_type", fmt.Sprintf("%T", a.Value.Any()))
		case slog.TimeKey, slog.LevelKey, "layer", "scope", "request_id", "trace_id", "http_method", "http_endpoint", "http_route", "http_status", "duration_seconds", "component", "addr", "env":
			return a
		default:
			return slog.Attr{}
		}
	}}))
}

type Telemetry struct {
	Requests *prometheus.CounterVec
	Duration *prometheus.HistogramVec
	Active   prometheus.Gauge
}

// InitObservability is opt-in. Exporting is asynchronous and bounded; no collector
// connectivity check is allowed to hold application startup or request handling.
func InitObservability(ctx context.Context, db *sql.DB, logger *slog.Logger) (*Telemetry, error) {
	if os.Getenv("OBSERVABILITY_ENABLED") != "true" {
		return nil, nil
	}
	exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithTimeout(2*time.Second), otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}))
	if err != nil {
		return nil, err
	}
	ratio := 0.1
	if raw := os.Getenv("OTEL_TRACES_SAMPLER_ARG"); raw != "" {
		if n, e := strconv.ParseFloat(raw, 64); e == nil && n >= 0 && n <= 1 {
			ratio = n
		}
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "ce1-api"))),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
		sdktrace.WithBatcher(exporter, sdktrace.WithMaxQueueSize(1024), sdktrace.WithMaxExportBatchSize(128), sdktrace.WithBatchTimeout(time.Second)),
	)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) { logger.Warn("telemetry export unavailable") }))
	t := &Telemetry{
		Requests: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "ce1_http_requests_total", Help: "Completed HTTP requests."}, []string{"method", "route", "status"}),
		Duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "ce1_http_request_duration_seconds", Help: "HTTP request duration.", Buckets: prometheus.DefBuckets}, []string{"method", "route"}),
		Active:   prometheus.NewGauge(prometheus.GaugeOpts{Name: "ce1_http_active_requests", Help: "Requests currently being handled."}),
	}
	registry := prometheus.NewRegistry()
	registry.MustRegister(t.Requests, t.Duration, t.Active, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}), collectors.NewDBStatsCollector(db, "application"))
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	address := os.Getenv("OBSERVABILITY_METRICS_ADDR")
	if address == "" {
		address = "127.0.0.1:9091"
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		logger.Warn("private metrics listener unavailable")
		return t, nil
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			logger.Warn("private metrics listener stopped")
		}
	}()
	return t, nil
}

// QueryTracer is pgx's native hook on the existing shared pool. Neither SQL text nor
// arguments are recorded, including for the raw database/sql authentication queries.
type QueryTracer struct{}

func (QueryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	ctx, _ = otel.Tracer("ce1.postgres").Start(ctx, "postgres.query", trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attribute.String("db.system.name", "postgresql")))
	return ctx
}
func (QueryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if data.Err != nil {
		slog.Default().WarnContext(ctx, "database operation failed", "component", "postgres", "error", data.Err, "trace_id", trace.SpanContextFromContext(ctx).TraceID().String())
	}
	EndSpan(trace.SpanFromContext(ctx), data.Err)
}

type tracedTransport struct {
	base      http.RoundTripper
	component string
}

// TraceHTTP deliberately omits URLs, headers and bodies: OIDC callback queries,
// administrative URLs and LocalAPI queries can contain sensitive identifiers.
func TraceHTTP(base http.RoundTripper, component string) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return tracedTransport{base: base, component: component}
}
func (t tracedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx, span := otel.Tracer("ce1.clients").Start(r.Context(), t.component+".request", trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attribute.String("http.request.method", r.Method)))
	request := r.Clone(ctx)
	if t.component == "keycloak" {
		propagation.TraceContext{}.Inject(ctx, propagation.HeaderCarrier(request.Header))
	}
	response, err := t.base.RoundTrip(request)
	if response != nil {
		span.SetAttributes(attribute.Int("http.response.status_code", response.StatusCode))
		if response.StatusCode >= 400 {
			span.SetStatus(codes.Error, "provider request failed")
		}
	}
	if err != nil || response != nil && response.StatusCode >= 500 {
		slog.Default().WarnContext(ctx, "external request failed", "component", t.component, "error", err, "trace_id", span.SpanContext().TraceID().String())
	}
	EndSpan(span, err)
	return response, err
}

// AddMetadataToReq starts the span for one endpoint and stores the route pattern and trace ID in
// the request metadata, so every log line written while handling the request includes them.
func AddMetadataToReq(r *http.Request, tracer trace.Tracer, spanName string) (context.Context, trace.Span) {
	ctx, span := tracer.Start(r.Context(), spanName)
	metadata := GetMetadataFromContext(ctx)
	metadata.Endpoint = r.Pattern
	metadata.TraceID = trace.SpanContextFromContext(ctx).TraceID().String()
	ctx = AddMetadataToContext(ctx, metadata)

	return ctx, span
}
