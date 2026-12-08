// This file implements assignment management use cases. It coordinates assignment domain rules
// and persistence while keeping transport and repository concerns outside the application layer.
package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

// Re-exported so the transport layer can map them to HTTP codes without importing the domain.
var (
	ErrInvalidAssignment  = domain.ErrInvalidAssignment
	ErrAssignmentNotFound = domain.ErrAssignmentNotFound
	ErrAssignmentConflict = domain.ErrAssignmentConflict
	ErrResourceBusy       = domain.ErrResourceBusy
	ErrResourceNotFound   = domain.ErrResourceNotFound
)

type RequestAssignmentCommand struct {
	IncidentID uuid.UUID
	ResourceID uuid.UUID
	OperatorID *uuid.UUID
}

type AcceptAssignmentCommand struct {
	ID  uuid.UUID
	ETA *time.Time
}

type Assignment struct {
	ID               uuid.UUID
	IncidentID       uuid.UUID
	ResourceID       uuid.UUID
	ResourceAgencyID uuid.UUID
	OperatorID       *uuid.UUID
	Status           string
	ETA              *time.Time
	RequestedBy      uuid.UUID
	RequestedAt      time.Time
	RespondedBy      *uuid.UUID
	RespondedAt      *time.Time
	EndedAt          *time.Time
}

// AssignmentRepository is what the service needs from storage. It is defined here, in the
// application layer, with domain types in and out (see cmon.md); the PostgreSQL implementation
// in repository/postgres satisfies it, and main.go passes that implementation in.
type AssignmentRepository interface {
	RequestAssignment(ctx context.Context, assignment *domain.Assignment) error
	GetAssignment(ctx context.Context, id domain.AssignmentID) (*domain.Assignment, bool, error)
	SaveAssignmentStatus(ctx context.Context, assignment *domain.Assignment, previousStatus domain.AssignmentStatus) (bool, error)
	ListIncidentAssignments(ctx context.Context, incidentID domain.IncidentID) ([]*domain.Assignment, error)
	ListResourceAssignments(ctx context.Context, resourceID uuid.UUID) ([]*domain.Assignment, error)
	ListOperatorAssignments(ctx context.Context, operatorID uuid.UUID) ([]*domain.Assignment, error)
	ListActiveAssignments(ctx context.Context) ([]*domain.Assignment, error)
}

type AssignmentService struct {
	assignmentRepository AssignmentRepository
	userRepository       UserRepository
	logger               *slog.Logger
	tracer               trace.Tracer
	now                  func() time.Time
}

func NewAssignmentService(
	assignmentRepository AssignmentRepository,
	userRepository UserRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AssignmentService {
	return &AssignmentService{
		assignmentRepository: assignmentRepository,
		userRepository:       userRepository,
		logger:               logger.With("layer", "application"),
		tracer:               tracer,
		now:                  func() time.Time { return time.Now().UTC() },
	}
}

// RequestAssignment asks for a resource to be sent to an incident. The identity is the dispatcher.
func (s AssignmentService) RequestAssignment(ctx context.Context, identity support.Identity, input RequestAssignmentCommand) (result *Assignment, err error) {
	ctx, span := s.tracer.Start(ctx, "application.RequestAssignment")
	defer func() { support.EndSpan(span, err) }()
	logger := support.AddPersistentAttributes(ctx, s.logger, "application")

	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionRequestAssignment); err != nil {
		logger.WarnContext(ctx, "assignment request denied", "error", err)
		return nil, err
	}
	assignment, err := domain.RequestAssignment(domain.IncidentID(input.IncidentID), input.ResourceID, input.OperatorID, identity.SubjectID, s.now())
	if err != nil {
		logger.WarnContext(ctx, "assignment request invalid", "error", err)
		return nil, err
	}
	if err = s.assignmentRepository.RequestAssignment(ctx, assignment); err != nil {
		return nil, err
	}
	logger.InfoContext(ctx, "assignment requested", "assignment_id", assignment.ID, "incident_id", input.IncidentID, "resource_id", input.ResourceID)
	// Read it back so the response includes what the database adds (the resource's agency).
	stored, err := s.loadAssignment(ctx, uuid.UUID(assignment.ID))
	if err != nil {
		return nil, err
	}
	return fromDomainAssignment(stored), nil
}

func (s AssignmentService) GetAssignment(ctx context.Context, identity support.Identity, id uuid.UUID) (result *Assignment, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetAssignment")
	defer func() { support.EndSpan(span, err) }()

	assignment, err := s.loadAssignment(ctx, id)
	if err != nil {
		return nil, err
	}
	return fromDomainAssignment(assignment), nil
}

// AcceptAssignment: an operator of the resource's agency agrees to send it.
func (s AssignmentService) AcceptAssignment(ctx context.Context, identity support.Identity, input AcceptAssignmentCommand) (*Assignment, error) {
	return s.changeStatus(ctx, "application.AcceptAssignment", identity, support.ActionRespondToAssignment, true, input.ID, func(a domain.Assignment, now time.Time) (domain.Assignment, error) {
		return a.Accept(identity.SubjectID, input.ETA, now)
	})
}

// RejectAssignment: an operator of the resource's agency refuses to send it.
func (s AssignmentService) RejectAssignment(ctx context.Context, identity support.Identity, id uuid.UUID) (*Assignment, error) {
	return s.changeStatus(ctx, "application.RejectAssignment", identity, support.ActionRespondToAssignment, true, id, func(a domain.Assignment, now time.Time) (domain.Assignment, error) {
		return a.Reject(identity.SubjectID, now)
	})
}

// CancelAssignment: the dispatcher withdraws the request, before or after it was accepted.
func (s AssignmentService) CancelAssignment(ctx context.Context, identity support.Identity, id uuid.UUID) (*Assignment, error) {
	return s.changeStatus(ctx, "application.CancelAssignment", identity, support.ActionCancelAssignment, false, id, func(a domain.Assignment, now time.Time) (domain.Assignment, error) {
		return a.Cancel(now)
	})
}

// CompleteAssignment: an operator of the resource's agency reports the work is done.
func (s AssignmentService) CompleteAssignment(ctx context.Context, identity support.Identity, id uuid.UUID) (*Assignment, error) {
	return s.changeStatus(ctx, "application.CompleteAssignment", identity, support.ActionCompleteAssignment, true, id, func(a domain.Assignment, now time.Time) (domain.Assignment, error) {
		return a.Complete(now)
	})
}

func (s AssignmentService) ListIncidentAssignments(ctx context.Context, identity support.Identity, incidentID uuid.UUID) ([]*Assignment, error) {
	return s.list(ctx, "application.ListIncidentAssignments", func(ctx context.Context) ([]*domain.Assignment, error) {
		return s.assignmentRepository.ListIncidentAssignments(ctx, domain.IncidentID(incidentID))
	})
}

func (s AssignmentService) ListResourceAssignments(ctx context.Context, identity support.Identity, resourceID uuid.UUID) ([]*Assignment, error) {
	return s.list(ctx, "application.ListResourceAssignments", func(ctx context.Context) ([]*domain.Assignment, error) {
		return s.assignmentRepository.ListResourceAssignments(ctx, resourceID)
	})
}

func (s AssignmentService) ListOperatorAssignments(ctx context.Context, identity support.Identity, operatorID uuid.UUID) ([]*Assignment, error) {
	return s.list(ctx, "application.ListOperatorAssignments", func(ctx context.Context) ([]*domain.Assignment, error) {
		return s.assignmentRepository.ListOperatorAssignments(ctx, operatorID)
	})
}

// ListAssignments returns the assignments that need operational attention: the active ones.
// TODO(auth): limit to assignments visible to the requester's dispatch centre and agencies.
func (s AssignmentService) ListAssignments(ctx context.Context, identity support.Identity) ([]*Assignment, error) {
	return s.list(ctx, "application.ListAssignments", s.assignmentRepository.ListActiveAssignments)
}

// changeStatus is shared by accept, reject, cancel and complete. They only differ in which
// action they need permission for and which domain method they call (the change function).
//
// Steps: check the role -> load -> (if ownAgencyOnly) check the resource belongs to the user's
// agency -> apply the domain rule -> save only if nobody changed the assignment meanwhile.
func (s AssignmentService) changeStatus(ctx context.Context, spanName string, identity support.Identity, action support.Action, ownAgencyOnly bool,
	id uuid.UUID, change func(domain.Assignment, time.Time) (domain.Assignment, error)) (result *Assignment, err error) {
	ctx, span := s.tracer.Start(ctx, spanName)
	defer func() { support.EndSpan(span, err) }()
	logger := support.AddPersistentAttributes(ctx, s.logger, "application")

	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), action); err != nil {
		logger.WarnContext(ctx, "assignment status change denied", "assignment_id", id, "error", err)
		return nil, err
	}
	current, err := s.loadAssignment(ctx, id)
	if err != nil {
		return nil, err
	}
	if ownAgencyOnly {
		if err = support.RequireOwnAgency(user.AgencyID, current.ResourceAgencyID); err != nil {
			logger.WarnContext(ctx, "assignment status change denied", "assignment_id", id, "error", err)
			return nil, err
		}
	}
	updated, err := change(*current, s.now())
	if err != nil {
		logger.WarnContext(ctx, "assignment status change refused", "assignment_id", id, "status", current.Status, "error", err)
		return nil, err
	}
	saved, err := s.assignmentRepository.SaveAssignmentStatus(ctx, &updated, current.Status)
	if err != nil {
		return nil, err
	}
	if !saved {
		// Someone else changed the assignment between our read and our write.
		err = fmt.Errorf("%w: assignment was changed by someone else, reload and try again", ErrAssignmentConflict)
		return nil, err
	}
	logger.InfoContext(ctx, "assignment status changed", "assignment_id", id, "from", current.Status, "to", updated.Status)
	return fromDomainAssignment(&updated), nil
}

func (s AssignmentService) loadAssignment(ctx context.Context, id uuid.UUID) (*domain.Assignment, error) {
	assignment, found, err := s.assignmentRepository.GetAssignment(ctx, domain.AssignmentID(id))
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrAssignmentNotFound
	}
	return assignment, nil
}

func (s AssignmentService) list(ctx context.Context, spanName string, load func(context.Context) ([]*domain.Assignment, error)) (result []*Assignment, err error) {
	ctx, span := s.tracer.Start(ctx, spanName)
	defer func() { support.EndSpan(span, err) }()

	assignments, err := load(ctx)
	if err != nil {
		return nil, err
	}
	result = make([]*Assignment, 0, len(assignments))
	for _, assignment := range assignments {
		result = append(result, fromDomainAssignment(assignment))
	}
	return result, nil
}

func fromDomainAssignment(a *domain.Assignment) *Assignment {
	return &Assignment{
		ID:               uuid.UUID(a.ID),
		IncidentID:       uuid.UUID(a.IncidentID),
		ResourceID:       a.ResourceID,
		ResourceAgencyID: a.ResourceAgencyID,
		OperatorID:       a.OperatorID,
		Status:           string(a.Status),
		ETA:              a.ETA,
		RequestedBy:      a.RequestedBy,
		RequestedAt:      a.RequestedAt,
		RespondedBy:      a.RespondedBy,
		RespondedAt:      a.RespondedAt,
		EndedAt:          a.EndedAt,
	}
}
