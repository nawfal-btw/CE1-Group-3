// This file defines the assignment relationship between an incident and a resource. It owns
// assignment-specific invariants, not the SQL used to store that relationship.
package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Assignment errors wrap the generic ones in helpers.go, so errors.Is(err, ErrInvalidEntry) and
// errors.Is(err, ErrNotFound) also match them.
var (
	ErrInvalidAssignment  = fmt.Errorf("%w: assignment", ErrInvalidEntry)
	ErrAssignmentNotFound = fmt.Errorf("assignment %w", ErrNotFound)
	ErrResourceNotFound   = fmt.Errorf("resource %w", ErrNotFound)
	// ErrAssignmentConflict is returned when the requested status change is not allowed from the
	// assignment's current status, e.g. completing an assignment that was never accepted.
	ErrAssignmentConflict = errors.New("assignment status change not allowed")
	// ErrResourceBusy is returned when the resource already has an active assignment.
	ErrResourceBusy = errors.New("resource already has an active assignment")
)

type AssignmentID uuid.UUID

// AssignmentStatus values are stored as text in the assignments table; the strings must match
// the CHECK constraint in db/migrations/000004_create_assignments.up.sql.
type AssignmentStatus string

const (
	AssignmentRequested AssignmentStatus = "requested"
	AssignmentAccepted  AssignmentStatus = "accepted"
	AssignmentRejected  AssignmentStatus = "rejected"
	AssignmentCancelled AssignmentStatus = "cancelled"
	AssignmentCompleted AssignmentStatus = "completed"
)

// allowedTransitions lists, for each status, the statuses it may change to.
// A status that is not a key here is final: nothing can change it any more.
//
//	requested --accept--> accepted --complete--> completed
//	    |                     |
//	    +--reject--> rejected |
//	    +--cancel--> cancelled <--cancel--+
var allowedTransitions = map[AssignmentStatus][]AssignmentStatus{
	AssignmentRequested: {AssignmentAccepted, AssignmentRejected, AssignmentCancelled},
	AssignmentAccepted:  {AssignmentCompleted, AssignmentCancelled},
}

// IsActive reports whether the assignment still holds its resource.
// A resource can have at most one active assignment at a time.
func (s AssignmentStatus) IsActive() bool {
	return s == AssignmentRequested || s == AssignmentAccepted
}

func (s AssignmentStatus) canChangeTo(next AssignmentStatus) bool {
	for _, allowed := range allowedTransitions[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// Assignment is a request to send one resource to one incident.
// Pointer fields are nil until the step that sets them has happened.
type Assignment struct {
	ID         AssignmentID
	IncidentID IncidentID
	ResourceID uuid.UUID
	// ResourceAgencyID is the agency that owns the resource. It is read from the resources
	// table (not stored on the assignment) and decides which operators may answer the request.
	ResourceAgencyID uuid.UUID
	OperatorID       *uuid.UUID // the operator crewing the resource, if known
	Status           AssignmentStatus
	ETA              *time.Time // estimated time of arrival, given by the responder
	RequestedBy      uuid.UUID  // the dispatcher who asked for the resource
	RequestedAt      time.Time
	RespondedBy      *uuid.UUID // the responder who accepted or rejected the request
	RespondedAt      *time.Time
	EndedAt          *time.Time // set when the assignment reaches a final status
}

// RequestAssignment creates a new assignment in status "requested".
// now is passed in (instead of calling time.Now here) so tests can use a fixed time.
func RequestAssignment(incidentID IncidentID, resourceID uuid.UUID, operatorID *uuid.UUID, requestedBy uuid.UUID, now time.Time) (*Assignment, error) {
	if uuid.UUID(incidentID) == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignment, errors.New("incident ID is required"))
	}
	if resourceID == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignment, errors.New("resource ID is required"))
	}
	if requestedBy == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignment, errors.New("requesting user is required"))
	}
	return &Assignment{
		ID:          AssignmentID(uuid.New()),
		IncidentID:  incidentID,
		ResourceID:  resourceID,
		OperatorID:  operatorID,
		Status:      AssignmentRequested,
		RequestedBy: requestedBy,
		RequestedAt: now,
	}, nil
}

// The methods below use a value receiver (a Assignment, not *Assignment): they work on a copy
// and return it, so the caller still has the original. The repository needs the original
// status to make sure nobody else changed the assignment in the meantime.

// Accept records that the responder agreed to send the resource. eta may be nil.
func (a Assignment) Accept(responder uuid.UUID, eta *time.Time, now time.Time) (Assignment, error) {
	if responder == uuid.Nil {
		return a, errors.Join(ErrInvalidAssignment, errors.New("responder is required"))
	}
	if eta != nil && eta.Before(a.RequestedAt) {
		return a, errors.Join(ErrInvalidAssignment, errors.New("ETA cannot be before the request time"))
	}
	if err := a.changeStatus(AssignmentAccepted); err != nil {
		return a, err
	}
	a.RespondedBy = &responder
	a.RespondedAt = &now
	a.ETA = eta
	return a, nil
}

// Reject records that the responder refused to send the resource. The resource becomes free.
func (a Assignment) Reject(responder uuid.UUID, now time.Time) (Assignment, error) {
	if responder == uuid.Nil {
		return a, errors.Join(ErrInvalidAssignment, errors.New("responder is required"))
	}
	if err := a.changeStatus(AssignmentRejected); err != nil {
		return a, err
	}
	a.RespondedBy = &responder
	a.RespondedAt = &now
	a.EndedAt = &now
	return a, nil
}

// Cancel withdraws the assignment, before or after it was accepted. The resource becomes free.
func (a Assignment) Cancel(now time.Time) (Assignment, error) {
	if err := a.changeStatus(AssignmentCancelled); err != nil {
		return a, err
	}
	a.EndedAt = &now
	return a, nil
}

// Complete closes an accepted assignment once the resource's work is done. The resource becomes free.
func (a Assignment) Complete(now time.Time) (Assignment, error) {
	if err := a.changeStatus(AssignmentCompleted); err != nil {
		return a, err
	}
	a.EndedAt = &now
	return a, nil
}

func (a *Assignment) changeStatus(next AssignmentStatus) error {
	if !a.Status.canChangeTo(next) {
		return fmt.Errorf("%w: cannot change from %q to %q", ErrAssignmentConflict, a.Status, next)
	}
	a.Status = next
	return nil
}
