package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Incident errors wrap the generic ones in helpers.go, so errors.Is(err, ErrInvalidEntry) and
// errors.Is(err, ErrNotFound) also match them.
var ErrInvalidIncident = fmt.Errorf("%w: incident", ErrInvalidEntry)
var ErrIncidentNotFound = fmt.Errorf("incident %w", ErrNotFound)
var ErrInvalidIncidentState = errors.New("invalid incident state")

type (
	IncidentID       uuid.UUID
	IncidentType     string
	IncidentPriority string
	IncidentStatus   string
	IncidentAction   string
)

const (
	IncidentStatusOpen       IncidentStatus = "open"
	IncidentStatusInProgress IncidentStatus = "in_progress"
	IncidentStatusResolved   IncidentStatus = "resolved"
	IncidentStatusCancelled  IncidentStatus = "cancelled"
	IncidentStatusClosed     IncidentStatus = "closed"
)

const (
	IncidentActionResolve IncidentAction = "resolve"
	IncidentActionCancel  IncidentAction = "cancel"
	IncidentActionClose   IncidentAction = "close"
	IncidentActionStart   IncidentAction = "start"
)

type Incident struct {
	ID                 IncidentID
	OwnerUserID        uuid.UUID
	OwnerAgencyID      uuid.UUID
	CreatedByUserID    uuid.UUID
	Status             IncidentStatus
	Type               IncidentType
	Priority           IncidentPriority
	Description        Option[string]
	Location           Location
	ProximateLandmarks Option[[]string]
	CreatedAtUTC       time.Time
	UpdatedAtUTC       time.Time
	ResolvedAtUTC      *time.Time
	CancelledAtUTC     *time.Time
	ClosedAtUTC        *time.Time
	Version            int64
}

// IncidentOptions contains the current database-configured values permitted for
// newly supplied incident types and priorities.
type IncidentOptions struct {
	Types      []IncidentType
	Priorities []IncidentPriority
}

type IncidentVisibilityScope struct {
	AgencyID           uuid.UUID
	UserID             uuid.UUID
	IncludeCoalitions  bool
	IncludeInvolvement bool
}

type IncidentCursor struct {
	CreatedAtUTC time.Time
	ID           IncidentID
}

type ListIncidentsDom struct {
	Scope         IncidentVisibilityScope
	Statuses      []IncidentStatus
	OwnerAgencyID *uuid.UUID
	Priorities    []IncidentPriority
	Types         []IncidentType
	Limit         int
	Cursor        *IncidentCursor
}

type PatchIncidentDom struct {
	ID                 uuid.UUID
	Type               Option[IncidentType]
	Priority           Option[IncidentPriority]
	Location           Location
	Description        Option[string]
	ProximateLandmarks Option[[]string]
}
type CreateIncidentDom struct {
	OwnerUserID        uuid.UUID
	OwnerAgencyID      uuid.UUID
	CreatedByUserID    uuid.UUID
	Type               IncidentType
	Priority           IncidentPriority
	Location           Location
	Description        Option[string]
	ProximateLandmarks Option[[]string]
}

type Location struct {
	Latitude            Option[float64]
	Longitude           Option[float64]
	Address             Option[string]
	LocationDescription Option[string]
}

// ValidateIncident is the single place for incident field validation. Value-specific
// rules can be added to the validate functions as the accepted values are defined.
// It collects every problem (errors.Join) instead of stopping at the first one, so the client
// sees everything that is wrong at once. The result wraps ErrInvalidIncident, so callers can
// recognise it with errors.Is(err, ErrInvalidEntry).
func ValidateIncident(incident *Incident, options IncidentOptions) error {
	if incident == nil {
		// Stop here: every check below reads a field of incident and would panic on nil.
		return errors.Join(ErrInvalidIncident, ErrNilEntry)
	}
	var err error
	if uuid.UUID(incident.ID) == uuid.Nil {
		err = errors.Join(err, errors.New("no incident ID"))
	}
	if incident.OwnerUserID == uuid.Nil {
		err = errors.Join(err, errors.New("no owner user ID"))
	}
	if incident.OwnerAgencyID == uuid.Nil {
		err = errors.Join(err, errors.New("no owner agency ID"))
	}
	if incident.CreatedByUserID == uuid.Nil {
		err = errors.Join(err, errors.New("no creating user ID"))
	}
	if typeErr := validateIncidentType(incident.Type, options.Types); typeErr != nil {
		err = errors.Join(err, typeErr)
	}
	if statusErr := validateIncidentStatus(incident.Status); statusErr != nil {
		err = errors.Join(err, statusErr)
	}
	if prioErr := validateIncidentPriority(incident.Priority, options.Priorities); prioErr != nil {
		err = errors.Join(err, prioErr)
	}
	if incident.Version < 1 {
		err = errors.Join(err, errors.New("incident version must be positive"))
	}
	if locErr := validateLocation(incident.Location); locErr != nil {
		err = errors.Join(err, locErr)
	}
	if err != nil {
		return errors.Join(ErrInvalidIncident, err)
	}
	return nil
}

func CreateIncident(patch *CreateIncidentDom, options IncidentOptions) (*Incident, error) {
	if patch == nil {
		return nil, errors.Join(ErrInvalidIncident, ErrNilEntry)
	}
	incident := &Incident{
		ID:                 IncidentID(uuid.New()),
		OwnerUserID:        patch.OwnerUserID,
		OwnerAgencyID:      patch.OwnerAgencyID,
		CreatedByUserID:    patch.CreatedByUserID,
		Status:             IncidentStatusOpen,
		Type:               patch.Type,
		Priority:           patch.Priority,
		Location:           patch.Location,
		Description:        patch.Description,
		ProximateLandmarks: patch.ProximateLandmarks,
		Version:            1,
	}
	if err := ValidateIncident(incident, options); err != nil {
		return nil, err
	}
	return incident, nil
}

func PatchIncident(patch *PatchIncidentDom, incident *Incident, options IncidentOptions) (*Incident, error) {
	if patch == nil {
		return nil, errors.Join(ErrInvalidIncident, ErrNilEntry)
	}
	if err := ValidateIncident(incident, options); err != nil {
		return nil, err
	}
	if patch.ID != uuid.UUID(incident.ID) {
		return nil, errors.Join(ErrInvalidIncident, errors.New("incident ID does not match patch target"))
	}
	if incident.Status == IncidentStatusClosed {
		return nil, fmt.Errorf("%w: cannot patch a closed incident", ErrInvalidIncidentState)
	}

	patched := *incident
	if patch.Type.Set {
		if patch.Type.Value == nil {
			return nil, errors.Join(ErrInvalidIncident, errors.New("incident type cannot be null"))
		}
		patched.Type = *patch.Type.Value
	}
	if patch.Priority.Set {
		if patch.Priority.Value == nil {
			return nil, errors.Join(ErrInvalidIncident, errors.New("incident priority cannot be null"))
		}
		patched.Priority = *patch.Priority.Value
	}
	if patch.Location.Latitude.Set {
		patched.Location.Latitude = patch.Location.Latitude
	}
	if patch.Location.Longitude.Set {
		patched.Location.Longitude = patch.Location.Longitude
	}
	if patch.Location.Address.Set {
		patched.Location.Address = patch.Location.Address
	}
	if patch.Location.LocationDescription.Set {
		patched.Location.LocationDescription = patch.Location.LocationDescription
	}
	if patch.Description.Set {
		patched.Description = patch.Description
	}
	if patch.ProximateLandmarks.Set {
		patched.ProximateLandmarks = patch.ProximateLandmarks
	}

	if err := ValidateIncident(&patched, options); err != nil {
		return nil, err
	}
	return &patched, nil
}

func TransitionIncident(incident *Incident, action IncidentAction, now time.Time) (*Incident, error) {
	if incident == nil {
		return nil, errors.Join(ErrInvalidIncident, ErrNilEntry)
	}
	transitioned := *incident
	switch action {
	case IncidentActionStart:
		if incident.Status != IncidentStatusOpen {
			return nil, invalidTransition(incident.Status, action)
		}
		transitioned.Status = IncidentStatusInProgress
	case IncidentActionResolve:
		if incident.Status != IncidentStatusInProgress {
			return nil, invalidTransition(incident.Status, action)
		}
		transitioned.Status = IncidentStatusResolved
		transitioned.ResolvedAtUTC = &now
	case IncidentActionCancel:
		if incident.Status != IncidentStatusOpen && incident.Status != IncidentStatusInProgress {
			return nil, invalidTransition(incident.Status, action)
		}
		transitioned.Status = IncidentStatusCancelled
		transitioned.CancelledAtUTC = &now
	case IncidentActionClose:
		if incident.Status != IncidentStatusResolved && incident.Status != IncidentStatusCancelled {
			return nil, invalidTransition(incident.Status, action)
		}
		transitioned.Status = IncidentStatusClosed
		transitioned.ClosedAtUTC = &now
	default:
		return nil, invalidTransition(incident.Status, action)
	}
	transitioned.UpdatedAtUTC = now
	transitioned.Version++
	return &transitioned, nil
}

func invalidTransition(status IncidentStatus, action IncidentAction) error {
	return fmt.Errorf("%w: cannot %s an incident in %s", ErrInvalidIncidentState, action, status)
}

func GetIncident(incident *Incident, options IncidentOptions) (*Incident, error) {
	if err := ValidateIncident(incident, options); err != nil {
		return nil, err
	}
	return incident, nil
}

func validateIncidentType(t IncidentType, eligibleTypes []IncidentType) error {
	if t == "" {
		return errors.New("incident type is required")
	}
	for _, eligibleType := range eligibleTypes {
		if eligibleType == t {
			return nil
		}
	}
	return fmt.Errorf("incident type %q is not eligible", t)
}

func validateIncidentStatus(status IncidentStatus) error {
	switch status {
	case IncidentStatusOpen, IncidentStatusInProgress, IncidentStatusResolved, IncidentStatusCancelled, IncidentStatusClosed:
		return nil
	default:
		return fmt.Errorf("unknown incident status %q", status)
	}
}

func validateIncidentPriority(p IncidentPriority, eligiblePriorities []IncidentPriority) error {
	if p == "" {
		return errors.New("incident priority is required")
	}
	for _, eligiblePriority := range eligiblePriorities {
		if eligiblePriority == p {
			return nil
		}
	}
	return fmt.Errorf("incident priority %q is not eligible", p)
}

// ValidateIncidentValues verifies fields governed by operational configuration.
// The application loads the values and passes them in, keeping the domain free of
// infrastructure dependencies.
func ValidateIncidentValues(incidentType IncidentType, priority IncidentPriority, options IncidentOptions) error {
	var err error
	if typeErr := ValidateIncidentTypeValue(incidentType, options.Types); typeErr != nil {
		err = errors.Join(err, typeErr)
	}
	if priorityErr := ValidateIncidentPriorityValue(priority, options.Priorities); priorityErr != nil {
		err = errors.Join(err, priorityErr)
	}
	if err != nil {
		return errors.Join(ErrInvalidIncident, err)
	}
	return nil
}

func ValidateIncidentTypeValue(incidentType IncidentType, eligibleTypes []IncidentType) error {
	if err := validateIncidentType(incidentType, eligibleTypes); err != nil {
		return errors.Join(ErrInvalidIncident, err)
	}
	return nil
}

func ValidateIncidentPriorityValue(priority IncidentPriority, eligiblePriorities []IncidentPriority) error {
	if err := validateIncidentPriority(priority, eligiblePriorities); err != nil {
		return errors.Join(ErrInvalidIncident, err)
	}
	return nil
}

func validateLocation(location Location) error {
	if location.Latitude.Set != location.Longitude.Set {
		return errors.New("latitude and longitude must be set together")
	}
	if location.Latitude.Set && (location.Latitude.Value == nil || location.Longitude.Value == nil) {
		return errors.New("latitude and longitude must both have values")
	}
	return nil
}
