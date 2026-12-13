package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type CreateResourceDom struct {
	TailscaleNodeID *string
	ID              ResourceID
	AgencyID        uuid.UUID
	DisplayName     string
	CanonicalType   string
	IsOperational   bool
	Attributes      json.RawMessage
}

type PatchResourceDom struct {
	TailscaleNodeID Option[string]
	ID              ResourceID
	DisplayName     Option[string]
	CanonicalType   Option[string]
	IsOperational   Option[bool]
	Attributes      Option[json.RawMessage]
}

type SiteResourceFilter struct {
	AgencyID        uuid.UUID
	IncludeArchived bool
	Limit           int
	Cursor          *ResourceCursor
}

type CreateOperatorDom struct {
	ID       uuid.UUID
	AgencyID uuid.UUID
	Name     string
	Role     string
}

type PatchOperatorDom struct {
	ID   uuid.UUID
	Name Option[string]
}

type SiteOperatorFilter struct {
	AgencyID        uuid.UUID
	IncludeArchived bool
	Limit           int
	Cursor          *OperatorCursor
}

type PatchAgencyDom struct {
	ID          uuid.UUID
	Name        Option[string]
	Description Option[string]
	AgencyType  Option[string]
}

func CreateResource(input *CreateResourceDom) (*Resource, error) {
	if input == nil || uuid.UUID(input.ID) == uuid.Nil || input.AgencyID == uuid.Nil {
		return nil, fmt.Errorf("%w: resource ID and agency ID are required", ErrInvalidEntry)
	}
	resource := &Resource{ID: input.ID, AgencyID: input.AgencyID, DisplayName: input.DisplayName, CanonicalType: input.CanonicalType, IsAvailable: true, IsOperational: input.IsOperational, Attributes: input.Attributes, TailscaleNodeID: input.TailscaleNodeID}
	if err := validateResource(resource); err != nil {
		return nil, err
	}
	return resource, nil
}

func PatchResource(input *PatchResourceDom, resource *Resource) (*Resource, error) {
	if input == nil || resource == nil || input.ID != resource.ID {
		return nil, fmt.Errorf("%w: invalid resource patch", ErrInvalidEntry)
	}
	updated := *resource
	if input.TailscaleNodeID.Set {
		updated.TailscaleNodeID = input.TailscaleNodeID.Value
	}
	if input.DisplayName.Set {
		if input.DisplayName.Value == nil {
			return nil, fmt.Errorf("%w: display name cannot be null", ErrInvalidEntry)
		}
		updated.DisplayName = *input.DisplayName.Value
	}
	if input.CanonicalType.Set {
		if input.CanonicalType.Value == nil {
			return nil, fmt.Errorf("%w: canonical type cannot be null", ErrInvalidEntry)
		}
		updated.CanonicalType = *input.CanonicalType.Value
	}
	if input.IsOperational.Set {
		if input.IsOperational.Value == nil {
			return nil, fmt.Errorf("%w: operational status cannot be null", ErrInvalidEntry)
		}
		updated.IsOperational = *input.IsOperational.Value
	}
	if input.Attributes.Set {
		if input.Attributes.Value == nil {
			updated.Attributes = nil
		} else {
			updated.Attributes = *input.Attributes.Value
		}
	}
	if err := validateResource(&updated); err != nil {
		return nil, err
	}
	return &updated, nil
}

func ArchiveResource(resource *Resource, now time.Time) (*Resource, error) {
	if resource == nil {
		return nil, ErrInvalidEntry
	}
	updated := *resource
	updated.ArchivedAtUTC = &now
	updated.IsOperational = false
	return &updated, nil
}

func RestoreResource(resource *Resource) (*Resource, error) {
	if resource == nil {
		return nil, ErrInvalidEntry
	}
	updated := *resource
	updated.ArchivedAtUTC = nil
	return &updated, nil
}

func CreateOperator(input *CreateOperatorDom) (*Operator, error) {
	if input == nil || input.ID == uuid.Nil || input.AgencyID == uuid.Nil || strings.TrimSpace(input.Name) == "" {
		return nil, fmt.Errorf("%w: operator ID, agency ID, and name are required", ErrInvalidEntry)
	}
	if err := ValidateOperatorRole(input.Role); err != nil {
		return nil, err
	}
	return &Operator{ID: input.ID, AgencyID: input.AgencyID, Name: input.Name, Role: input.Role}, nil
}

func PatchOperator(input *PatchOperatorDom, operator *Operator) (*Operator, error) {
	if input == nil || operator == nil || input.ID != operator.ID {
		return nil, fmt.Errorf("%w: invalid operator patch", ErrInvalidEntry)
	}
	updated := *operator
	if input.Name.Set {
		if input.Name.Value == nil || strings.TrimSpace(*input.Name.Value) == "" {
			return nil, fmt.Errorf("%w: operator name is required", ErrInvalidEntry)
		}
		updated.Name = *input.Name.Value
	}
	return &updated, nil
}

func PatchAgency(input *PatchAgencyDom, agency *Agency) (*Agency, error) {
	if input == nil || agency == nil || input.ID != agency.ID {
		return nil, fmt.Errorf("%w: invalid agency patch", ErrInvalidEntry)
	}
	updated := *agency
	if input.Name.Set {
		if input.Name.Value == nil || strings.TrimSpace(*input.Name.Value) == "" {
			return nil, fmt.Errorf("%w: agency name is required", ErrInvalidEntry)
		}
		updated.Name = *input.Name.Value
	}
	if input.Description.Set {
		updated.Description = input.Description.Value
	}
	if input.AgencyType.Set {
		if input.AgencyType.Value == nil || strings.TrimSpace(*input.AgencyType.Value) == "" {
			return nil, fmt.Errorf("%w: agency type is required", ErrInvalidEntry)
		}
		updated.AgencyType = *input.AgencyType.Value
	}
	return &updated, nil
}

func validateResource(resource *Resource) error {
	if resource.TailscaleNodeID != nil && strings.TrimSpace(*resource.TailscaleNodeID) == "" {
		return fmt.Errorf("%w: terminal node ID must be nonblank or null", ErrInvalidEntry)
	}
	if strings.TrimSpace(resource.DisplayName) == "" || strings.TrimSpace(resource.CanonicalType) == "" {
		return fmt.Errorf("%w: resource display name and canonical type are required", ErrInvalidEntry)
	}
	if len(resource.Attributes) > 0 && !json.Valid(resource.Attributes) {
		return fmt.Errorf("%w: attributes must be valid JSON", ErrInvalidEntry)
	}
	return nil
}
