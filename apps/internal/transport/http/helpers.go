package http

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

type Option[T any] struct {
	Value *T
	Set   bool
}

func (field *Option[T]) UnmarshalJSON(data []byte) error {
	field.Set = true
	if string(data) == "null" {
		field.Value = nil
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	field.Value = &value
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON[T any](r *http.Request) (T, error) {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request T
	if err := decoder.Decode(&request); err != nil {
		return request, err
	}
	return request, nil
}

func toAppOpt[T any](field Option[T]) application.Option[T] {
	return application.Option[T]{Value: field.Value, Set: field.Set}
}

func addMetadataToRequest(r *http.Request, tracer trace.Tracer, spanName string) (context.Context, trace.Span) {
	ctx, span := tracer.Start(r.Context(), spanName)
	metadata := ctx.Value(contextKey{}).(observability.RequestMetadata)
	metadata.Endpoint = r.Pattern
	metadata.TraceID = trace.SpanContextFromContext(ctx).TraceID().String()
	ctx = context.WithValue(ctx, contextKey{}, metadata)

	return ctx, span
}
