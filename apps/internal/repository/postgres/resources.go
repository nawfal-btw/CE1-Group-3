// This file implements resource persistence with PostgreSQL and sqlc. It owns query execution
// and mapping, while resource availability rules remain in the domain and application layers.
package postgres

import (
	"log/slog"

	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type ResourceRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewResourceRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *ResourceRepository {
	return &ResourceRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
