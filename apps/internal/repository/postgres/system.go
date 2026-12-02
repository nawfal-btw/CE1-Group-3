package postgres

import (
	"database/sql"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// SystemRepository provides persistence for system-administration operations.
type SystemRepository struct {
	db     *sql.DB
	logger *slog.Logger
	tracer trace.Tracer
}

// NewSystemRepository constructs a system-administration repository.
func NewSystemRepository(
	db *sql.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SystemRepository {
	return &SystemRepository{
		db:     db,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
