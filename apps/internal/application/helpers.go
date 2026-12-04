package application

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

var ErrInvalidEntry = errors.New("invalid entry")
var ErrUnauthorized = errors.New("unauthorized")
var ErrNotFound = errors.New("entry not found")

type Identity struct {
	SubjectID uuid.UUID
	Roles     []string
}

func traceDomain[T any](ctx context.Context, tracer trace.Tracer, name string, call func() (T, error),
) (T, error) {
	_, span := tracer.Start(ctx, name)

	result, err := call()
	observability.EndSpan(span, err)
	return result, err
}
