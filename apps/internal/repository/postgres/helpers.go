package postgres

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

var (
	ErrInvalid  = errors.New("invalid entry")
	ErrNotFound = errors.New("entry not found")
)

type Patch[T any] struct {
	Set   bool
	Value *T
}

type transactionContextKey struct{}

func withTransaction(ctx context.Context, tx *gorm.DB) context.Context {
	return context.WithValue(ctx, transactionContextKey{}, tx)
}

func dbFromContext(ctx context.Context, fallback *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(transactionContextKey{}).(*gorm.DB); ok {
		return tx
	}
	return fallback
}
