package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ResourceID uuid.UUID

// ResourceAvailability is derived from active assignments. Its values match the
// resource_availability enum in the MVP migration.
type ResourceAvailability string

const (
	ResourceAssigned   ResourceAvailability = "assigned"
	ResourceUnassigned ResourceAvailability = "unassigned"
)

// ResourceOperationalStatus is the administrator-controlled state stored in
// resources.operational_status.
type ResourceOperationalStatus string

const (
	ResourceActive       ResourceOperationalStatus = "active"
	ResourceOutOfService ResourceOperationalStatus = "out_of_service"
)

type Resource struct {
	ID                ResourceID
	AgencyID          uuid.UUID
	DisplayName       string
	CanonicalType     string
	Availability      ResourceAvailability
	OperationalStatus ResourceOperationalStatus
	Attributes        json.RawMessage
	ArchivedAt        *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ResourceLocation is the latest recorded position in resource_locations.
// It is separate from a resource because positions may be refreshed independently.
type ResourceLocation struct {
	ResourceID ResourceID
	Latitude   float64
	Longitude  float64
	RecordedAt time.Time
}

type CreateResourceDom struct {
	ID                ResourceID
	AgencyID          uuid.UUID
	DisplayName       string
	CanonicalType     string
	OperationalStatus ResourceOperationalStatus
	Attributes        json.RawMessage
}

type PatchResourceDom struct {
	ID                ResourceID
	DisplayName       Option[string]
	CanonicalType     Option[string]
	OperationalStatus Option[ResourceOperationalStatus]
	Attributes        Option[json.RawMessage]
}
