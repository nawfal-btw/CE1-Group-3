package domain

import (
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// Incident errors wrap the generic ones in helpers.go, so errors.Is(err, ErrInvalidEntry) and
// errors.Is(err, ErrNotFound) also match them.
var ErrInvalidIncident = fmt.Errorf("%w: incident", ErrInvalidEntry)
var ErrIncidentNotFound = fmt.Errorf("incident %w", ErrNotFound)

type (
	IncidentID       uuid.UUID
	IncidentType     int16
	IncidentPriority int8
	IncidentStatus   int8
)

type Incident struct {
	ID          IncidentID
	Type        Option[IncidentType]
	Status      Option[IncidentStatus]
	Priority    Option[IncidentPriority]
	Location    Location
	Description Option[string]
}

type PatchIncidentDom struct {
	ID          uuid.UUID
	Type        Option[IncidentType]
	Priority    Option[IncidentPriority]
	Location    Location
	Description Option[string]
}
type CreateIncidentDom struct {
	Type        Option[IncidentType]
	Priority    Option[IncidentPriority]
	Location    Location
	Description Option[string]
}

type Location struct {
	Latitude            Option[float64]
	Longitude           Option[float64]
	Address             Option[string]
	LocationDescription Option[string]
}

// ValidateIncident is the single place for incident field validation. Value-specific
// rules can be added to the validate functions as the accepted values are defined.
func ValidateIncident(incident *Incident) error {
	if incident == nil {
		return ErrInvalidIncident
	}
	if uuid.UUID(incident.ID) == uuid.Nil {
		return errors.Join(ErrInvalidIncident, errors.New("incident ID is required"))
	}
	if incident.Type.Set && incident.Type.Value != nil {
		if err := validateIncidentType(*incident.Type.Value); err != nil {
			return errors.Join(ErrInvalidIncident, err)
		}
	}
	if incident.Status.Set && incident.Status.Value != nil {
		if err := validateIncidentStatus(*incident.Status.Value); err != nil {
			return errors.Join(ErrInvalidIncident, err)
		}
	}
	if incident.Priority.Set && incident.Priority.Value != nil {
		if err := validateIncidentPriority(*incident.Priority.Value); err != nil {
			return errors.Join(ErrInvalidIncident, err)
		}
	}
	if err := validateLocation(incident.Location); err != nil {
		return errors.Join(ErrInvalidIncident, err)
	}
	return nil
}

func CreateIncident(patch CreateIncidentDom) (*Incident, error) {
	incident := &Incident{
		ID:          IncidentID(uuid.New()),
		Type:        patch.Type,
		Priority:    patch.Priority,
		Location:    patch.Location,
		Description: patch.Description,
	}
	// function to progress status
	if err := ValidateIncident(incident); err != nil {
		return nil, err
	}
	return incident, nil
}

func PatchIncident(patch PatchIncidentDom, incident *Incident) (*Incident, error) {
	if err := ValidateIncident(incident); err != nil {
		return nil, err
	}

	// Copies current incident and overrides only set values
	patched := *incident
	if patch.Type.Set {
		patched.Type = patch.Type
	}
	if patch.Priority.Set {
		patched.Priority = patch.Priority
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

	if err := ValidateIncident(&patched); err != nil {
		return nil, err
	}
	return &patched, nil
}

func GetIncident(incident *Incident) (*Incident, error) {
	if err := ValidateIncident(incident); err != nil {
		return nil, err
	}
	return incident, nil
}

func validateIncidentType(t IncidentType) error {
	if !IsValidType(t) {
		return fmt.Errorf("unknown incident type %d", t)
	}
	return nil
}

func validateIncidentStatus(IncidentStatus) error {
	return nil
}

func validateIncidentPriority(p IncidentPriority) error {
	if !IsValidPriority(p) {
		return fmt.Errorf("unknown incident priority %d", p)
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
