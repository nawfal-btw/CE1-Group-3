package application

import (
	"context"

	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

// The generic errors are the domain's own values (not new errors.New calls), so errors.Is
// recognises an error returned by the domain as application.ErrInvalidEntry or ErrNotFound.
var ErrInvalidEntry = domain.ErrInvalidEntry
var ErrNotFound = domain.ErrNotFound
var ErrUnauthorized = support.ErrUnauthorized

func traceDomain[T any](ctx context.Context, tracer trace.Tracer, name string, call func() (T, error),
) (T, error) {
	_, span := tracer.Start(ctx, name)

	result, err := call()
	support.EndSpan(span, err)
	return result, err
}
