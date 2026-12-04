package domain

import "errors"

type Option[T any] struct {
	Value *T
	Set   bool
}

var ErrInvalidEntry = errors.New("invalid entry")
var ErrNotFound = errors.New("entry not found")
var ErrInvalidIncident = errors.New("invalid incident")
