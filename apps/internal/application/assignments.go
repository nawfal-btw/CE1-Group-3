package application

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type AssignmentResult struct {
	ID               uuid.UUID
	IncidentID       uuid.UUID
	ResourceID       uuid.UUID
	ResourceAgencyID uuid.UUID
	Status           string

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
	RequestNote       *string
}

// Assignment remains the transport conversion target until that layer is implemented against
// AssignmentResult directly.
type Assignment = AssignmentResult

type AssignmentCrewMemberResult struct {
	UserID          uuid.UUID
	AddedByUserID   uuid.UUID
	JoinedAtUTC     time.Time
	LeftAtUTC       *time.Time
	RemovedByUserID *uuid.UUID
}

type ListAssignmentsCommand struct {
	IncidentID *uuid.UUID
	ResourceID *uuid.UUID
	OperatorID *uuid.UUID
	AgencyID   *uuid.UUID
	Statuses   []string
	Limit      int
	Cursor     *string
}

type ListAssignmentsResult struct {
	Assignments []AssignmentResult
	NextCursor  *string
}

type ListAssignmentCrewCommand struct {
	AssignmentID uuid.UUID
	Limit        int
	Cursor       *string
}

type ListAssignmentCrewResult struct {
	Crew       []AssignmentCrewMemberResult
	NextCursor *string
}

type RequestAssignmentCommand struct {
	IncidentID  uuid.UUID
	ResourceID  uuid.UUID
	RequestNote Option[string]
}

type AcceptAssignmentCommand struct {
	AssignmentID uuid.UUID
	ETA          *time.Time
}

type RejectAssignmentCommand struct {
	AssignmentID uuid.UUID
}

type CancelAssignmentCommand struct {
	AssignmentID uuid.UUID
}

type CompleteAssignmentCommand struct {
	AssignmentID uuid.UUID
}

type AddAssignmentCrewMemberCommand struct {
	AssignmentID uuid.UUID
	UserID       uuid.UUID
}

type RemoveAssignmentCrewMemberCommand struct {
	AssignmentID uuid.UUID
	UserID       uuid.UUID
}

// AssignmentRepository is owned by the application layer. Its domain DTOs keep persistence
// translation at the repository boundary.
type AssignmentRepository interface {
	GetAssignment(context.Context, domain.AssignmentID, domain.AssignmentVisibilityScope) (*domain.Assignment, error)
	ListAssignments(context.Context, domain.ListAssignmentsDom) ([]*domain.Assignment, *domain.AssignmentCursor, error)
	RequestAssignment(context.Context, *domain.RequestAssignmentDom) (*domain.Assignment, error)
	TransitionAssignment(context.Context, domain.AssignmentID, domain.AssignmentAction, uuid.UUID, *time.Time) (*domain.Assignment, error)
	ListAssignmentCrew(context.Context, domain.ListAssignmentCrewDom) ([]*domain.AssignmentCrewMember, *domain.AssignmentCrewCursor, error)
	AddAssignmentCrewMember(context.Context, *domain.AddAssignmentCrewMemberDom) (*domain.AssignmentCrewMember, error)
	RemoveAssignmentCrewMember(context.Context, *domain.RemoveAssignmentCrewMemberDom) (*domain.AssignmentCrewMember, error)
}

// TransactionManager is application-owned so multi-resource use cases can define their
// atomic boundary without depending on a database package.
type TransactionManager interface {
	WithinTransaction(context.Context, func(context.Context) error) error
}

type AssignmentService struct {
	userRepository       UserRepository
	assignmentRepository AssignmentRepository
	incidentRepository   IncidentRepository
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
		userRepository:       userRepository,
		assignmentRepository: assignmentRepository,
		incidentRepository:   incidentRepository,
		transactionManager:   transactionManager,
		logger:               logger.With("layer", "application"),
		tracer:               tracer,
	}
}

func (s AssignmentService) GetAssignment(ctx context.Context, identity support.Identity, id uuid.UUID) (*AssignmentResult, error) {
	user, err := s.assignmentUser(identity, support.ActionReadAssignments)
	if err != nil {
		return nil, err
	}
	assignment, err := s.assignmentRepository.GetAssignment(ctx, domain.AssignmentID(id), assignmentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	return fromDomainAssignment(assignment), nil
}

func (s AssignmentService) ListAssignments(ctx context.Context, identity support.Identity, command ListAssignmentsCommand) (*ListAssignmentsResult, error) {
	user, err := s.assignmentUser(identity, support.ActionReadAssignments)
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
	if command.Limit < 1 || command.Limit > 100 {
		return nil, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.ListAssignmentsDom{Scope: assignmentVisibilityScope(user), IncidentID: command.IncidentID, ResourceID: command.ResourceID, AgencyID: command.AgencyID, Statuses: statuses, Limit: command.Limit}
	if command.Cursor != nil {
		cursor, err := decodeAssignmentCursor(*command.Cursor)
		if err != nil {
			return nil, err
		}
		filter.Cursor = &cursor
	}
	assignments, next, err := s.assignmentRepository.ListAssignments(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListAssignmentsResult{Assignments: make([]AssignmentResult, len(assignments))}
	for i := range assignments {
		result.Assignments[i] = *fromDomainAssignment(assignments[i])
	}
	if next != nil {
		cursor, err := encodeAssignmentCursor(*next)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

func (s AssignmentService) RequestAssignment(ctx context.Context, identity support.Identity, command RequestAssignmentCommand) (*AssignmentResult, error) {
	user, err := s.assignmentUser(identity, support.ActionRequestAssignment)
	if err != nil {
		return nil, err
	}
	var result *AssignmentResult
	err = s.transactionManager.WithinTransaction(support.WithConsoleOperation(ctx, support.ConsoleOperation{Identity: identity, ResourceID: command.ResourceID, IncidentID: command.IncidentID, Mode: "dispatch"}), func(tx context.Context) error {
		incident, err := s.incidentRepository.GetIncident(tx, domain.IncidentID(command.IncidentID), incidentVisibilityScope(user))
		if err != nil {
			return err
		}
		if incident.OwnerUserID != user.SubjectID {
			return support.ErrUnauthorized
		}
		assignment, err := s.assignmentRepository.RequestAssignment(tx, &domain.RequestAssignmentDom{Scope: resourceVisibilityScope(user), IncidentID: command.IncidentID, ResourceID: command.ResourceID, RequestedByUserID: user.SubjectID, RequestNote: toDomainOption(command.RequestNote, func(value string) string { return value })})
		if err != nil {
			return err
		}
		result = fromDomainAssignment(assignment)
		return nil
	})
	return result, err
}

func (s AssignmentService) AcceptAssignment(ctx context.Context, identity support.Identity, command AcceptAssignmentCommand) (_ *AssignmentResult, err error) {
	user, err := s.assignmentUser(identity, support.ActionRespondToAssignment)
	if err != nil {
		return nil, err
	}
	var result *AssignmentResult
	err = s.transactionManager.WithinTransaction(support.WithConsoleOperation(ctx, support.ConsoleOperation{Identity: identity, AssignmentID: command.AssignmentID, Mode: "mutate"}), func(tx context.Context) error {
		assignment, err := s.assignmentRepository.GetAssignment(tx, domain.AssignmentID(command.AssignmentID), assignmentVisibilityScope(user))
		if err != nil {
			return err
		}
		updated, err := s.assignmentRepository.TransitionAssignment(tx, assignment.ID, domain.AssignmentActionAccept, user.SubjectID, command.ETA)
		if err != nil {
			return err
		}
		incident, err := s.incidentRepository.GetIncident(tx, domain.IncidentID(updated.IncidentID), incidentVisibilityScope(user))
		if err != nil {
			return err
		}
		if incident.Status == domain.IncidentStatusOpen {
			if _, err := s.incidentRepository.TransitionIncident(tx, incident.ID, domain.IncidentActionStart, user.SubjectID); err != nil {
				return err
			}
		}
		result = fromDomainAssignment(updated)
		return nil
	})
	return result, err
}

func (s AssignmentService) RejectAssignment(ctx context.Context, identity support.Identity, command RejectAssignmentCommand) (*AssignmentResult, error) {
	return s.transitionAssignment(ctx, identity, command.AssignmentID, support.ActionRespondToAssignment, domain.AssignmentActionReject, nil)
}

func (s AssignmentService) CancelAssignment(ctx context.Context, identity support.Identity, command CancelAssignmentCommand) (*AssignmentResult, error) {
	return s.transitionAssignment(ctx, identity, command.AssignmentID, support.ActionCancelAssignment, domain.AssignmentActionCancel, nil)
}

func (s AssignmentService) CompleteAssignment(ctx context.Context, identity support.Identity, command CompleteAssignmentCommand) (*AssignmentResult, error) {
	return s.transitionAssignment(ctx, identity, command.AssignmentID, support.ActionCompleteAssignment, domain.AssignmentActionComplete, nil)
}

func (s AssignmentService) ListAssignmentCrew(ctx context.Context, identity support.Identity, command ListAssignmentCrewCommand) (*ListAssignmentCrewResult, error) {
	user, err := s.assignmentUser(identity, support.ActionReadAssignments)
	if err != nil {
		return nil, err
	}
	if _, err = s.assignmentRepository.GetAssignment(ctx, domain.AssignmentID(command.AssignmentID), assignmentVisibilityScope(user)); err != nil {
		return nil, err
	}
	if command.Limit < 1 || command.Limit > 100 {
		return nil, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.ListAssignmentCrewDom{AssignmentID: domain.AssignmentID(command.AssignmentID), Limit: command.Limit}
	if command.Cursor != nil {
		cursor, err := decodeAssignmentCrewCursor(*command.Cursor)
		if err != nil {
			return nil, err
		}
		filter.Cursor = &cursor
	}
	crew, next, err := s.assignmentRepository.ListAssignmentCrew(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListAssignmentCrewResult{Crew: make([]AssignmentCrewMemberResult, len(crew))}
	for i, member := range crew {
		result.Crew[i] = fromDomainAssignmentCrewMember(member)
	}
	if next != nil {
		cursor, err := encodeAssignmentCrewCursor(*next)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

type assignmentCursorPayload struct {
	RequestedAtUTC time.Time `json:"requestedAtUtc"`
	ID             uuid.UUID `json:"id"`
}

func encodeAssignmentCursor(cursor domain.AssignmentCursor) (string, error) {
	encoded, err := json.Marshal(assignmentCursorPayload{RequestedAtUTC: cursor.RequestedAtUTC, ID: uuid.UUID(cursor.ID)})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeAssignmentCursor(value string) (domain.AssignmentCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return domain.AssignmentCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	var payload assignmentCursorPayload
	if err = json.Unmarshal(decoded, &payload); err != nil || payload.ID == uuid.Nil || payload.RequestedAtUTC.IsZero() {
		return domain.AssignmentCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	return domain.AssignmentCursor{RequestedAtUTC: payload.RequestedAtUTC, ID: domain.AssignmentID(payload.ID)}, nil
}

type assignmentCrewCursorPayload struct {
	JoinedAtUTC time.Time `json:"joinedAtUtc"`
	ID          uuid.UUID `json:"id"`
}

func encodeAssignmentCrewCursor(cursor domain.AssignmentCrewCursor) (string, error) {
	encoded, err := json.Marshal(assignmentCrewCursorPayload{JoinedAtUTC: cursor.JoinedAtUTC, ID: cursor.ID})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeAssignmentCrewCursor(value string) (domain.AssignmentCrewCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return domain.AssignmentCrewCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	var payload assignmentCrewCursorPayload
	if err = json.Unmarshal(decoded, &payload); err != nil || payload.ID == uuid.Nil || payload.JoinedAtUTC.IsZero() {
		return domain.AssignmentCrewCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	return domain.AssignmentCrewCursor{JoinedAtUTC: payload.JoinedAtUTC, ID: payload.ID}, nil
}

func (s AssignmentService) AddAssignmentCrewMember(ctx context.Context, identity support.Identity, command AddAssignmentCrewMemberCommand) (*AssignmentCrewMemberResult, error) {
	user, err := s.assignmentUser(identity, support.ActionManageAssignmentCrew)
	if err != nil {
		return nil, err
	}
	var result *AssignmentCrewMemberResult
	err = s.transactionManager.WithinTransaction(support.WithConsoleOperation(ctx, support.ConsoleOperation{Identity: identity, AssignmentID: command.AssignmentID, CrewUserID: command.UserID, Mode: "mutate"}), func(tx context.Context) error {
		assignment, err := s.assignmentRepository.GetAssignment(tx, domain.AssignmentID(command.AssignmentID), assignmentVisibilityScope(user))
		if err != nil {
			return err
		}
		if assignment.AcceptedByUserID == nil || *assignment.AcceptedByUserID != user.SubjectID {
			return support.ErrUnauthorized
		}
		if assignment.Status != domain.AssignmentStatusAccepted {
			return domain.ErrInvalidAssignmentState
		}
		target, err := s.userRepository.GetUser(tx, command.UserID)
		if err != nil {
			return err
		}
		if target.ArchivedAtUTC != nil {
			return domain.ErrNotFound
		}
		if support.Role(target.Role) != support.RoleResponder || target.AgencyID != assignment.ResourceAgencyID {
			return domain.ErrInvalidAssignment
		}
		member, err := s.assignmentRepository.AddAssignmentCrewMember(tx, &domain.AddAssignmentCrewMemberDom{AssignmentID: assignment.ID, UserID: command.UserID, AddedByUserID: user.SubjectID})
		if err != nil {
			return err
		}
		value := fromDomainAssignmentCrewMember(member)
		result = &value
		return nil
	})
	return result, err
}

func (s AssignmentService) RemoveAssignmentCrewMember(ctx context.Context, identity support.Identity, command RemoveAssignmentCrewMemberCommand) (*AssignmentCrewMemberResult, error) {
	user, err := s.assignmentUser(identity, support.ActionManageAssignmentCrew)
	if err != nil {
		return nil, err
	}
	var result *AssignmentCrewMemberResult
	err = s.transactionManager.WithinTransaction(support.WithConsoleOperation(ctx, support.ConsoleOperation{Identity: identity, AssignmentID: command.AssignmentID, CrewUserID: command.UserID, Mode: "mutate"}), func(tx context.Context) error {
		assignment, err := s.assignmentRepository.GetAssignment(tx, domain.AssignmentID(command.AssignmentID), assignmentVisibilityScope(user))
		if err != nil {
			return err
		}
		if assignment.AcceptedByUserID == nil || *assignment.AcceptedByUserID != user.SubjectID {
			return support.ErrUnauthorized
		}
		if assignment.Status != domain.AssignmentStatusAccepted {
			return domain.ErrInvalidAssignmentState
		}
		member, err := s.assignmentRepository.RemoveAssignmentCrewMember(tx, &domain.RemoveAssignmentCrewMemberDom{AssignmentID: assignment.ID, UserID: command.UserID, RemovedByUserID: user.SubjectID})
		if err != nil {
			return err
		}
		value := fromDomainAssignmentCrewMember(member)
		result = &value
		return nil
	})
	return result, err
}

func (s AssignmentService) assignmentUser(identity support.Identity, action support.Action) (support.Identity, error) {
	user := identity
	if err := support.Authorize(user, action); err != nil {
		return support.Identity{}, err
	}
	return user, nil
}

func assignmentVisibilityScope(user support.Identity) domain.AssignmentVisibilityScope {
	scope := domain.AssignmentVisibilityScope{UserID: user.SubjectID, AgencyID: user.AgencyID}
	if user.Role == support.RoleDispatcher {
		scope.IncludeIncidentOwner = true
	}
	if user.Role == support.RoleResponder {
		scope.IncludeMannedResource, scope.IncludeAcceptedResponder, scope.IncludeActiveCrew = true, true, true
	}
	return scope
}

func fromDomainAssignment(assignment *domain.Assignment) *AssignmentResult {
	return &AssignmentResult{ID: uuid.UUID(assignment.ID), IncidentID: assignment.IncidentID, ResourceID: assignment.ResourceID, ResourceAgencyID: assignment.ResourceAgencyID, Status: string(assignment.Status), RequestedByUserID: assignment.RequestedByUserID, RequestedAtUTC: assignment.RequestedAtUTC, AcceptedByUserID: assignment.AcceptedByUserID, AcceptedAtUTC: assignment.AcceptedAtUTC, RejectedByUserID: assignment.RejectedByUserID, RejectedAtUTC: assignment.RejectedAtUTC, CancelledByUserID: assignment.CancelledByUserID, CancelledAtUTC: assignment.CancelledAtUTC, CompletedByUserID: assignment.CompletedByUserID, CompletedAtUTC: assignment.CompletedAtUTC, FreedByUserID: assignment.FreedByUserID, FreedAtUTC: assignment.FreedAtUTC, ETAUTC: assignment.ETAUTC, RequestNote: assignment.RequestNote.Value}
}

func fromDomainAssignmentCrewMember(member *domain.AssignmentCrewMember) AssignmentCrewMemberResult {
	return AssignmentCrewMemberResult{UserID: member.UserID, AddedByUserID: member.AddedByUserID, JoinedAtUTC: member.JoinedAtUTC, LeftAtUTC: member.LeftAtUTC, RemovedByUserID: member.RemovedByUserID}
}

func (s AssignmentService) transitionAssignment(ctx context.Context, identity support.Identity, id uuid.UUID, authorizationAction support.Action, action domain.AssignmentAction, eta *time.Time) (*AssignmentResult, error) {
	user, err := s.assignmentUser(identity, authorizationAction)
	if err != nil {
		return nil, err
	}
	mode := "mutate"
	if identity.Role == support.RoleDispatcher {
		mode = "dispatch"
	}
	var result *AssignmentResult
	err = s.transactionManager.WithinTransaction(support.WithConsoleOperation(ctx, support.ConsoleOperation{Identity: identity, AssignmentID: id, Mode: mode}), func(tx context.Context) error {
		assignment, err := s.assignmentRepository.GetAssignment(tx, domain.AssignmentID(id), assignmentVisibilityScope(user))
		if err != nil {
			return err
		}
		if (action == domain.AssignmentActionComplete || action == domain.AssignmentActionCancel && user.Role == support.RoleResponder) && (assignment.AcceptedByUserID == nil || *assignment.AcceptedByUserID != user.SubjectID) {
			return support.ErrUnauthorized
		}
		updated, err := s.assignmentRepository.TransitionAssignment(tx, assignment.ID, action, user.SubjectID, eta)
		if err != nil {
			return err
		}
		result = fromDomainAssignment(updated)
		return nil
	})
	return result, err
}
