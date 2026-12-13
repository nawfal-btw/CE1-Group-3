package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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
	RequestNote       *string    `gorm:"column:request_note"`
	// This value is projected from resources when assignments are read; it is
	// not an assignments table column and must never be included in INSERTs.
	ResourceAgencyID uuid.UUID `gorm:"column:resource_agency_id;->"`
}

type resourceAvailabilityRow struct {
	ID uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
}

func (s *Store) GetDispatcherAssignment(ctx context.Context, id, dispatcherID uuid.UUID) (*domain.Assignment, error) {
	return s.getVisibleAssignment(s.dispatcherAssignments(ctx, dispatcherID), id)
}

func (s *Store) GetResponderAssignment(ctx context.Context, id, responderID uuid.UUID) (*domain.Assignment, error) {
	return s.getVisibleAssignment(s.responderAssignments(ctx, responderID), id)
}

func (s *Store) ListDispatcherAssignments(ctx context.Context, dispatcherID uuid.UUID, filter domain.ListAssignmentsFilter) ([]*domain.Assignment, error) {
	return s.listVisibleAssignments(s.dispatcherAssignments(ctx, dispatcherID), filter)
}

func (s *Store) ListResponderAssignments(ctx context.Context, responderID uuid.UUID, filter domain.ListAssignmentsFilter) ([]*domain.Assignment, error) {
	return s.listVisibleAssignments(s.responderAssignments(ctx, responderID), filter)
}

func (s *Store) listVisibleAssignments(query *gorm.DB, filter domain.ListAssignmentsFilter) ([]*domain.Assignment, error) {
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
	var rows []assignmentRow
	if err := query.Select("a.*, r.agency_id AS resource_agency_id").Order("a.requested_at_utc DESC, a.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	assignments := make([]*domain.Assignment, len(rows))
	for i := range rows {
		assignments[i] = rowToAssignment(rows[i])
	}
	return assignments, nil
}

func (s *Store) RequestAssignment(ctx context.Context, request *domain.RequestAssignment) (*domain.Assignment, error) {
	assignment, err := domain.NewAssignment(request)
	if err != nil {
		return nil, err
	}
	row := assignmentToRow(assignment)
	err = dbFromContext(ctx, s.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
	return s.getAssignmentUnscoped(ctx, assignment.ID)
}

// TransitionAssignment applies an allowed workflow action with the lock predicate
// appropriate to the actor and action. Callers authorize the actor before invoking it.
func (s *Store) TransitionAssignment(ctx context.Context, id uuid.UUID, action domain.AssignmentAction, actorID uuid.UUID, actorIsDispatcher bool) (*domain.Assignment, error) {
	return s.transitionAssignment(ctx, func(tx *gorm.DB) (*assignmentRow, error) {
		switch action {
		case domain.AssignmentActionAccept, domain.AssignmentActionReject:
			return lockMannedAssignment(tx, id, actorID)
		case domain.AssignmentActionCancel:
			if actorIsDispatcher {
				return lockDispatcherAssignment(tx, id, actorID)
			}
			return lockAcceptedResponderAssignment(tx, id, actorID)
		case domain.AssignmentActionComplete:
			return lockAcceptedResponderAssignment(tx, id, actorID)
		default:
			return nil, domain.ErrInvalidAssignment
		}
	}, func(assignment *domain.Assignment) (*domain.Assignment, error) {
		return domain.TransitionAssignment(assignment, action, actorID, time.Now())
	})
}

func (assignmentRow) TableName() string {
	return "assignments"
}

func (resourceAvailabilityRow) TableName() string {
	return "resources"
}

func (s *Store) dispatcherAssignments(ctx context.Context, dispatcherID uuid.UUID) *gorm.DB {
	return dbFromContext(ctx, s.orm).WithContext(ctx).Table("assignments AS a").
		Joins("JOIN incidents AS i ON i.id = a.incident_id").
		Joins("JOIN resources AS r ON r.id = a.resource_id").
		Where("i.owner_user_id = ?", dispatcherID)
}

func (s *Store) responderAssignments(ctx context.Context, responderID uuid.UUID) *gorm.DB {
	return dbFromContext(ctx, s.orm).WithContext(ctx).Table("assignments AS a").
		Joins("JOIN resources AS r ON r.id = a.resource_id").
		Where("r.manned_by_user_id = ? OR a.accepted_by_user_id = ?", responderID, responderID)
}

func (s *Store) getVisibleAssignment(query *gorm.DB, id uuid.UUID) (*domain.Assignment, error) {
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

func (s *Store) transitionAssignment(ctx context.Context, load func(*gorm.DB) (*assignmentRow, error), transition func(*domain.Assignment) (*domain.Assignment, error)) (*domain.Assignment, error) {
	var updated *domain.Assignment
	operation := func(tx *gorm.DB) error {
		row, err := load(tx)
		if err != nil {
			return err
		}
		updated, err = transition(rowToAssignment(*row))
		if err != nil {
			return err
		}
		return persistAssignmentTransition(tx, *row, updated)
	}
	db := dbFromContext(ctx, s.orm).WithContext(ctx)
	var err error
	if _, withinTransaction := ctx.Value(transactionContextKey{}).(*gorm.DB); withinTransaction {
		err = operation(db)
	} else {
		err = db.Transaction(operation)
	}
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func lockMannedAssignment(tx *gorm.DB, id, responderID uuid.UUID) (*assignmentRow, error) {
	return lockAssignment(tx.Table("assignments AS a").Joins("JOIN resources AS r ON r.id = a.resource_id").Where("a.id = ? AND r.manned_by_user_id = ?", id, responderID))
}

func lockDispatcherAssignment(tx *gorm.DB, id, dispatcherID uuid.UUID) (*assignmentRow, error) {
	return lockAssignment(tx.Table("assignments AS a").Joins("JOIN incidents AS i ON i.id = a.incident_id").Where("a.id = ? AND i.owner_user_id = ?", id, dispatcherID))
}

func lockAcceptedResponderAssignment(tx *gorm.DB, id, responderID uuid.UUID) (*assignmentRow, error) {
	return lockAssignment(tx.Table("assignments AS a").Where("a.id = ? AND a.status = ? AND a.accepted_by_user_id = ?", id, domain.AssignmentStatusAccepted, responderID))
}

func lockAssignment(query *gorm.DB) (*assignmentRow, error) {
	var row assignmentRow
	err := query.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "a"}}).Select("a.*").Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrAssignmentNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func persistAssignmentTransition(tx *gorm.DB, row assignmentRow, updated *domain.Assignment) error {
	updatedRow := assignmentToRow(updated)
	if err := tx.Model(&assignmentRow{}).Where("id = ?", row.ID).Select("status", "accepted_by_user_id", "accepted_at_utc", "rejected_by_user_id", "rejected_at_utc", "cancelled_by_user_id", "cancelled_at_utc", "completed_by_user_id", "completed_at_utc", "freed_by_user_id", "freed_at_utc").Updates(updatedRow).Error; err != nil {
		return err
	}
	if updated.Status != domain.AssignmentStatusRequested && updated.Status != domain.AssignmentStatusAccepted {
		return tx.Model(&resourceAvailabilityRow{}).Where("id = ?", updated.ResourceID).Update("is_available", true).Error
	}
	return nil
}

func (s *Store) getAssignmentUnscoped(ctx context.Context, id uuid.UUID) (*domain.Assignment, error) {
	var row assignmentRow
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Table("assignments AS a").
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
		FreedByUserID: assignment.FreedByUserID, FreedAtUTC: assignment.FreedAtUTC,
		RequestNote: assignment.RequestNote,
	}
}

func rowToAssignment(row assignmentRow) *domain.Assignment {
	return &domain.Assignment{
		ID: uuid.UUID(row.ID), IncidentID: row.IncidentID, ResourceID: row.ResourceID, ResourceAgencyID: row.ResourceAgencyID,
		Status: domain.AssignmentStatus(row.Status), RequestedByUserID: row.RequestedByUserID, RequestedAtUTC: row.RequestedAtUTC,
		AcceptedByUserID: row.AcceptedByUserID, AcceptedAtUTC: row.AcceptedAtUTC, RejectedByUserID: row.RejectedByUserID, RejectedAtUTC: row.RejectedAtUTC,
		CancelledByUserID: row.CancelledByUserID, CancelledAtUTC: row.CancelledAtUTC, CompletedByUserID: row.CompletedByUserID, CompletedAtUTC: row.CompletedAtUTC,
		FreedByUserID: row.FreedByUserID, FreedAtUTC: row.FreedAtUTC, RequestNote: row.RequestNote,
	}
}
