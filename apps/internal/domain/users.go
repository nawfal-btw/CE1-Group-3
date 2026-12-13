package domain

import "github.com/google/uuid"

type User struct {
	ID         uuid.UUID
	Name       string
	Role       string
	AgencyID   uuid.UUID
	AgencyName string
}
