package postgres

import (
	"log/slog"

	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

// SystemRepository provides persistence for system-administration operations.
type SystemRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

// NewSystemRepository constructs a system-administration repository.
func NewSystemRepository(
	orm *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SystemRepository {
	return &SystemRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
