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
type AssignmentAction string

const (
	AssignmentStatusRequested AssignmentStatus = "requested"
	AssignmentStatusAccepted  AssignmentStatus = "accepted"
	AssignmentStatusRejected  AssignmentStatus = "rejected"
	AssignmentStatusCancelled AssignmentStatus = "cancelled"
	AssignmentStatusCompleted AssignmentStatus = "completed"
	AssignmentStatusFreed     AssignmentStatus = "freed"
)

const (
	AssignmentActionAccept   AssignmentAction = "accept"
	AssignmentActionReject   AssignmentAction = "reject"
	AssignmentActionCancel   AssignmentAction = "cancel"
	AssignmentActionComplete AssignmentAction = "complete"
	AssignmentActionFree     AssignmentAction = "free"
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

type AssignmentVisibilityScope struct {
	UserID                   uuid.UUID
	IncludeIncidentOwner     bool
	IncludeMannedResource    bool
	IncludeAcceptedResponder bool
}

type ListAssignmentsFilter struct {
	Scope                            AssignmentVisibilityScope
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

func TransitionAssignment(assignment *Assignment, action AssignmentAction, actorUserID uuid.UUID, now time.Time) (*Assignment, error) {
	if err := validateAssignment(assignment); err != nil {
		return nil, err
	}
	if actorUserID == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignment, errors.New("actor user ID is required"))
	}
	transitioned := *assignment
	now = now.UTC()
	switch action {
	case AssignmentActionAccept:
		if assignment.Status != AssignmentStatusRequested {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status, transitioned.AcceptedByUserID, transitioned.AcceptedAtUTC = AssignmentStatusAccepted, &actorUserID, &now
	case AssignmentActionReject:
		if assignment.Status != AssignmentStatusRequested {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status, transitioned.RejectedByUserID, transitioned.RejectedAtUTC = AssignmentStatusRejected, &actorUserID, &now
	case AssignmentActionCancel:
		if assignment.Status != AssignmentStatusRequested && assignment.Status != AssignmentStatusAccepted {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status, transitioned.CancelledByUserID, transitioned.CancelledAtUTC = AssignmentStatusCancelled, &actorUserID, &now
	case AssignmentActionComplete:
		if assignment.Status != AssignmentStatusAccepted {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status, transitioned.CompletedByUserID, transitioned.CompletedAtUTC = AssignmentStatusCompleted, &actorUserID, &now
	case AssignmentActionFree:
		if assignment.Status != AssignmentStatusRequested && assignment.Status != AssignmentStatusAccepted {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status, transitioned.FreedByUserID, transitioned.FreedAtUTC = AssignmentStatusFreed, &actorUserID, &now
	default:
		return nil, invalidAssignmentTransition(assignment.Status, action)
	}
	return &transitioned, nil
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

func invalidAssignmentTransition(status AssignmentStatus, action AssignmentAction) error {
	return fmt.Errorf("%w: cannot %s an assignment in %s", ErrInvalidAssignmentState, action, status)
}
