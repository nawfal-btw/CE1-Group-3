package domain

import (
	"errors"

	"github.com/google/uuid"
)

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
	var err error = nil
	if incident == nil {
		err = errors.Join(err, ErrInvalidEntry)
	}
	if uuid.UUID(incident.ID) == uuid.Nil {
		err = errors.Join(err, errors.New("no incident ID"))
	}
	if incident.Type.Set && incident.Type.Value != nil {
		if typeErr := validateIncidentType(*incident.Type.Value); typeErr != nil {
			err = errors.Join(err, typeErr)
		}
	}
	if incident.Status.Set && incident.Status.Value != nil {
		if statusErr := validateIncidentStatus(*incident.Status.Value); statusErr != nil {
			err = errors.Join(err, statusErr)
		}
	}
	if incident.Priority.Set && incident.Priority.Value != nil {
		if prioErr := validateIncidentPriority(*incident.Priority.Value); prioErr != nil {
			err = errors.Join(err, prioErr)
		}
	}
	if locErr := validateLocation(incident.Location); locErr != nil {
		err = errors.Join(err, locErr)
	}
	return err
}

func CreateIncident(patch *CreateIncidentDom) (*Incident, error) {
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

func PatchIncident(patch *PatchIncidentDom, incident *Incident) (*Incident, error) {
	if err := ValidateIncident(incident); err != nil {
		return nil, err
	}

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

func validateIncidentType(IncidentType) error {
	return nil
}

func validateIncidentStatus(IncidentStatus) error {
	return nil
}

func validateIncidentPriority(IncidentPriority) error {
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
