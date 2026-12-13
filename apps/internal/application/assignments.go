package application

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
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

type TransitionAssignmentCommand struct {
	ID     uuid.UUID
	Action domain.AssignmentAction
}

type AssignmentService struct {
	store  *postgres.Store
	logger *slog.Logger
	tracer trace.Tracer
}

func NewAssignmentService(store *postgres.Store, logger *slog.Logger, tracer trace.Tracer) *AssignmentService {
	return &AssignmentService{store: store, logger: logger.With("layer", "application", "component", "application"), tracer: tracer}
}

func (s AssignmentService) GetAssignment(ctx context.Context, identity support.Identity, id uuid.UUID) (*domain.Assignment, error) {
	user, err := s.assignmentUser(ctx, identity, support.ActionReadAssignments)
	if err != nil {
		return nil, err
	}
	assignment, err := s.visibleAssignment(ctx, user, id)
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
	filter := domain.ListAssignmentsFilter{
		IncidentID: command.IncidentID,
		ResourceID: command.ResourceID, AgencyID: command.AgencyID, Statuses: statuses,
	}
	assignments, err := s.visibleAssignments(ctx, user, filter)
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
	incident, err := s.store.GetIncident(ctx, domain.IncidentID(incidentID), incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if incident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	assignment, err := s.store.RequestAssignment(ctx, &domain.RequestAssignment{IncidentID: incidentID, ResourceID: resourceID, RequestedByUserID: user.ID, RequestNote: requestNote})
	if err != nil {
		return nil, err
	}
	return assignment, nil
}

func (s AssignmentService) TransitionAssignment(ctx context.Context, identity support.Identity, command TransitionAssignmentCommand) (_ *domain.Assignment, err error) {
	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}

	role := support.Role(user.Role)
	var authorizationAction support.Action
	switch command.Action {
	case domain.AssignmentActionAccept, domain.AssignmentActionReject:
		authorizationAction = support.ActionRespondToAssignment
	case domain.AssignmentActionCancel:
		authorizationAction = support.ActionCancelAssignment
	case domain.AssignmentActionComplete:
		authorizationAction = support.ActionCompleteAssignment
	default:
		return nil, ErrInvalidEntry
	}
	if err = support.Authorize(role, authorizationAction); err != nil {
		return nil, err
	}
	if command.Action != domain.AssignmentActionAccept {
		return s.store.TransitionAssignment(ctx, command.ID, command.Action, user.ID, role == support.RoleDispatcher)
	}

	var result *domain.Assignment
	err = s.store.WithinTransaction(ctx, func(tx context.Context) error {
		updated, err := s.store.TransitionAssignment(tx, command.ID, command.Action, user.ID, false)
		if err != nil {
			return err
		}
		incident, err := s.store.GetIncident(tx, domain.IncidentID(updated.IncidentID), incidentVisibilityScope(user))
		if err != nil {
			return err
		}
		if incident.Status == domain.IncidentStatusOpen {
			if _, err := s.store.TransitionIncident(tx, incident.ID, domain.IncidentActionStart, user.ID); err != nil {
				return err
			}
		}
		result = updated
		return nil
	})
	return result, err
}

func (s AssignmentService) assignmentUser(ctx context.Context, identity support.Identity, action support.Action) (*domain.User, error) {
	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err := support.Authorize(support.Role(user.Role), action); err != nil {
		return nil, err
	}
	return user, nil
}

func (s AssignmentService) visibleAssignment(ctx context.Context, user *domain.User, id uuid.UUID) (*domain.Assignment, error) {
	if support.Role(user.Role) == support.RoleDispatcher {
		return s.store.GetDispatcherAssignment(ctx, id, user.ID)
	}
	return s.store.GetResponderAssignment(ctx, id, user.ID)
}

func (s AssignmentService) visibleAssignments(ctx context.Context, user *domain.User, filter domain.ListAssignmentsFilter) ([]*domain.Assignment, error) {
	if support.Role(user.Role) == support.RoleDispatcher {
		return s.store.ListDispatcherAssignments(ctx, user.ID, filter)
	}
	return s.store.ListResponderAssignments(ctx, user.ID, filter)
}
