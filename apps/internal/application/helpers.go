package application

import (
	"errors"

	"github.com/google/uuid"
)

var ErrInvalidEntry = errors.New("invalid entry")
var ErrUnauthorized = errors.New("unauthorized")
var ErrNotFound = errors.New("entry not found")

type Option[T any] struct {
	Value *T
	Set   bool
}

type Identity struct {
	SubjectID uuid.UUID
	AgencyID  uuid.UUID
	Roles     []string
}
