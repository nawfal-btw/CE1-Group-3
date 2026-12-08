package postgres

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

var ErrAssignmentRepositoryNotImplemented = errors.New("assignment repository not implemented")

type AssignmentRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type assignmentRow struct {
	ID                uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	IncidentID        uuid.UUID  `gorm:"column:incident_id;type:uuid"`
	ResourceID        uuid.UUID  `gorm:"column:resource_id;type:uuid"`
	RequestedByUserID uuid.UUID  `gorm:"column:requested_by_user_id;type:uuid"`
	Status            string     `gorm:"column:status"`
	RequestedAtUTC    time.Time  `gorm:"column:requested_at_utc"`
	AcceptedByUserID  *uuid.UUID `gorm:"column:accepted_by_user_id;type:uuid"`
	AcceptedAtUTC     *time.Time `gorm:"column:accepted_at_utc"`
	RejectedByUserID  *uuid.UUID `gorm:"column:rejected_by_user_id;type:uuid"`
	RejectedAtUTC     *time.Time `gorm:"column:rejected_at_utc"`
	CancelledByUserID *uuid.UUID `gorm:"column:cancelled_by_user_id;type:uuid"`
	CancelledAtUTC    *time.Time `gorm:"column:cancelled_at_utc"`
	CompletedByUserID *uuid.UUID `gorm:"column:completed_by_user_id;type:uuid"`
	CompletedAtUTC    *time.Time `gorm:"column:completed_at_utc"`
	FreedByUserID     *uuid.UUID `gorm:"column:freed_by_user_id;type:uuid"`
	FreedAtUTC        *time.Time `gorm:"column:freed_at_utc"`
	ETAUTC            *time.Time `gorm:"column:eta_utc"`
	RequestNote       *string    `gorm:"column:request_note"`
}

type assignmentCrewMemberRow struct {
	ID              uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	AssignmentID    uuid.UUID  `gorm:"column:assignment_id;type:uuid"`
	UserID          uuid.UUID  `gorm:"column:user_id;type:uuid"`
	AddedByUserID   uuid.UUID  `gorm:"column:added_by_user_id;type:uuid"`
	JoinedAtUTC     time.Time  `gorm:"column:joined_at_utc"`
	LeftAtUTC       *time.Time `gorm:"column:left_at_utc"`
	RemovedByUserID *uuid.UUID `gorm:"column:removed_by_user_id;type:uuid"`
}

type assignmentProposalRow struct {
	ID               uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	IncidentID       uuid.UUID  `gorm:"column:incident_id;type:uuid"`
	ResourceID       uuid.UUID  `gorm:"column:resource_id;type:uuid"`
	ProposedByUserID uuid.UUID  `gorm:"column:proposed_by_user_id;type:uuid"`
	RequestNote      *string    `gorm:"column:request_note"`
	Status           string     `gorm:"column:status"`
	CreatedAtUTC     time.Time  `gorm:"column:created_at_utc"`
	DecidedAtUTC     *time.Time `gorm:"column:decided_at_utc"`
	DecidedByUserID  *uuid.UUID `gorm:"column:decided_by_user_id;type:uuid"`
}

func NewAssignmentRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *AssignmentRepository {
	return &AssignmentRepository{orm: orm, logger: logger.With("layer", "repository"), tracer: tracer}
}

func (r *AssignmentRepository) GetAssignment(context.Context, domain.AssignmentID, domain.AssignmentVisibilityScope) (*domain.Assignment, error) {
	return nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) ListAssignments(context.Context, domain.ListAssignmentsDom) ([]*domain.Assignment, *domain.AssignmentCursor, error) {
	return nil, nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) RequestAssignment(context.Context, *domain.RequestAssignmentDom) (*domain.Assignment, error) {
	return nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) TransitionAssignment(context.Context, domain.AssignmentID, domain.AssignmentAction, uuid.UUID, *time.Time) (*domain.Assignment, error) {
	return nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) ListAssignmentCrew(context.Context, domain.ListAssignmentCrewDom) ([]*domain.AssignmentCrewMember, *domain.AssignmentCrewCursor, error) {
	return nil, nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) AddAssignmentCrewMember(context.Context, *domain.AddAssignmentCrewMemberDom) (*domain.AssignmentCrewMember, error) {
	return nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) RemoveAssignmentCrewMember(context.Context, *domain.RemoveAssignmentCrewMemberDom) (*domain.AssignmentCrewMember, error) {
	return nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) ListAssignmentProposals(context.Context, domain.ListAssignmentProposalsDom) ([]*domain.AssignmentProposal, *domain.AssignmentProposalCursor, error) {
	return nil, nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) CreateAssignmentProposal(context.Context, *domain.CreateAssignmentProposalDom) (*domain.AssignmentProposal, error) {
	return nil, ErrAssignmentRepositoryNotImplemented
}

func (r *AssignmentRepository) DecideAssignmentProposal(context.Context, domain.AssignmentProposalID, domain.AssignmentProposalAction, uuid.UUID) (*domain.AssignmentProposal, error) {
	return nil, ErrAssignmentRepositoryNotImplemented
}

func (assignmentRow) TableName() string {
	return "assignments"
}

func (assignmentCrewMemberRow) TableName() string {
	return "assignment_crew_members"
}

func (assignmentProposalRow) TableName() string {
	return "assignment_proposals"
}
