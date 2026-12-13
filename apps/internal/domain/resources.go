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
}

type ResourceVisibilityScope struct {
	AgencyID uuid.UUID
}

// ResourceCataloguePolicy explicitly permits the dispatcher's restricted
// all-agency resource catalogue. It is never used for full resource records.
type ResourceCataloguePolicy struct{}

type ResourceCatalogueEntry struct {
	ID            ResourceID
	AgencyID      uuid.UUID
	AgencyName    string
	DisplayName   string
	CanonicalType string
	IsAvailable   bool
	IsOperational bool
	IsManned      bool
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
