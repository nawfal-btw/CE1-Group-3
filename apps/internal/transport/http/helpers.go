package http

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

// startRequest starts the span for one endpoint and stores the route pattern and trace ID in
// the request metadata, so every log line written while handling the request includes them.
// Any handler can use it; IncidentHandler.addMetadataToRequest does the same for incidents.
func startRequest(tracer trace.Tracer, r *http.Request, spanName string) (context.Context, trace.Span) {
	ctx, span := tracer.Start(r.Context(), spanName)

	metadata := observability.GetMetadataFromContext(ctx)
	metadata.Endpoint = r.Pattern
	metadata.TraceID = trace.SpanContextFromContext(ctx).TraceID().String()
	ctx = observability.AddMetadataToContext(ctx, metadata)

	return ctx, span
}

// pathUUID reads a {name} wildcard from the URL (see router.go) and parses it as a UUID.
func pathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid %s: must be a UUID", name)
	}
	return id, nil
}
