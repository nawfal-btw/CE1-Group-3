package domain

import (
	"time"

	"github.com/google/uuid"
)

type Agency struct {
	ID           uuid.UUID
	Name         string
	Description  *string
	AgencyType   string
	Coalitions   []Coalition
	CreatedAtUTC time.Time
}

type AgencyVisibilityScope struct {
	AgencyID          uuid.UUID
	IncludeCoalitions bool
}

type ListAgenciesDom struct {
	Scope       AgencyVisibilityScope
	CoalitionID *uuid.UUID
	AgencyType  *string
}
