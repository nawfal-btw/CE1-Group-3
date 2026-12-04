package application

import "github.com/google/uuid"

type Option[T any] struct {
	Value *T
	Set   bool
}

type Identity struct {
	SubjectID uuid.UUID
	AgencyID  uuid.UUID
	Roles     []string
}
