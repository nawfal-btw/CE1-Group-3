package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Operator struct {
	ID            uuid.UUID
	Name          string
	Role          string
	AgencyID      uuid.UUID
	IsAvailable   bool
	CreatedAtUTC  time.Time
	ArchivedAtUTC *time.Time
}

type OperatorVisibilityScope struct {
	AgencyID          uuid.UUID
	IncludeCoalitions bool
}

type OperatorCursor struct {
	CreatedAtUTC time.Time
	ID           uuid.UUID
}

type ListOperatorsDom struct {
	Scope     OperatorVisibilityScope
	AgencyID  *uuid.UUID
	Roles     []string
	Available *bool
	Limit     int
	Cursor    *OperatorCursor
}

func ValidateOperatorRole(role string) error {
	switch role {
	case "dispatcher", "responder", "call_taker", "site_administrator":
		return nil
	default:
		return fmt.Errorf("%w: unknown operator role %q", ErrInvalidEntry, role)
	}
}
