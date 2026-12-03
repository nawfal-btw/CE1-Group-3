// Package observability defines technology-neutral telemetry contracts.
package observability

import (
	"context"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/codes"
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

// WithUserID returns a copy of ctx whose request metadata includes the authenticated user's ID,
// so every log line written after authentication carries it.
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
		"user_id", metadata.UserID,
		"http_method", metadata.Method,
		"http_endpoint", metadata.Endpoint,
	)
}

// EndSpan records err on the span (if any) and ends it.
func EndSpan(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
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
