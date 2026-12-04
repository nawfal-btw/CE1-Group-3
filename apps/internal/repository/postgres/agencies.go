// This file implements agency persistence with PostgreSQL. It owns database access
// and mapping while agency policy remains in the domain and application layers.
package postgres

import (
	"log/slog"

	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type AgencyRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewAgencyRepository(
	orm *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AgencyRepository {
	return &AgencyRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
