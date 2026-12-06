package domain

import "errors"

// Option separates an omitted property from a property explicitly set to its zero value.
// A nil Value denotes the property's zero value. Set=false means the property is
// uninitialized on an entity or must not be applied by a patch.
type Option[T any] struct {
	Value *T
	Set   bool
}

// Generic errors. Entity-specific errors wrap them (e.g. ErrIncidentNotFound wraps ErrNotFound),
// so other layers can check the generic one with errors.Is.
var ErrNilEntry = errors.New("null entry")
var ErrInvalidEntry = errors.New("invalid entry")
var ErrNotFound = errors.New("entry not found")
