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
	UserID                   uuid.UUID
	AgencyID                 uuid.UUID
	IncludeIncidentOwner     bool
	IncludeMannedResource    bool
	IncludeAcceptedResponder bool
	IncludeActiveCrew        bool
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

func ValidateAssignment(assignment *Assignment) error {
	if assignment == nil {
		return errors.Join(ErrInvalidAssignment, ErrNilEntry)
	}
	var err error
	if uuid.UUID(assignment.ID) == uuid.Nil {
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

func ValidateAssignmentStatus(status AssignmentStatus) error {
	switch status {
	case AssignmentStatusRequested, AssignmentStatusAccepted, AssignmentStatusRejected,
		AssignmentStatusCancelled, AssignmentStatusCompleted, AssignmentStatusFreed:
		return nil
	default:
		return fmt.Errorf("%w: unknown assignment status %q", ErrInvalidAssignment, status)
	}
}

func RequestAssignment(request *RequestAssignmentDom) (*Assignment, error) {
	if request == nil {
		return nil, errors.Join(ErrInvalidAssignment, ErrNilEntry)
	}
	assignment := &Assignment{
		ID:                AssignmentID(uuid.New()),
		IncidentID:        request.IncidentID,
		ResourceID:        request.ResourceID,
		RequestedByUserID: request.RequestedByUserID,
		Status:            AssignmentStatusRequested,
		RequestNote:       request.RequestNote,
	}
	if err := ValidateAssignment(assignment); err != nil {
		return nil, err
	}
	return assignment, nil
}

func TransitionAssignment(assignment *Assignment, action AssignmentAction, actorUserID uuid.UUID, eta *time.Time, now time.Time) (*Assignment, error) {
	if err := ValidateAssignment(assignment); err != nil {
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
		transitioned.Status = AssignmentStatusAccepted
		transitioned.AcceptedByUserID = &actorUserID
		transitioned.AcceptedAtUTC = &now
		transitioned.ETAUTC = eta
	case AssignmentActionReject:
		if assignment.Status != AssignmentStatusRequested {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status = AssignmentStatusRejected
		transitioned.RejectedByUserID = &actorUserID
		transitioned.RejectedAtUTC = &now
	case AssignmentActionCancel:
		if assignment.Status != AssignmentStatusRequested && assignment.Status != AssignmentStatusAccepted {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status = AssignmentStatusCancelled
		transitioned.CancelledByUserID = &actorUserID
		transitioned.CancelledAtUTC = &now
	case AssignmentActionComplete:
		if assignment.Status != AssignmentStatusAccepted {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status = AssignmentStatusCompleted
		transitioned.CompletedByUserID = &actorUserID
		transitioned.CompletedAtUTC = &now
	case AssignmentActionFree:
		if assignment.Status != AssignmentStatusRequested && assignment.Status != AssignmentStatusAccepted {
			return nil, invalidAssignmentTransition(assignment.Status, action)
		}
		transitioned.Status = AssignmentStatusFreed
		transitioned.FreedByUserID = &actorUserID
		transitioned.FreedAtUTC = &now
	default:
		return nil, invalidAssignmentTransition(assignment.Status, action)
	}
	return &transitioned, nil
}

func NewAcceptingCrewMember(assignmentID AssignmentID, userID uuid.UUID, now time.Time) (*AssignmentCrewMember, error) {
	if uuid.UUID(assignmentID) == uuid.Nil || userID == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignment, errors.New("assignment and user IDs are required"))
	}
	return &AssignmentCrewMember{
		ID: uuid.New(), AssignmentID: assignmentID, UserID: userID, AddedByUserID: userID, JoinedAtUTC: now.UTC(),
	}, nil
}

func AddAssignmentCrewMember(member *AddAssignmentCrewMemberDom, now time.Time) (*AssignmentCrewMember, error) {
	if member == nil || uuid.UUID(member.AssignmentID) == uuid.Nil || member.UserID == uuid.Nil || member.AddedByUserID == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignment, errors.New("assignment, crew member, and actor IDs are required"))
	}
	return &AssignmentCrewMember{
		ID: uuid.New(), AssignmentID: member.AssignmentID, UserID: member.UserID,
		AddedByUserID: member.AddedByUserID, JoinedAtUTC: now.UTC(),
	}, nil
}

func RemoveAssignmentCrewMember(member *AssignmentCrewMember, removal *RemoveAssignmentCrewMemberDom, now time.Time) (*AssignmentCrewMember, error) {
	if member == nil || removal == nil || member.AssignmentID != removal.AssignmentID || member.UserID != removal.UserID || removal.RemovedByUserID == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignment, errors.New("invalid crew-member removal"))
	}
	if member.LeftAtUTC != nil {
		return nil, fmt.Errorf("%w: crew member is already removed", ErrInvalidAssignmentState)
	}
	removed := *member
	now = now.UTC()
	removed.LeftAtUTC = &now
	removed.RemovedByUserID = &removal.RemovedByUserID
	return &removed, nil
}

func ValidateAssignmentProposal(proposal *AssignmentProposal) error {
	if proposal == nil {
		return errors.Join(ErrInvalidAssignmentProposal, ErrNilEntry)
	}
	var err error
	if uuid.UUID(proposal.ID) == uuid.Nil || proposal.IncidentID == uuid.Nil || proposal.ResourceID == uuid.Nil || proposal.ProposedByUserID == uuid.Nil {
		err = errors.Join(err, errors.New("proposal IDs are required"))
	}
	switch proposal.Status {
	case AssignmentProposalStatusSubmitted, AssignmentProposalStatusConfirmed, AssignmentProposalStatusRejected:
	default:
		err = errors.Join(err, fmt.Errorf("unknown proposal status %q", proposal.Status))
	}
	if err != nil {
		return errors.Join(ErrInvalidAssignmentProposal, err)
	}
	return nil
}

func CreateAssignmentProposal(request *CreateAssignmentProposalDom) (*AssignmentProposal, error) {
	if request == nil {
		return nil, errors.Join(ErrInvalidAssignmentProposal, ErrNilEntry)
	}
	proposal := &AssignmentProposal{
		ID: uuid.New(), IncidentID: request.IncidentID, ResourceID: request.ResourceID,
		ProposedByUserID: request.ProposedByUserID, RequestNote: request.RequestNote,
		Status: AssignmentProposalStatusSubmitted,
	}
	if err := ValidateAssignmentProposal(proposal); err != nil {
		return nil, err
	}
	return proposal, nil
}

func DecideAssignmentProposal(proposal *AssignmentProposal, action AssignmentProposalAction, actorUserID uuid.UUID, now time.Time) (*AssignmentProposal, error) {
	if err := ValidateAssignmentProposal(proposal); err != nil {
		return nil, err
	}
	if proposal.Status != AssignmentProposalStatusSubmitted || actorUserID == uuid.Nil {
		return nil, errors.Join(ErrInvalidAssignmentProposal, errors.New("only a submitted proposal can be decided by a user"))
	}
	decided := *proposal
	switch action {
	case AssignmentProposalActionConfirm:
		decided.Status = AssignmentProposalStatusConfirmed
	case AssignmentProposalActionReject:
		decided.Status = AssignmentProposalStatusRejected
	default:
		return nil, errors.Join(ErrInvalidAssignmentProposal, fmt.Errorf("unknown proposal action %q", action))
	}
	now = now.UTC()
	decided.DecidedAtUTC = &now
	decided.DecidedByUserID = &actorUserID
	return &decided, nil
}

func invalidAssignmentTransition(status AssignmentStatus, action AssignmentAction) error {
	return fmt.Errorf("%w: cannot %s an assignment in %s", ErrInvalidAssignmentState, action, status)
}
