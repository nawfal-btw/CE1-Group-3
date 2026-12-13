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

// DispatcherDirectoryPolicy explicitly permits the call-taker's limited,
// all-agency dispatcher selection directory.
type DispatcherDirectoryPolicy struct{}

type DispatcherDirectoryEntry struct {
	ID         uuid.UUID
	Name       string
	AgencyID   uuid.UUID
	AgencyName string
}

func ValidateOperatorRole(role string) error {
	switch role {
	case "dispatcher", "responder", "call_taker", "site_administrator":
		return nil
	default:
		return fmt.Errorf("%w: unknown operator role %q", ErrInvalidEntry, role)
	}
}
