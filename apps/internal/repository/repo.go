package repository

import (
	"context"
	"errors"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"log/slog"
)

// Repo is the sole concrete Postgres dependency used by application services.
// Its grouped methods keep GORM, locks, and transactions below the application boundary.
type Repo struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type Patch[T any] struct {
	Set   bool
	Value *T
}
type transactionContextKey struct{}

var (
	ErrInvalid  = errors.New("invalid entry")
	ErrNotFound = errors.New("entry not found")
)

func dbFromContext(ctx context.Context, fallback *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(transactionContextKey{}).(*gorm.DB); ok {
		return tx
	}
	return fallback
}

func NewRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *Repo {
	return &Repo{orm: orm, logger: logger.With("layer", "repository", "component", "postgres"), tracer: tracer}
}

// WithinTransaction runs operation in a transaction. If ctx already carries one, operation
// joins it, so a repository method can be atomic both alone and inside a service transaction.
func (s *Repo) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	if _, ok := ctx.Value(transactionContextKey{}).(*gorm.DB); ok {
		return operation(ctx)
	}
	database := s.orm.WithContext(ctx)
	return database.Transaction(func(tx *gorm.DB) error {
		transactionContext := context.WithValue(ctx, transactionContextKey{}, tx)
		return operation(transactionContext)
	})
}
