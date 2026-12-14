package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Assignment struct {
	ID                uuid.UUID  `json:"ID"`
	IncidentID        uuid.UUID  `json:"IncidentID"`
	ResourceID        uuid.UUID  `json:"ResourceID"`
	ResourceAgencyID  uuid.UUID  `json:"ResourceAgencyID"`
	Status            string     `json:"status"`
	RequestedByUserID uuid.UUID  `json:"RequestedByUserID"`
	RequestedAtUTC    time.Time  `json:"RequestedAtUTC"`
	AcceptedByUserID  *uuid.UUID `json:"AcceptedByUserID"`
	AcceptedAtUTC     *time.Time `json:"AcceptedAtUTC"`
	RejectedByUserID  *uuid.UUID `json:"RejectedByUserID"`
	RejectedAtUTC     *time.Time `json:"RejectedAtUTC"`
	CancelledByUserID *uuid.UUID `json:"CancelledByUserID"`
	CancelledAtUTC    *time.Time `json:"CancelledAtUTC"`
	CompletedByUserID *uuid.UUID `json:"CompletedByUserID"`
	CompletedAtUTC    *time.Time `json:"CompletedAtUTC"`
	FreedByUserID     *uuid.UUID `json:"FreedByUserID"`
	FreedAtUTC        *time.Time `json:"FreedAtUTC"`
	RequestNote       *string    `json:"requestNote"`
}

type ListAssignmentsFilter struct {
	IncidentID, ResourceID, AgencyID *uuid.UUID
	Statuses                         []string
}

type RequestAssignment struct {
	IncidentID, ResourceID, RequestedByUserID uuid.UUID
	RequestNote                               *string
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
	RequestNote       *string    `gorm:"column:request_note"`
	// This value is projected from resources when assignments are read; it is
	// not an assignments table column and must never be included in INSERTs.
	ResourceAgencyID uuid.UUID `gorm:"column:resource_agency_id;->"`
}

type resourceAvailabilityRow struct {
	ID uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
}

func (s *Repo) GetAssignment(ctx context.Context, id, userID uuid.UUID, dispatcher bool) (*Assignment, error) {
	return s.getVisibleAssignment(s.assignmentQuery(ctx, userID, dispatcher), id)
}

func (s *Repo) ListAssignments(ctx context.Context, userID uuid.UUID, dispatcher bool, filter ListAssignmentsFilter) ([]*Assignment, error) {
	return s.listVisibleAssignments(s.assignmentQuery(ctx, userID, dispatcher), filter)
}

func (s *Repo) listVisibleAssignments(query *gorm.DB, filter ListAssignmentsFilter) ([]*Assignment, error) {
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
	assignments := make([]*Assignment, len(rows))
	for i := range rows {
		assignments[i] = rowToAssignment(rows[i])
	}
	return assignments, nil
}

func (s *Repo) RequestAssignment(ctx context.Context, request *RequestAssignment) (*Assignment, error) {
	assignment := &Assignment{ID: uuid.New(), IncidentID: request.IncidentID, ResourceID: request.ResourceID, RequestedByUserID: request.RequestedByUserID, Status: "requested", RequestNote: request.RequestNote}
	row := assignmentToRow(assignment)
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		update := tx.Model(&resourceAvailabilityRow{}).Where("id = ? AND is_available AND is_operational AND archived_at_utc IS NULL AND manned_by_user_id IS NOT NULL", row.ResourceID).Update("is_available", false)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrInvalid
		}
		return tx.Clauses(clause.Returning{}).Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	return s.getAssignmentUnscoped(ctx, assignment.ID)
}

func (s *Repo) LockAssignmentForTransition(ctx context.Context, id, actorID uuid.UUID, actorIsDispatcher bool, action string) (*Assignment, error) {
	db := dbFromContext(ctx, s.orm).WithContext(ctx)
	// Keep the device association stable until the transition commits. Match the
	// incident -> resource -> assignment order used when incidents release vehicles.
	var discovered assignmentRow
	if err := db.Take(&discovered, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if _, err := s.LockIncident(ctx, discovered.IncidentID); err != nil {
		return nil, err
	}
	if _, err := s.LockResource(ctx, discovered.ResourceID); err != nil {
		return nil, err
	}
	var row *assignmentRow
	var err error
	switch action {
	case "accept", "reject":
		row, err = lockMannedAssignment(db, id, actorID)
	case "cancel":
		if actorIsDispatcher {
			row, err = lockDispatcherAssignment(db, id, actorID)
		} else {
			row, err = lockAcceptedResponderAssignment(db, id, actorID)
		}
	case "complete":
		row, err = lockAcceptedResponderAssignment(db, id, actorID)
	default:
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	return rowToAssignment(*row), nil
}

func (assignmentRow) TableName() string {
	return "assignments"
}

func (resourceAvailabilityRow) TableName() string {
	return "resources"
}

func (s *Repo) assignmentQuery(ctx context.Context, userID uuid.UUID, dispatcher bool) *gorm.DB {
	query := dbFromContext(ctx, s.orm).WithContext(ctx).Table("assignments AS a").Joins("JOIN resources AS r ON r.id = a.resource_id")
	if dispatcher {
		return query.Joins("JOIN incidents AS i ON i.id = a.incident_id").Where("i.owner_user_id = ?", userID)
	}
	return query.Where("r.manned_by_user_id = ? OR a.accepted_by_user_id = ?", userID, userID)
}

func (s *Repo) getVisibleAssignment(query *gorm.DB, id uuid.UUID) (*Assignment, error) {
	var row assignmentRow
	err := query.Select("a.*, r.agency_id AS resource_agency_id").Where("a.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToAssignment(row), nil
}

func lockMannedAssignment(tx *gorm.DB, id, responderID uuid.UUID) (*assignmentRow, error) {
	return lockAssignment(tx.Table("assignments AS a").Joins("JOIN resources AS r ON r.id = a.resource_id").Where("a.id = ? AND r.manned_by_user_id = ?", id, responderID))
}

func lockDispatcherAssignment(tx *gorm.DB, id, dispatcherID uuid.UUID) (*assignmentRow, error) {
	return lockAssignment(tx.Table("assignments AS a").Joins("JOIN incidents AS i ON i.id = a.incident_id").Where("a.id = ? AND i.owner_user_id = ?", id, dispatcherID))
}

func lockAcceptedResponderAssignment(tx *gorm.DB, id, responderID uuid.UUID) (*assignmentRow, error) {
	return lockAssignment(tx.Table("assignments AS a").Where("a.id = ? AND a.status = ? AND a.accepted_by_user_id = ?", id, "accepted", responderID))
}

func lockAssignment(query *gorm.DB) (*assignmentRow, error) {
	var row assignmentRow
	err := query.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "a"}}).Select("a.*").Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Repo) SaveAssignmentTransition(ctx context.Context, updated *Assignment) error {
	db := dbFromContext(ctx, s.orm).WithContext(ctx)
	updatedRow := assignmentToRow(updated)
	if err := db.Model(&assignmentRow{}).Where("id = ?", updated.ID).Select("status", "accepted_by_user_id", "accepted_at_utc", "rejected_by_user_id", "rejected_at_utc", "cancelled_by_user_id", "cancelled_at_utc", "completed_by_user_id", "completed_at_utc", "freed_by_user_id", "freed_at_utc").Updates(updatedRow).Error; err != nil {
		return err
	}
	if updated.Status != "requested" && updated.Status != "accepted" {
		return db.Model(&resourceAvailabilityRow{}).Where("id = ?", updated.ResourceID).Update("is_available", true).Error
	}
	return nil
}

func (s *Repo) getAssignmentUnscoped(ctx context.Context, id uuid.UUID) (*Assignment, error) {
	var row assignmentRow
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Table("assignments AS a").
		Joins("JOIN resources AS r ON r.id = a.resource_id").
		Select("a.*, r.agency_id AS resource_agency_id").Where("a.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToAssignment(row), nil
}

func assignmentToRow(assignment *Assignment) assignmentRow {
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

func rowToAssignment(row assignmentRow) *Assignment {
	return &Assignment{
		ID: uuid.UUID(row.ID), IncidentID: row.IncidentID, ResourceID: row.ResourceID, ResourceAgencyID: row.ResourceAgencyID,
		Status: row.Status, RequestedByUserID: row.RequestedByUserID, RequestedAtUTC: row.RequestedAtUTC,
		AcceptedByUserID: row.AcceptedByUserID, AcceptedAtUTC: row.AcceptedAtUTC, RejectedByUserID: row.RejectedByUserID, RejectedAtUTC: row.RejectedAtUTC,
		CancelledByUserID: row.CancelledByUserID, CancelledAtUTC: row.CancelledAtUTC, CompletedByUserID: row.CompletedByUserID, CompletedAtUTC: row.CompletedAtUTC,
		FreedByUserID: row.FreedByUserID, FreedAtUTC: row.FreedAtUTC, RequestNote: row.RequestNote,
	}
}
