package postgres

import (
	"database/sql"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

type OperatorRepository struct {
	db     *sql.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewOperatorRepository(
	db *sql.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *OperatorRepository {
	return &OperatorRepository{
		db:     db,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
