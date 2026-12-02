package postgres

import (
	"database/sql"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

// AssignmentRepository persists and retrieves incident-resource assignments.
type AssignmentRepository struct {
	db     *sql.DB
	logger *slog.Logger
	tracer trace.Tracer
}

// NewAssignmentRepository constructs an assignment repository.
func NewAssignmentRepository(
	db *sql.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AssignmentRepository {
	return &AssignmentRepository{
		db:     db,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
