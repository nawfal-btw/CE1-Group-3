package postgres

import (
	"log/slog"

	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type OperatorRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewOperatorRepository(
	orm *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *OperatorRepository {
	return &OperatorRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
