package postgres

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

// Repo is the sole concrete Postgres dependency used by application services.
// Its grouped methods keep GORM, locks, and transactions below the application boundary.
type Repo struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *Repo {
	return &Repo{orm: orm, logger: logger.With("layer", "repository", "component", "postgres"), tracer: tracer}
}

func (s *Repo) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	return s.orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return operation(withTransaction(ctx, tx))
	})
}
