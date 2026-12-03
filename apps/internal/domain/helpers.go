package domain

import "errors"

type Option[T any] struct {
	Value *T
	Set   bool
}

var ErrInvalidEntry = errors.New("invalid entry")
