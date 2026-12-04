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

type contextKey struct{}

func AddMetadataToContext(ctx context.Context, metadata RequestMetadata) context.Context {
	return context.WithValue(ctx, contextKey{}, metadata)
}

func GetMetadataFromContext(ctx context.Context) (RequestMetadata, bool) {
	metadata, ok := ctx.Value(contextKey{}).(RequestMetadata)
	return metadata, ok
}

func AddPersistentAttributes(ctx context.Context, logger *slog.Logger, layer string) *slog.Logger {
	metadata, ok := GetMetadataFromContext(ctx)
	if !ok {
		return logger.With("layer", layer)
	}
	return logger.With(
		"layer", layer,
		"request_id", metadata.RequestID,
		"trace_id", metadata.TraceID,
		"user_id", metadata.UserID,
		"http_method", metadata.Method,
		"http_endpoint", metadata.Endpoint,
	)
}

func EndSpan(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}

func AddMetadataToReq(r *http.Request, tracer trace.Tracer, spanName string) (context.Context, trace.Span) {
	ctx, span := tracer.Start(r.Context(), spanName)
	metadata, _ := GetMetadataFromContext(ctx)
	metadata.Endpoint = r.Pattern
	metadata.TraceID = trace.SpanContextFromContext(ctx).TraceID().String()
	ctx = AddMetadataToContext(ctx, metadata)
	return ctx, span
}
