package postgres

import (
	"log/slog"

	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

// AssignmentRepository persists and retrieves incident-resource assignments.
type AssignmentRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

// NewAssignmentRepository constructs an assignment repository.
func NewAssignmentRepository(
	orm *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AssignmentRepository {
	return &AssignmentRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
