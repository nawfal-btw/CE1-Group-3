// This file defines responders, vehicles, and their crew relationships.
package domain

import (
	"errors"

	"github.com/google/uuid"
)

var ErrInvalidResource = errors.New("invalid Resource")

type (
	ResourceID uuid.UUID // shared id type for responder or vehicle
	AgencyID   uuid.UUID
)

type ResourceCore struct {
	ID                ResourceID
	AgencyID          AgencyID
	Name              string
	Available         bool
	OnIncident        bool
	CurrentIncidentID Option[IncidentID]
	Latitude          Option[float64]
	Longitude         Option[float64]
	Archived          bool
	Age               Option[int16]
}

type VehicleRef struct {
	ID   ResourceID
	Name string
}

type ResponderRef struct {
	ID   ResourceID
	Name string
	Rank Option[string]
}

type Responder struct {
	ResourceCore
	Rank Option[string]
	// AssignedVehicles: vehicles this person is generally attached to.
	AssignedVehicles []VehicleRef
	// CurrentVehicles: vehicles they handle right now.
	CurrentVehicles []VehicleRef
}

type Vehicle struct {
	ResourceCore
	Brand Option[string]
	// HandlersAssigned: who is generally attached to this vehicle (crew).
	HandlersAssigned []ResponderRef
	// HandlersNow: who operates this vehicle right now (subset of assigned).
	HandlersNow []ResponderRef
}

// ListVisibleResourcesResult is agency-scoped inventory (all visible, not only available).
type ListVisibleResourcesResult struct {
	Vehicles   []Vehicle
	Responders []Responder
}
