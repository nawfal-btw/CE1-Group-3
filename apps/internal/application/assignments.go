package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type AssignmentService struct {
	repo      *postgres.Repo
	incidents *IncidentService
}

const (
	assignmentStatusRequested = "requested"
	assignmentStatusAccepted  = "accepted"
	assignmentStatusRejected  = "rejected"
	assignmentStatusCancelled = "cancelled"
	assignmentStatusCompleted = "completed"
	assignmentStatusFreed     = "freed"

	assignmentActionAccept   = "accept"
	assignmentActionReject   = "reject"
	assignmentActionCancel   = "cancel"
	assignmentActionComplete = "complete"
)

func NewAssignmentService(repo *postgres.Repo, incidents *IncidentService) *AssignmentService {
	return &AssignmentService{repo: repo, incidents: incidents}
}

func (service AssignmentService) GetAssignment(ctx context.Context, identity support.Identity, assignmentID uuid.UUID) (*postgres.Assignment, error) {
	user, err := service.assignmentUser(ctx, identity, support.ActionReadAssignments)
	if err != nil {
		return nil, err
	}
	assignment, err := service.repo.GetAssignment(ctx, assignmentID, user.ID, support.Role(user.Role) == support.RoleDispatcher)
	return assignment, err
}

func (service AssignmentService) ListAssignments(ctx context.Context, identity support.Identity, incidentID, resourceID, agencyID *uuid.UUID, statuses []string) ([]*postgres.Assignment, error) {
	user, err := service.assignmentUser(ctx, identity, support.ActionReadAssignments)
	if err != nil {
		return nil, err
	}
	for _, status := range statuses {
		if !assignmentStatus(status) {
			return nil, ErrInvalidEntry
		}
	}
	assignments, err := service.repo.ListAssignments(ctx, user.ID, support.Role(user.Role) == support.RoleDispatcher, postgres.ListAssignmentsFilter{
		IncidentID: incidentID, ResourceID: resourceID, AgencyID: agencyID, Statuses: statuses,
	})
	if err != nil {
		return nil, err
	}
	return assignments, nil
}

func (service AssignmentService) RequestAssignment(ctx context.Context, identity support.Identity, incidentID, resourceID uuid.UUID, requestNote *string) (*postgres.Assignment, error) {
	user, err := service.assignmentUser(ctx, identity, support.ActionRequestAssignment)
	if err != nil {
		return nil, err
	}
	incident, err := service.repo.GetIncident(ctx, incidentID, incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if incident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	assignment, err := service.repo.RequestAssignment(ctx, &postgres.RequestAssignment{
		IncidentID: incidentID, ResourceID: resourceID, RequestedByUserID: user.ID, RequestNote: requestNote,
	})
	if err == nil {
		service.incidents.NotifyIncident(ctx, incidentID)
	}
	return assignment, err
}

func (service AssignmentService) TransitionAssignment(ctx context.Context, identity support.Identity, assignmentID uuid.UUID, action string) (*postgres.Assignment, error) {
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, err
	}
	if !authorizeAssignment(support.Role(user.Role), action) {
		return nil, support.ErrUnauthorized
	}

	var result *postgres.Assignment
	err = service.repo.WithinTransaction(ctx, func(transactionContext context.Context) error {
		assignment, err := service.repo.LockAssignmentForTransition(transactionContext, assignmentID, user.ID, support.Role(user.Role) == support.RoleDispatcher, action)
		if err != nil {
			return err
		}
		if user.Role == string(support.RoleResponder) {
			resource, err := service.repo.GetResource(transactionContext, assignment.ResourceID, user.AgencyID)
			if err != nil {
				return err
			}
			if node := support.DeviceNode(transactionContext); node == "" || resource.TailscaleNodeID == nil || *resource.TailscaleNodeID != node {
				return support.ErrUnauthorized
			}
		}
		if err := applyAssignmentTransition(assignment, action, user.ID); err != nil {
			return err
		}
		if err := service.repo.SaveAssignmentTransition(transactionContext, assignment); err != nil {
			return err
		}
		result = assignment
		if action != assignmentActionAccept {
			return nil
		}

		incident, err := service.repo.GetIncident(transactionContext, assignment.IncidentID, incidentVisibilityScope(user))
		if err != nil || incident.Status != incidentStatusOpen {
			return err
		}
		incident, err = service.repo.LockIncident(transactionContext, incident.ID)
		if err != nil {
			return err
		}
		if err := applyIncidentTransition(incident, incidentActionStart); err != nil {
			return err
		}
		return service.repo.SaveIncidentTransition(transactionContext, incident, user.ID, false)
	})
	if err == nil {
		service.incidents.NotifyIncident(ctx, result.IncidentID)
	}
	return result, err
}

func (service AssignmentService) assignmentUser(ctx context.Context, identity support.Identity, action support.Action) (*postgres.User, error) {
	user, err := loadUser(ctx, service.repo, identity)
	if err != nil {
		return nil, err
	}
	if err := support.Authorize(support.Role(user.Role), action); err != nil {
		return nil, err
	}
	return user, nil
}

func assignmentStatus(status string) bool {
	switch status {
	case assignmentStatusRequested, assignmentStatusAccepted, assignmentStatusRejected, assignmentStatusCancelled, assignmentStatusCompleted, assignmentStatusFreed:
		return true
	}
	return false
}

func authorizeAssignment(role support.Role, action string) bool {
	switch action {
	case assignmentActionAccept, assignmentActionReject, assignmentActionComplete:
		return role == support.RoleResponder
	case assignmentActionCancel:
		return role == support.RoleDispatcher || role == support.RoleResponder
	}
	return false
}

func nextAssignmentStatus(current, action string) (string, error) {
	switch action {
	case assignmentActionAccept:
		if current == assignmentStatusRequested {
			return assignmentStatusAccepted, nil
		}
	case assignmentActionReject:
		if current == assignmentStatusRequested {
			return assignmentStatusRejected, nil
		}
	case assignmentActionCancel:
		if current == assignmentStatusRequested || current == assignmentStatusAccepted {
			return assignmentStatusCancelled, nil
		}
	case assignmentActionComplete:
		if current == assignmentStatusAccepted {
			return assignmentStatusCompleted, nil
		}
	default:
		return "", fmt.Errorf("%w: unknown assignment action %q", ErrInvalidEntry, action)
	}
	return "", fmt.Errorf("%w: cannot %s an assignment in %s", ErrInvalidTransition, action, current)
}

func applyAssignmentTransition(assignment *postgres.Assignment, action string, actorID uuid.UUID) error {
	nextStatus, err := nextAssignmentStatus(assignment.Status, action)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	assignment.Status = nextStatus
	switch action {
	case assignmentActionAccept:
		assignment.AcceptedByUserID, assignment.AcceptedAtUTC = &actorID, &now
	case assignmentActionReject:
		assignment.RejectedByUserID, assignment.RejectedAtUTC = &actorID, &now
	case assignmentActionCancel:
		assignment.CancelledByUserID, assignment.CancelledAtUTC = &actorID, &now
	case assignmentActionComplete:
		assignment.CompletedByUserID, assignment.CompletedAtUTC = &actorID, &now
	}
	return nil
}
