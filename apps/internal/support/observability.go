// Package support defines technology-neutral telemetry contracts.
package support

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// RequestMetadata contains only request correlation fields. Endpoint is always a
// registered route pattern, never a raw URL.
type RequestMetadata struct {
	RequestID string
	TraceID   string
	UserID    string
	Method    string
	Endpoint  string
}

type metadataContextKey struct{}
type loggerContextKey struct{}

func AddMetadataToContext(ctx context.Context, metadata RequestMetadata) context.Context {
	return context.WithValue(ctx, metadataContextKey{}, metadata)
}

func GetMetadataFromContext(ctx context.Context) RequestMetadata {
	metadata, _ := ctx.Value(metadataContextKey{}).(RequestMetadata)
	return metadata
}

func WithUserID(ctx context.Context, userID string) context.Context {
	metadata := GetMetadataFromContext(ctx)
	metadata.UserID = userID
	return AddMetadataToContext(ctx, metadata)
}

// WithRequestLogger puts the structured request logger in context. Layers retain
// their component logger and use Logger to derive the active request logger.
func WithRequestLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerContextKey{}, logger)
}

func RequestLogger(ctx context.Context) (*slog.Logger, bool) {
	logger, ok := ctx.Value(loggerContextKey{}).(*slog.Logger)
	return logger, ok
}

// ActiveLogger is the request logger when one exists and is safe for protocol
// validation logs emitted directly by handlers.
func ActiveLogger(ctx context.Context) *slog.Logger {
	if logger, ok := RequestLogger(ctx); ok {
		return logger
	}
	return slog.Default()
}

func AddPersistentAttributes(ctx context.Context, logger *slog.Logger, layer string) *slog.Logger {
	metadata := GetMetadataFromContext(ctx)
	attributes := []any{
		"request_id", metadata.RequestID,
		"trace_id", metadata.TraceID,
		"user_id", metadata.UserID,
		"http_method", metadata.Method,
		"http_endpoint", metadata.Endpoint,
	}
	if layer != "" {
		attributes = append([]any{"layer", layer}, attributes...)
	}
	return logger.With(attributes...)
}

// Logger returns a layer/component logger correlated to the active request. It
// also works for background work, where no request metadata is available.
func Logger(ctx context.Context, base *slog.Logger) *slog.Logger {
	return AddPersistentAttributes(ctx, base, "")
}

// EndSpan records infrastructure and unexpected errors on a span before ending it.
func EndSpan(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}

// HTTPMetrics is intentionally small so exporters/providers can be changed at
// composition time without changing HTTP handlers.
type HTTPMetrics struct {
	requests metric.Int64Counter
	duration metric.Float64Histogram
}

func NewHTTPMetrics(meter metric.Meter) (*HTTPMetrics, error) {
	requests, err := meter.Int64Counter("http.server.request.count")
	if err != nil {
		return nil, err
	}
	duration, err := meter.Float64Histogram("http.server.request.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	return &HTTPMetrics{requests: requests, duration: duration}, nil
}

func (m *HTTPMetrics) Begin(ctx context.Context, method, route string) {
	// Route matching happens later, so the optional in-flight metric is omitted
	// instead of emitting it with an inaccurate label.
}

func (m *HTTPMetrics) Complete(ctx context.Context, method, route string, status int, duration time.Duration) {
	if m == nil {
		return
	}
	attrs := metric.WithAttributes(
		attribute.String("http.request.method", method),
		attribute.String("http.route", route),
		attribute.Int("http.response.status_code", status),
		attribute.String("http.response.status_class", statusClass(status)),
	)
	m.requests.Add(ctx, 1, attrs)
	m.duration.Record(ctx, duration.Seconds(), attrs)
}

func statusClass(status int) string { return string(rune('0'+status/100)) + "xx" }
