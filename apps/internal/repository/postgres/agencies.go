// This file implements agency persistence with PostgreSQL. It owns database access
// and mapping while agency policy remains in the domain and application layers.
package postgres

import (
	"database/sql"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

type AgencyRepository struct {
	db     *sql.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewAgencyRepository(
	db *sql.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AgencyRepository {
	return &AgencyRepository{
		db:     db,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
