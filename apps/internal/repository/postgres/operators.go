package postgres

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type OperatorRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type operatorRow struct {
	ID            uuid.UUID  `gorm:"column:id"`
	Name          string     `gorm:"column:name"`
	Role          string     `gorm:"column:role"`
	AgencyID      uuid.UUID  `gorm:"column:agency_id"`
	IsAvailable   bool       `gorm:"column:is_available"`
	CreatedAtUTC  time.Time  `gorm:"column:created_at_utc"`
	ArchivedAtUTC *time.Time `gorm:"column:archived_at_utc"`
}

func NewOperatorRepository(
	orm *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *OperatorRepository {
	return &OperatorRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}

func (r *OperatorRepository) GetOperator(ctx context.Context, id uuid.UUID, scope domain.OperatorVisibilityScope) (_ *domain.Operator, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetOperator")
	defer func() { support.EndSpan(span, err) }()
	query, visible := r.visibilityQuery(ctx, scope)
	if !visible {
		return nil, domain.ErrNotFound
	}
	var row operatorRow
	if err = query.Where("u.id = ?", id).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return rowToOperator(row), nil
}

func (r *OperatorRepository) ListOperators(ctx context.Context, filter domain.ListOperatorsDom) (_ []*domain.Operator, next *domain.OperatorCursor, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.ListOperators")
	defer func() { support.EndSpan(span, err) }()
	query, visible := r.visibilityQuery(ctx, filter.Scope)
	if !visible {
		return []*domain.Operator{}, nil, nil
	}
	if filter.AgencyID != nil {
		query = query.Where("u.agency_id = ?", *filter.AgencyID)
	}
	if len(filter.Roles) > 0 {
		query = query.Where("u.role IN ?", filter.Roles)
	}
	if filter.Available != nil {
		query = query.Where("COALESCE(r.is_available, false) = ?", *filter.Available)
	}
	if filter.Cursor != nil {
		query = query.Where("(u.created_at_utc, u.id) < (?, ?)", filter.Cursor.CreatedAtUTC, filter.Cursor.ID)
	}
	var rows []operatorRow
	if err = query.Order("u.created_at_utc DESC, u.id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		next = &domain.OperatorCursor{CreatedAtUTC: last.CreatedAtUTC.UTC(), ID: last.ID}
	}
	operators := make([]*domain.Operator, len(rows))
	for i, row := range rows {
		operators[i] = rowToOperator(row)
	}
	return operators, next, nil
}

func (r *OperatorRepository) GetActiveAssignment(ctx context.Context, operatorID uuid.UUID, scope domain.AssignmentVisibilityScope) (_ *domain.Assignment, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetOperatorActiveAssignment")
	defer func() { support.EndSpan(span, err) }()
	var row assignmentRow
	query, visible := NewAssignmentRepository(r.orm, r.logger, r.tracer).assignmentVisibilityQuery(ctx, scope)
	if !visible {
		return nil, domain.ErrAssignmentNotFound
	}
	err = query.
		Joins("LEFT JOIN assignment_crew_members AS cm ON cm.assignment_id = a.id AND cm.user_id = ? AND cm.left_at_utc IS NULL", operatorID).
		Select("a.*, r.agency_id AS resource_agency_id").
		Where("a.status = ? AND (a.accepted_by_user_id = ? OR cm.id IS NOT NULL)", domain.AssignmentStatusAccepted, operatorID).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrAssignmentNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToAssignment(row), nil
}

func (r *OperatorRepository) visibilityQuery(ctx context.Context, scope domain.OperatorVisibilityScope) (*gorm.DB, bool) {
	query := r.orm.WithContext(ctx).Table("users AS u").
		Joins("LEFT JOIN resources AS r ON r.manned_by_user_id = u.id AND r.archived_at_utc IS NULL").
		Select("u.id, u.name, u.role, u.agency_id, u.created_at_utc, COALESCE(r.is_available, false) AS is_available").
		Where("u.archived_at_utc IS NULL")
	if scope.AgencyID == uuid.Nil {
		return query, false
	}
	if !scope.IncludeCoalitions {
		return query.Where("u.agency_id = ?", scope.AgencyID), true
	}
	return query.Joins("JOIN agencies AS operator_agency ON operator_agency.id = u.agency_id").
		Joins("JOIN agencies AS caller_agency ON caller_agency.id = ?", scope.AgencyID).
		Where("u.agency_id = ? OR caller_agency.coalition_ids && operator_agency.coalition_ids", scope.AgencyID), true
}

func rowToOperator(row operatorRow) *domain.Operator {
	return &domain.Operator{ID: row.ID, Name: row.Name, Role: row.Role, AgencyID: row.AgencyID, IsAvailable: row.IsAvailable, CreatedAtUTC: row.CreatedAtUTC, ArchivedAtUTC: row.ArchivedAtUTC}
}
