package postgres

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrAssignmentRepositoryNotImplemented = errors.New("assignment repository not implemented")

type AssignmentRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type TransactionManager struct {
	orm *gorm.DB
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
	ResourceAgencyID  uuid.UUID  `gorm:"column:resource_agency_id"`
}

type resourceAvailabilityRow struct {
	ID uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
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

func NewTransactionManager(orm *gorm.DB) *TransactionManager {
	return &TransactionManager{orm: orm}
}

func (m *TransactionManager) WithinTransaction(ctx context.Context, operation func(context.Context) error) error {
	return m.orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return operation(withTransaction(ctx, tx))
	})
}

func (r *AssignmentRepository) GetAssignment(ctx context.Context, id domain.AssignmentID, scope domain.AssignmentVisibilityScope) (*domain.Assignment, error) {
	query, visible := r.assignmentVisibilityQuery(ctx, scope)
	if !visible {
		return nil, domain.ErrAssignmentNotFound
	}
	var row assignmentRow
	err := query.Select("a.*, r.agency_id AS resource_agency_id").Where("a.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrAssignmentNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToAssignment(row), nil
}

func (r *AssignmentRepository) ListAssignments(ctx context.Context, filter domain.ListAssignmentsDom) ([]*domain.Assignment, *domain.AssignmentCursor, error) {
	query, visible := r.assignmentVisibilityQuery(ctx, filter.Scope)
	if !visible {
		return []*domain.Assignment{}, nil, nil
	}
	if filter.IncidentID != nil {
		query = query.Where("a.incident_id = ?", *filter.IncidentID)
	}
	if filter.ResourceID != nil {
		query = query.Where("a.resource_id = ?", *filter.ResourceID)
	}
	if filter.AgencyID != nil {
		query = query.Where("r.agency_id = ?", *filter.AgencyID)
	}
	if len(filter.Statuses) > 0 {
		query = query.Where("a.status IN ?", filter.Statuses)
	}
	if filter.Cursor != nil {
		query = query.Where("(a.requested_at_utc, a.id) < (?, ?)", filter.Cursor.RequestedAtUTC, uuid.UUID(filter.Cursor.ID))
	}
	var rows []assignmentRow
	if err := query.Select("a.*, r.agency_id AS resource_agency_id").Order("a.requested_at_utc DESC, a.id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var next *domain.AssignmentCursor
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		next = &domain.AssignmentCursor{RequestedAtUTC: last.RequestedAtUTC, ID: domain.AssignmentID(last.ID)}
	}
	assignments := make([]*domain.Assignment, len(rows))
	for i := range rows {
		assignments[i] = rowToAssignment(rows[i])
	}
	return assignments, next, nil
}

func (r *AssignmentRepository) RequestAssignment(ctx context.Context, request *domain.RequestAssignmentDom) (*domain.Assignment, error) {
	assignment, err := domain.RequestAssignment(request)
	if err != nil {
		return nil, err
	}
	row := assignmentToRow(assignment)
	err = dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		update := tx.Model(&resourceAvailabilityRow{}).Where("id = ? AND is_available AND is_operational AND archived_at_utc IS NULL AND manned_by_user_id IS NOT NULL", row.ResourceID).Update("is_available", false)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return domain.ErrInvalidAssignment
		}
		return tx.Clauses(clause.Returning{}).Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	return r.getAssignmentUnscoped(ctx, assignment.ID)
}

func (r *AssignmentRepository) TransitionAssignment(ctx context.Context, id domain.AssignmentID, action domain.AssignmentAction, actorUserID uuid.UUID, eta *time.Time) (*domain.Assignment, error) {
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row assignmentRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", uuid.UUID(id)).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrAssignmentNotFound
			}
			return err
		}
		updated, err := domain.TransitionAssignment(rowToAssignment(row), action, actorUserID, eta, time.Now())
		if err != nil {
			return err
		}
		updatedRow := assignmentToRow(updated)
		if err := tx.Model(&assignmentRow{}).Where("id = ?", row.ID).Select("status", "accepted_by_user_id", "accepted_at_utc", "rejected_by_user_id", "rejected_at_utc", "cancelled_by_user_id", "cancelled_at_utc", "completed_by_user_id", "completed_at_utc", "freed_by_user_id", "freed_at_utc", "eta_utc").Updates(updatedRow).Error; err != nil {
			return err
		}
		if updated.Status == domain.AssignmentStatusAccepted {
			crew, err := domain.NewAcceptingCrewMember(updated.ID, actorUserID, *updated.AcceptedAtUTC)
			if err != nil {
				return err
			}
			if err := tx.Create(&assignmentCrewMemberRow{ID: crew.ID, AssignmentID: uuid.UUID(crew.AssignmentID), UserID: crew.UserID, AddedByUserID: crew.AddedByUserID, JoinedAtUTC: crew.JoinedAtUTC}).Error; err != nil {
				return err
			}
		}
		if updated.Status != domain.AssignmentStatusRequested && updated.Status != domain.AssignmentStatusAccepted {
			if err := tx.Model(&resourceAvailabilityRow{}).Where("id = ?", updated.ResourceID).Update("is_available", true).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r.getAssignmentUnscoped(ctx, id)
}

func (r *AssignmentRepository) ListAssignmentCrew(ctx context.Context, filter domain.ListAssignmentCrewDom) ([]*domain.AssignmentCrewMember, *domain.AssignmentCrewCursor, error) {
	query := dbFromContext(ctx, r.orm).WithContext(ctx).Where("assignment_id = ?", uuid.UUID(filter.AssignmentID))
	if filter.Cursor != nil {
		query = query.Where("(joined_at_utc, id) < (?, ?)", filter.Cursor.JoinedAtUTC, filter.Cursor.ID)
	}
	var rows []assignmentCrewMemberRow
	if err := query.Order("joined_at_utc DESC, id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var next *domain.AssignmentCrewCursor
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		next = &domain.AssignmentCrewCursor{JoinedAtUTC: last.JoinedAtUTC, ID: last.ID}
	}
	result := make([]*domain.AssignmentCrewMember, len(rows))
	for i := range rows {
		result[i] = rowToAssignmentCrewMember(rows[i])
	}
	return result, next, nil
}

func (r *AssignmentRepository) AddAssignmentCrewMember(ctx context.Context, input *domain.AddAssignmentCrewMemberDom) (*domain.AssignmentCrewMember, error) {
	member, err := domain.AddAssignmentCrewMember(input, time.Now())
	if err != nil {
		return nil, err
	}
	row := assignmentCrewMemberRow{ID: member.ID, AssignmentID: uuid.UUID(member.AssignmentID), UserID: member.UserID, AddedByUserID: member.AddedByUserID, JoinedAtUTC: member.JoinedAtUTC}
	if err := dbFromContext(ctx, r.orm).WithContext(ctx).Create(&row).Error; err != nil {
		return nil, err
	}
	return member, nil
}

func (r *AssignmentRepository) RemoveAssignmentCrewMember(ctx context.Context, input *domain.RemoveAssignmentCrewMemberDom) (*domain.AssignmentCrewMember, error) {
	var result *domain.AssignmentCrewMember
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row assignmentCrewMemberRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("assignment_id = ? AND user_id = ? AND left_at_utc IS NULL", uuid.UUID(input.AssignmentID), input.UserID).Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrAssignmentNotFound
			}
			return err
		}
		removed, err := domain.RemoveAssignmentCrewMember(rowToAssignmentCrewMember(row), input, time.Now())
		if err != nil {
			return err
		}
		if err := tx.Model(&assignmentCrewMemberRow{}).Where("id = ?", row.ID).Updates(map[string]any{"left_at_utc": removed.LeftAtUTC, "removed_by_user_id": removed.RemovedByUserID}).Error; err != nil {
			return err
		}
		result = removed
		return nil
	})
	return result, err
}

func (r *AssignmentRepository) ListAssignmentProposals(ctx context.Context, filter domain.ListAssignmentProposalsDom) ([]*domain.AssignmentProposal, *domain.AssignmentProposalCursor, error) {
	query := dbFromContext(ctx, r.orm).WithContext(ctx).Where("incident_id = ?", filter.IncidentID)
	if filter.Cursor != nil {
		query = query.Where("(created_at_utc, id) < (?, ?)", filter.Cursor.CreatedAtUTC, uuid.UUID(filter.Cursor.ID))
	}
	var rows []assignmentProposalRow
	if err := query.Order("created_at_utc DESC, id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var next *domain.AssignmentProposalCursor
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		next = &domain.AssignmentProposalCursor{CreatedAtUTC: last.CreatedAtUTC, ID: domain.AssignmentProposalID(last.ID)}
	}
	result := make([]*domain.AssignmentProposal, len(rows))
	for i := range rows {
		result[i] = rowToAssignmentProposal(rows[i])
	}
	return result, next, nil
}

func (r *AssignmentRepository) CreateAssignmentProposal(ctx context.Context, input *domain.CreateAssignmentProposalDom) (*domain.AssignmentProposal, error) {
	proposal, err := domain.CreateAssignmentProposal(input)
	if err != nil {
		return nil, err
	}
	row := assignmentProposalToRow(proposal)
	if err := dbFromContext(ctx, r.orm).WithContext(ctx).Clauses(clause.Returning{}).Create(&row).Error; err != nil {
		return nil, err
	}
	return rowToAssignmentProposal(row), nil
}

func (r *AssignmentRepository) DecideAssignmentProposal(ctx context.Context, id domain.AssignmentProposalID, action domain.AssignmentProposalAction, actorUserID uuid.UUID) (*domain.AssignmentProposal, error) {
	var result *domain.AssignmentProposal
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row assignmentProposalRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", uuid.UUID(id)).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrAssignmentProposalNotFound
			}
			return err
		}
		proposal, err := domain.DecideAssignmentProposal(rowToAssignmentProposal(row), action, actorUserID, time.Now())
		if err != nil {
			return err
		}
		updated := assignmentProposalToRow(proposal)
		if err := tx.Model(&assignmentProposalRow{}).Where("id = ?", row.ID).Updates(map[string]any{"status": updated.Status, "decided_at_utc": updated.DecidedAtUTC, "decided_by_user_id": updated.DecidedByUserID}).Error; err != nil {
			return err
		}
		result = proposal
		return nil
	})
	return result, err
}

func (assignmentRow) TableName() string {
	return "assignments"
}

func (resourceAvailabilityRow) TableName() string {
	return "resources"
}

func (assignmentCrewMemberRow) TableName() string {
	return "assignment_crew_members"
}

func (assignmentProposalRow) TableName() string {
	return "assignment_proposals"
}

func (r *AssignmentRepository) assignmentVisibilityQuery(ctx context.Context, scope domain.AssignmentVisibilityScope) (*gorm.DB, bool) {
	query := dbFromContext(ctx, r.orm).WithContext(ctx).Table("assignments AS a").
		Joins("JOIN incidents AS i ON i.id = a.incident_id").
		Joins("JOIN resources AS r ON r.id = a.resource_id")
	var predicates []string
	var args []any
	if scope.IncludeIncidentOwner {
		predicates, args = append(predicates, "i.owner_user_id = ?"), append(args, scope.UserID)
	}
	if scope.IncludeMannedResource {
		predicates, args = append(predicates, "r.manned_by_user_id = ?"), append(args, scope.UserID)
	}
	if scope.IncludeAcceptedResponder {
		predicates, args = append(predicates, "a.accepted_by_user_id = ?"), append(args, scope.UserID)
	}
	if scope.IncludeActiveCrew {
		predicates = append(predicates, "EXISTS (SELECT 1 FROM assignment_crew_members cm WHERE cm.assignment_id = a.id AND cm.user_id = ? AND cm.left_at_utc IS NULL)")
		args = append(args, scope.UserID)
	}
	if len(predicates) == 0 {
		return query, false
	}
	return query.Where("("+strings.Join(predicates, ") OR (")+")", args...), true
}

func (r *AssignmentRepository) getAssignmentUnscoped(ctx context.Context, id domain.AssignmentID) (*domain.Assignment, error) {
	var row assignmentRow
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Table("assignments AS a").
		Joins("JOIN resources AS r ON r.id = a.resource_id").
		Select("a.*, r.agency_id AS resource_agency_id").Where("a.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrAssignmentNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToAssignment(row), nil
}

func assignmentToRow(assignment *domain.Assignment) assignmentRow {
	return assignmentRow{
		ID: uuid.UUID(assignment.ID), IncidentID: assignment.IncidentID, ResourceID: assignment.ResourceID,
		RequestedByUserID: assignment.RequestedByUserID, Status: string(assignment.Status), RequestedAtUTC: assignment.RequestedAtUTC,
		AcceptedByUserID: assignment.AcceptedByUserID, AcceptedAtUTC: assignment.AcceptedAtUTC,
		RejectedByUserID: assignment.RejectedByUserID, RejectedAtUTC: assignment.RejectedAtUTC,
		CancelledByUserID: assignment.CancelledByUserID, CancelledAtUTC: assignment.CancelledAtUTC,
		CompletedByUserID: assignment.CompletedByUserID, CompletedAtUTC: assignment.CompletedAtUTC,
		FreedByUserID: assignment.FreedByUserID, FreedAtUTC: assignment.FreedAtUTC, ETAUTC: assignment.ETAUTC,
		RequestNote: assignment.RequestNote.Value,
	}
}

func rowToAssignment(row assignmentRow) *domain.Assignment {
	requestNote := domain.Option[string]{}
	if row.RequestNote != nil {
		requestNote = domain.Option[string]{Value: row.RequestNote, Set: true}
	}
	return &domain.Assignment{
		ID: domain.AssignmentID(row.ID), IncidentID: row.IncidentID, ResourceID: row.ResourceID, ResourceAgencyID: row.ResourceAgencyID,
		Status: domain.AssignmentStatus(row.Status), RequestedByUserID: row.RequestedByUserID, RequestedAtUTC: row.RequestedAtUTC,
		AcceptedByUserID: row.AcceptedByUserID, AcceptedAtUTC: row.AcceptedAtUTC, RejectedByUserID: row.RejectedByUserID, RejectedAtUTC: row.RejectedAtUTC,
		CancelledByUserID: row.CancelledByUserID, CancelledAtUTC: row.CancelledAtUTC, CompletedByUserID: row.CompletedByUserID, CompletedAtUTC: row.CompletedAtUTC,
		FreedByUserID: row.FreedByUserID, FreedAtUTC: row.FreedAtUTC, ETAUTC: row.ETAUTC, RequestNote: requestNote,
	}
}

func rowToAssignmentCrewMember(row assignmentCrewMemberRow) *domain.AssignmentCrewMember {
	return &domain.AssignmentCrewMember{ID: row.ID, AssignmentID: domain.AssignmentID(row.AssignmentID), UserID: row.UserID, AddedByUserID: row.AddedByUserID, JoinedAtUTC: row.JoinedAtUTC, LeftAtUTC: row.LeftAtUTC, RemovedByUserID: row.RemovedByUserID}
}

func assignmentProposalToRow(proposal *domain.AssignmentProposal) assignmentProposalRow {
	return assignmentProposalRow{ID: uuid.UUID(proposal.ID), IncidentID: proposal.IncidentID, ResourceID: proposal.ResourceID, ProposedByUserID: proposal.ProposedByUserID, RequestNote: proposal.RequestNote.Value, Status: string(proposal.Status), CreatedAtUTC: proposal.CreatedAtUTC, DecidedAtUTC: proposal.DecidedAtUTC, DecidedByUserID: proposal.DecidedByUserID}
}

func rowToAssignmentProposal(row assignmentProposalRow) *domain.AssignmentProposal {
	note := domain.Option[string]{}
	if row.RequestNote != nil {
		note = domain.Option[string]{Value: row.RequestNote, Set: true}
	}
	return &domain.AssignmentProposal{ID: domain.AssignmentProposalID(row.ID), IncidentID: row.IncidentID, ResourceID: row.ResourceID, ProposedByUserID: row.ProposedByUserID, RequestNote: note, Status: domain.AssignmentProposalStatus(row.Status), CreatedAtUTC: row.CreatedAtUTC, DecidedAtUTC: row.DecidedAtUTC, DecidedByUserID: row.DecidedByUserID}
}
