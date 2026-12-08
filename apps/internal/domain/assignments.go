package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidAssignment = errors.Join(ErrInvalidEntry, errors.New("assignment"))
var ErrAssignmentNotFound = errors.Join(ErrNotFound, errors.New("assignment"))
var ErrInvalidAssignmentState = errors.New("invalid assignment state")
var ErrInvalidAssignmentProposal = errors.Join(ErrInvalidEntry, errors.New("assignment proposal"))
var ErrAssignmentProposalNotFound = errors.Join(ErrNotFound, errors.New("assignment proposal"))
var ErrNotImplemented = errors.New("assignment domain operation not implemented")

type (
	AssignmentID             uuid.UUID
	AssignmentStatus         string
	AssignmentAction         string
	AssignmentProposalID     uuid.UUID
	AssignmentProposalStatus string
	AssignmentProposalAction string
)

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

const (
	AssignmentProposalStatusSubmitted AssignmentProposalStatus = "submitted"
	AssignmentProposalStatusConfirmed AssignmentProposalStatus = "confirmed"
	AssignmentProposalStatusRejected  AssignmentProposalStatus = "rejected"
)

const (
	AssignmentProposalActionConfirm AssignmentProposalAction = "confirm"
	AssignmentProposalActionReject  AssignmentProposalAction = "reject"
)

type Assignment struct {
	ID                AssignmentID
	IncidentID        uuid.UUID
	ResourceID        uuid.UUID
	ResourceAgencyID  uuid.UUID
	Status            AssignmentStatus
	RequestedByUserID uuid.UUID
	RequestedAtUTC    time.Time
	AcceptedByUserID  *uuid.UUID
	AcceptedAtUTC     *time.Time
	RejectedByUserID  *uuid.UUID
	RejectedAtUTC     *time.Time
	CancelledByUserID *uuid.UUID
	CancelledAtUTC    *time.Time
	CompletedByUserID *uuid.UUID
	CompletedAtUTC    *time.Time
	FreedByUserID     *uuid.UUID
	FreedAtUTC        *time.Time
	ETAUTC            *time.Time
	RequestNote       Option[string]
}

type AssignmentVisibilityScope struct {
	UserID   uuid.UUID
	AgencyID uuid.UUID
}

type AssignmentCursor struct {
	RequestedAtUTC time.Time
	ID             AssignmentID
}

type ListAssignmentsDom struct {
	Scope      AssignmentVisibilityScope
	IncidentID *uuid.UUID
	ResourceID *uuid.UUID
	OperatorID *uuid.UUID
	AgencyID   *uuid.UUID
	Statuses   []AssignmentStatus
	Limit      int
	Cursor     *AssignmentCursor
}

type RequestAssignmentDom struct {
	IncidentID        uuid.UUID
	ResourceID        uuid.UUID
	RequestedByUserID uuid.UUID
	RequestNote       Option[string]
}

type AssignmentCrewMember struct {
	ID              uuid.UUID
	AssignmentID    AssignmentID
	UserID          uuid.UUID
	AddedByUserID   uuid.UUID
	JoinedAtUTC     time.Time
	LeftAtUTC       *time.Time
	RemovedByUserID *uuid.UUID
}

type AssignmentCrewCursor struct {
	JoinedAtUTC time.Time
	ID          uuid.UUID
}

type ListAssignmentCrewDom struct {
	AssignmentID AssignmentID
	Limit        int
	Cursor       *AssignmentCrewCursor
}

type AddAssignmentCrewMemberDom struct {
	AssignmentID  AssignmentID
	UserID        uuid.UUID
	AddedByUserID uuid.UUID
}

type RemoveAssignmentCrewMemberDom struct {
	AssignmentID    AssignmentID
	UserID          uuid.UUID
	RemovedByUserID uuid.UUID
}

type AssignmentProposal struct {
	ID               AssignmentProposalID
	IncidentID       uuid.UUID
	ResourceID       uuid.UUID
	ProposedByUserID uuid.UUID
	RequestNote      Option[string]
	Status           AssignmentProposalStatus
	CreatedAtUTC     time.Time
	DecidedAtUTC     *time.Time
	DecidedByUserID  *uuid.UUID
}

type AssignmentProposalCursor struct {
	CreatedAtUTC time.Time
	ID           AssignmentProposalID
}

type ListAssignmentProposalsDom struct {
	IncidentID uuid.UUID
	Limit      int
	Cursor     *AssignmentProposalCursor
}

type CreateAssignmentProposalDom struct {
	IncidentID       uuid.UUID
	ResourceID       uuid.UUID
	ProposedByUserID uuid.UUID
	RequestNote      Option[string]
}

func ValidateAssignment(*Assignment) error {
	return ErrNotImplemented
}

func RequestAssignment(*RequestAssignmentDom) (*Assignment, error) {
	return nil, ErrNotImplemented
}

func TransitionAssignment(*Assignment, AssignmentAction, uuid.UUID, *time.Time, time.Time) (*Assignment, error) {
	return nil, ErrNotImplemented
}

func ValidateAssignmentProposal(*AssignmentProposal) error {
	return ErrNotImplemented
}

func CreateAssignmentProposal(*CreateAssignmentProposalDom) (*AssignmentProposal, error) {
	return nil, ErrNotImplemented
}

func DecideAssignmentProposal(*AssignmentProposal, AssignmentProposalAction, uuid.UUID, time.Time) (*AssignmentProposal, error) {
	return nil, ErrNotImplemented
}
