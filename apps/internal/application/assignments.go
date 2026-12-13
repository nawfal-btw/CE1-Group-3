package application

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type ListAssignmentsCommand struct {
	IncidentID, ResourceID, AgencyID *uuid.UUID
	Statuses                         []string
}

type ListAssignmentsResult struct {
	Assignments []*domain.Assignment `json:"assignments"`
}

// AssignmentRepository is owned by the application layer. Its domain DTOs keep persistence
// translation at the repository boundary.
type AssignmentRepository interface {
	GetAssignment(context.Context, uuid.UUID, domain.AssignmentVisibilityScope) (*domain.Assignment, error)
	ListAssignments(context.Context, domain.ListAssignmentsFilter) ([]*domain.Assignment, error)
	RequestAssignment(context.Context, *domain.RequestAssignment) (*domain.Assignment, error)
	TransitionAssignment(context.Context, uuid.UUID, domain.AssignmentAction, uuid.UUID) (*domain.Assignment, error)
}

// TransactionManager is application-owned so multi-resource use cases can define their
// atomic boundary without depending on a database package.
type TransactionManager interface {
	WithinTransaction(context.Context, func(context.Context) error) error
}

type AssignmentService struct {
	assignmentRepository AssignmentRepository
	incidentRepository   IncidentRepository
	userRepository       UserRepository
	transactionManager   TransactionManager
	logger               *slog.Logger
	tracer               trace.Tracer
}

func NewAssignmentService(
	assignmentRepository AssignmentRepository,
	incidentRepository IncidentRepository,
	userRepository UserRepository,
	transactionManager TransactionManager,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AssignmentService {
	return &AssignmentService{
		assignmentRepository: assignmentRepository,
		incidentRepository:   incidentRepository,
		userRepository:       userRepository,
		transactionManager:   transactionManager,
		logger:               logger.With("layer", "application"),
		tracer:               tracer,
	}
}

func (s AssignmentService) GetAssignment(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Assignment, error) {
	user, err := s.assignmentUser(ctx, identity, support.ActionReadAssignments)
	if err != nil {
		return nil, err
	}
	assignment, err := s.assignmentRepository.GetAssignment(ctx, id, assignmentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	return assignment, nil
}

func (s AssignmentService) ListAssignments(ctx context.Context, identity support.Identity, command ListAssignmentsCommand) (*ListAssignmentsResult, error) {
	user, err := s.assignmentUser(ctx, identity, support.ActionReadAssignments)
	if err != nil {
		return nil, err
	}
	statuses := make([]domain.AssignmentStatus, len(command.Statuses))
	for i, status := range command.Statuses {
		statuses[i] = domain.AssignmentStatus(status)
		if err := domain.ValidateAssignmentStatus(statuses[i]); err != nil {
			return nil, err
		}
	}
	assignments, err := s.assignmentRepository.ListAssignments(ctx, domain.ListAssignmentsFilter{
		Scope: assignmentVisibilityScope(user), IncidentID: command.IncidentID,
		ResourceID: command.ResourceID, AgencyID: command.AgencyID, Statuses: statuses,
	})
	if err != nil {
		return nil, err
	}
	return &ListAssignmentsResult{Assignments: assignments}, nil
}

func (s AssignmentService) RequestAssignment(ctx context.Context, identity support.Identity, incidentID, resourceID uuid.UUID, requestNote *string) (*domain.Assignment, error) {
	user, err := s.assignmentUser(ctx, identity, support.ActionRequestAssignment)
	if err != nil {
		return nil, err
	}
	incident, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(incidentID), incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if incident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	assignment, err := s.assignmentRepository.RequestAssignment(ctx, &domain.RequestAssignment{IncidentID: incidentID, ResourceID: resourceID, RequestedByUserID: user.ID, RequestNote: requestNote})
	if err != nil {
		return nil, err
	}
	return assignment, nil
}

func (s AssignmentService) AcceptAssignment(ctx context.Context, identity support.Identity, assignmentID uuid.UUID) (_ *domain.Assignment, err error) {
	user, err := s.assignmentUser(ctx, identity, support.ActionRespondToAssignment)
	if err != nil {
		return nil, err
	}
	var result *domain.Assignment
	err = s.transactionManager.WithinTransaction(ctx, func(tx context.Context) error {
		assignment, err := s.assignmentRepository.GetAssignment(tx, assignmentID, assignmentVisibilityScope(user))
		if err != nil {
			return err
		}
		updated, err := s.assignmentRepository.TransitionAssignment(tx, assignment.ID, domain.AssignmentActionAccept, user.ID)
		if err != nil {
			return err
		}
		incident, err := s.incidentRepository.GetIncident(tx, domain.IncidentID(updated.IncidentID), incidentVisibilityScope(user))
		if err != nil {
			return err
		}
		if incident.Status == domain.IncidentStatusOpen {
			if _, err := s.incidentRepository.TransitionIncident(tx, incident.ID, domain.IncidentActionStart, user.ID); err != nil {
				return err
			}
		}
		result = updated
		return nil
	})
	return result, err
}

func (s AssignmentService) RejectAssignment(ctx context.Context, identity support.Identity, assignmentID uuid.UUID) (*domain.Assignment, error) {
	return s.transitionAssignment(ctx, identity, assignmentID, support.ActionRespondToAssignment, domain.AssignmentActionReject)
}

func (s AssignmentService) CancelAssignment(ctx context.Context, identity support.Identity, assignmentID uuid.UUID) (*domain.Assignment, error) {
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionCancelAssignment); err != nil {
		return nil, err
	}
	assignment, err := s.assignmentRepository.GetAssignment(ctx, assignmentID, assignmentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if support.Role(user.Role) == support.RoleResponder && (assignment.AcceptedByUserID == nil || *assignment.AcceptedByUserID != user.ID) {
		return nil, support.ErrUnauthorized
	}
	return s.transitionAssignment(ctx, identity, assignmentID, support.ActionCancelAssignment, domain.AssignmentActionCancel)
}

func (s AssignmentService) CompleteAssignment(ctx context.Context, identity support.Identity, assignmentID uuid.UUID) (*domain.Assignment, error) {
	return s.transitionAssignment(ctx, identity, assignmentID, support.ActionCompleteAssignment, domain.AssignmentActionComplete)
}

func (s AssignmentService) assignmentUser(ctx context.Context, identity support.Identity, action support.Action) (*domain.User, error) {
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err := support.Authorize(support.Role(user.Role), action); err != nil {
		return nil, err
	}
	return user, nil
}

func assignmentVisibilityScope(user *domain.User) domain.AssignmentVisibilityScope {
	scope := domain.AssignmentVisibilityScope{UserID: user.ID}
	if support.Role(user.Role) == support.RoleDispatcher {
		scope.IncludeIncidentOwner = true
	}
	if support.Role(user.Role) == support.RoleResponder {
		scope.IncludeMannedResource, scope.IncludeAcceptedResponder = true, true
	}
	return scope
}

func (s AssignmentService) transitionAssignment(ctx context.Context, identity support.Identity, id uuid.UUID, authorizationAction support.Action, action domain.AssignmentAction) (*domain.Assignment, error) {
	user, err := s.assignmentUser(ctx, identity, authorizationAction)
	if err != nil {
		return nil, err
	}
	assignment, err := s.assignmentRepository.GetAssignment(ctx, id, assignmentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if (action == domain.AssignmentActionComplete || action == domain.AssignmentActionCancel && support.Role(user.Role) == support.RoleResponder) && (assignment.AcceptedByUserID == nil || *assignment.AcceptedByUserID != user.ID) {
		return nil, support.ErrUnauthorized
	}
	updated, err := s.assignmentRepository.TransitionAssignment(ctx, assignment.ID, action, user.ID)
	if err != nil {
		return nil, err
	}
	return updated, nil
}
