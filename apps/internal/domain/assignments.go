package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidAssignment = errors.Join(ErrInvalidEntry, errors.New("assignment"))
var ErrAssignmentNotFound = errors.Join(ErrNotFound, errors.New("assignment"))
var ErrInvalidAssignmentState = errors.New("invalid assignment state")

type AssignmentStatus string

const (
	AssignmentStatusRequested AssignmentStatus = "requested"
	AssignmentStatusAccepted  AssignmentStatus = "accepted"
	AssignmentStatusRejected  AssignmentStatus = "rejected"
	AssignmentStatusCancelled AssignmentStatus = "cancelled"
	AssignmentStatusCompleted AssignmentStatus = "completed"
	AssignmentStatusFreed     AssignmentStatus = "freed"
)

// Assignment is the canonical assignment model for use cases and repository ports.
type Assignment struct {
	ID                uuid.UUID        `json:"id"`
	IncidentID        uuid.UUID        `json:"incidentId"`
	ResourceID        uuid.UUID        `json:"resourceId"`
	ResourceAgencyID  uuid.UUID        `json:"resourceAgencyId"`
	Status            AssignmentStatus `json:"status"`
	RequestedByUserID uuid.UUID        `json:"requestedByUserId"`
	RequestedAtUTC    time.Time        `json:"requestedAtUtc"`
	AcceptedByUserID  *uuid.UUID       `json:"acceptedByUserId"`
	AcceptedAtUTC     *time.Time       `json:"acceptedAtUtc"`
	RejectedByUserID  *uuid.UUID       `json:"rejectedByUserId"`
	RejectedAtUTC     *time.Time       `json:"rejectedAtUtc"`
	CancelledByUserID *uuid.UUID       `json:"cancelledByUserId"`
	CancelledAtUTC    *time.Time       `json:"cancelledAtUtc"`
	CompletedByUserID *uuid.UUID       `json:"completedByUserId"`
	CompletedAtUTC    *time.Time       `json:"completedAtUtc"`
	FreedByUserID     *uuid.UUID       `json:"freedByUserId"`
	FreedAtUTC        *time.Time       `json:"freedAtUtc"`
	RequestNote       *string          `json:"requestNote"`
}

type ListAssignmentsFilter struct {
	IncidentID, ResourceID, AgencyID *uuid.UUID
	Statuses                         []AssignmentStatus
}

type RequestAssignment struct {
	IncidentID, ResourceID, RequestedByUserID uuid.UUID
	RequestNote                               *string
}

func ValidateAssignmentStatus(status AssignmentStatus) error {
	switch status {
	case AssignmentStatusRequested, AssignmentStatusAccepted, AssignmentStatusRejected,
		AssignmentStatusCancelled, AssignmentStatusCompleted, AssignmentStatusFreed:
		return nil
	default:
		return fmt.Errorf("%w: unknown assignment status %q", ErrInvalidAssignment, status)
	}
}

func NewAssignment(request *RequestAssignment) (*Assignment, error) {
	if request == nil {
		return nil, errors.Join(ErrInvalidAssignment, ErrNilEntry)
	}
	assignment := &Assignment{ID: uuid.New(), IncidentID: request.IncidentID, ResourceID: request.ResourceID, RequestedByUserID: request.RequestedByUserID, Status: AssignmentStatusRequested, RequestNote: request.RequestNote}
	if err := validateAssignment(assignment); err != nil {
		return nil, err
	}
	return assignment, nil
}

func AcceptAssignment(assignment *Assignment, responderID uuid.UUID, now time.Time) (*Assignment, error) {
	return transitionAssignment(assignment, "accept", responderID, now, []AssignmentStatus{AssignmentStatusRequested}, func(updated *Assignment, actorID uuid.UUID, at time.Time) {
		updated.Status, updated.AcceptedByUserID, updated.AcceptedAtUTC = AssignmentStatusAccepted, &actorID, &at
	})
}

func RejectAssignment(assignment *Assignment, responderID uuid.UUID, now time.Time) (*Assignment, error) {
	return transitionAssignment(assignment, "reject", responderID, now, []AssignmentStatus{AssignmentStatusRequested}, func(updated *Assignment, actorID uuid.UUID, at time.Time) {
		updated.Status, updated.RejectedByUserID, updated.RejectedAtUTC = AssignmentStatusRejected, &actorID, &at
	})
}

func CancelAssignment(assignment *Assignment, actorID uuid.UUID, now time.Time) (*Assignment, error) {
	return transitionAssignment(assignment, "cancel", actorID, now, []AssignmentStatus{AssignmentStatusRequested, AssignmentStatusAccepted}, func(updated *Assignment, actorID uuid.UUID, at time.Time) {
		updated.Status, updated.CancelledByUserID, updated.CancelledAtUTC = AssignmentStatusCancelled, &actorID, &at
	})
}

func CompleteAssignment(assignment *Assignment, responderID uuid.UUID, now time.Time) (*Assignment, error) {
	return transitionAssignment(assignment, "complete", responderID, now, []AssignmentStatus{AssignmentStatusAccepted}, func(updated *Assignment, actorID uuid.UUID, at time.Time) {
		updated.Status, updated.CompletedByUserID, updated.CompletedAtUTC = AssignmentStatusCompleted, &actorID, &at
	})
}

func transitionAssignment(assignment *Assignment, action string, actorID uuid.UUID, now time.Time, permitted []AssignmentStatus, apply func(*Assignment, uuid.UUID, time.Time)) (*Assignment, error) {
	if err := validateAssignment(assignment); err != nil {
		return nil, err
	}
	if actorID == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignment, errors.New("actor user ID is required"))
	}
	for _, status := range permitted {
		if assignment.Status == status {
			updated := *assignment
			now = now.UTC()
			apply(&updated, actorID, now)
			return &updated, nil
		}
	}
	return nil, invalidAssignmentTransition(assignment.Status, action)
}

func validateAssignment(assignment *Assignment) error {
	if assignment == nil {
		return errors.Join(ErrInvalidAssignment, ErrNilEntry)
	}
	var err error
	if assignment.ID == uuid.Nil {
		err = errors.Join(err, errors.New("assignment ID is required"))
	}
	if assignment.IncidentID == uuid.Nil {
		err = errors.Join(err, errors.New("incident ID is required"))
	}
	if assignment.ResourceID == uuid.Nil {
		err = errors.Join(err, errors.New("resource ID is required"))
	}
	if assignment.RequestedByUserID == uuid.Nil {
		err = errors.Join(err, errors.New("requesting user ID is required"))
	}
	if statusErr := ValidateAssignmentStatus(assignment.Status); statusErr != nil {
		err = errors.Join(err, statusErr)
	}
	if err != nil {
		return errors.Join(ErrInvalidAssignment, err)
	}
	return nil
}

func invalidAssignmentTransition(status AssignmentStatus, action string) error {
	return fmt.Errorf("%w: cannot %s an assignment in %s", ErrInvalidAssignmentState, action, status)
}
