package domain

import "errors"

// Patch separates an omitted property from a property explicitly set to null.
// It is only for patch inputs; persisted nullable entity fields use pointers.
type Patch[T any] struct {
	Set   bool
	Value *T
}

// Generic errors. Entity-specific errors wrap them (e.g. ErrIncidentNotFound wraps ErrNotFound),
// so other layers can check the generic one with errors.Is.
var ErrNilEntry = errors.New("null entry")
var ErrInvalidEntry = errors.New("invalid entry")
var ErrNotFound = errors.New("entry not found")
