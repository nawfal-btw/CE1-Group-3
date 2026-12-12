package domain

import (
	"time"

	"github.com/google/uuid"
)

type Coalition struct {
	ID   uuid.UUID
	Name string
}

type User struct {
	ID            uuid.UUID
	Name          string
	Role          string
	AgencyID      uuid.UUID
	AgencyName    string
	Coalitions    []Coalition
	ArchivedAtUTC *time.Time
}
