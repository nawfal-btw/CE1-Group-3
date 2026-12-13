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
	CreatedAtUTC time.Time
}
