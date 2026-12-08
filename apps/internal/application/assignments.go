package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

var ErrNotImplemented = errors.New("assignment use case not implemented")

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

type AssignmentProposalResult struct {
	ID               uuid.UUID
	IncidentID       uuid.UUID
	ResourceID       uuid.UUID
	ProposedByUserID uuid.UUID
	RequestNote      *string
	Status           string
	CreatedAtUTC     time.Time
	DecidedAtUTC     *time.Time
	DecidedByUserID  *uuid.UUID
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

type ListAssignmentProposalsCommand struct {
	IncidentID uuid.UUID
	Limit      int
	Cursor     *string
}

type ListAssignmentProposalsResult struct {
	Proposals  []AssignmentProposalResult
	NextCursor *string
}

type CreateAssignmentProposalCommand struct {
	IncidentID  uuid.UUID
	ResourceID  uuid.UUID
	RequestNote Option[string]
}

type ConfirmAssignmentProposalCommand struct {
	IncidentID uuid.UUID
	ProposalID uuid.UUID
}

type RejectAssignmentProposalCommand struct {
	IncidentID uuid.UUID
	ProposalID uuid.UUID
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
	ListAssignmentProposals(context.Context, domain.ListAssignmentProposalsDom) ([]*domain.AssignmentProposal, *domain.AssignmentProposalCursor, error)
	CreateAssignmentProposal(context.Context, *domain.CreateAssignmentProposalDom) (*domain.AssignmentProposal, error)
	DecideAssignmentProposal(context.Context, domain.AssignmentProposalID, domain.AssignmentProposalAction, uuid.UUID) (*domain.AssignmentProposal, error)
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

func (s AssignmentService) GetAssignment(context.Context, support.Identity, uuid.UUID) (*AssignmentResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) ListAssignments(context.Context, support.Identity, ListAssignmentsCommand) (*ListAssignmentsResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) RequestAssignment(context.Context, support.Identity, RequestAssignmentCommand) (*AssignmentResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) AcceptAssignment(context.Context, support.Identity, AcceptAssignmentCommand) (*AssignmentResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) RejectAssignment(context.Context, support.Identity, RejectAssignmentCommand) (*AssignmentResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) CancelAssignment(context.Context, support.Identity, CancelAssignmentCommand) (*AssignmentResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) CompleteAssignment(context.Context, support.Identity, CompleteAssignmentCommand) (*AssignmentResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) ListAssignmentCrew(context.Context, support.Identity, ListAssignmentCrewCommand) (*ListAssignmentCrewResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) AddAssignmentCrewMember(context.Context, support.Identity, AddAssignmentCrewMemberCommand) (*AssignmentCrewMemberResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) RemoveAssignmentCrewMember(context.Context, support.Identity, RemoveAssignmentCrewMemberCommand) (*AssignmentCrewMemberResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) ListAssignmentProposals(context.Context, support.Identity, ListAssignmentProposalsCommand) (*ListAssignmentProposalsResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) CreateAssignmentProposal(context.Context, support.Identity, CreateAssignmentProposalCommand) (*AssignmentProposalResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) ConfirmAssignmentProposal(context.Context, support.Identity, ConfirmAssignmentProposalCommand) (*AssignmentResult, error) {
	return nil, ErrNotImplemented
}

func (s AssignmentService) RejectAssignmentProposal(context.Context, support.Identity, RejectAssignmentProposalCommand) (*AssignmentProposalResult, error) {
	return nil, ErrNotImplemented
}
