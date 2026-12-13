package domain

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var ErrResourceNotFound = fmt.Errorf("resource %w", ErrNotFound)

type ResourceID uuid.UUID

type Resource struct {
	ID             ResourceID
	AgencyID       uuid.UUID
	DisplayName    string
	CanonicalType  string
	IsAvailable    bool
	IsOperational  bool
	MannedByUserID *uuid.UUID
	Attributes     json.RawMessage
	ArchivedAtUTC  *time.Time
	CreatedAtUTC   time.Time
	UpdatedAtUTC   time.Time
	// Location is the last reported position (resource_locations), or nil if none was reported.
	Location *ResourceLocation
}

// ResourceLocation is a resource's last reported position. Dispatchers use it to judge how far a
// resource is from an incident.
type ResourceLocation struct {
	Latitude      float64
	Longitude     float64
	RecordedAtUTC time.Time
}

type ResourceVisibilityScope struct {
	AgencyID          uuid.UUID
	IncludeCoalitions bool
}

type ResourceCursor struct {
	CreatedAtUTC time.Time
	ID           ResourceID
}

type ListResourcesDom struct {
	Scope      ResourceVisibilityScope
	AgencyID   *uuid.UUID
	Types      []string
	Available  *bool
	IncidentID *uuid.UUID
	Limit      int
	Cursor     *ResourceCursor
}

func SetResourceManning(resource *Resource, userID uuid.UUID) (*Resource, error) {
	if resource == nil || uuid.UUID(resource.ID) == uuid.Nil || userID == uuid.Nil {
		return nil, ErrInvalidEntry
	}
	if resource.MannedByUserID != nil && *resource.MannedByUserID != userID {
		return nil, ErrInvalidEntry
	}
	updated := *resource
	updated.MannedByUserID = &userID
	return &updated, nil
}

func ClearResourceManning(resource *Resource, userID uuid.UUID) (*Resource, error) {
	if resource == nil || uuid.UUID(resource.ID) == uuid.Nil || userID == uuid.Nil || resource.MannedByUserID == nil || *resource.MannedByUserID != userID {
		return nil, ErrInvalidEntry
	}
	updated := *resource
	updated.MannedByUserID = nil
	return &updated, nil
}
