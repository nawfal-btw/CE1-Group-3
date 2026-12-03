package domain

import "errors"

type Option[T any] struct {
	Value *T
	Set   bool
}

var ErrInvalidIncident = errors.New("invalid incident")
