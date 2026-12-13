// This file implements agency persistence with PostgreSQL. It owns database access
// and mapping while agency policy remains in the domain and application layers.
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

type AgencyRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type agencyRow struct {
	ID           uuid.UUID `gorm:"column:id"`
	Name         string    `gorm:"column:name"`
	Description  *string   `gorm:"column:description"`
	AgencyType   string    `gorm:"column:agency_type"`
	CreatedAtUTC time.Time `gorm:"column:created_at_utc"`
}

func NewAgencyRepository(
	orm *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AgencyRepository {
	return &AgencyRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}

func (r *AgencyRepository) GetAgency(ctx context.Context, id uuid.UUID, scope domain.AgencyVisibilityScope) (_ *domain.Agency, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetAgency")
	defer func() { support.EndSpan(span, err) }()
	query, visible := r.visibilityQuery(ctx, scope)
	if !visible {
		return nil, domain.ErrNotFound
	}
	var row agencyRow
	if err = query.Where("a.id = ?", id).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	agency := agencyRowToDomain(row)
	coalitions, err := r.coalitions(ctx, []uuid.UUID{id})
	if err != nil {
		return nil, err
	}
	agency.Coalitions = coalitions[id]
	return agency, nil
}

func (r *AgencyRepository) ListAgencies(ctx context.Context, filter domain.ListAgenciesDom) (_ []*domain.Agency, next *domain.AgencyCursor, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.ListAgencies")
	defer func() { support.EndSpan(span, err) }()
	query, visible := r.visibilityQuery(ctx, filter.Scope)
	if !visible {
		return []*domain.Agency{}, nil, nil
	}
	if filter.CoalitionID != nil {
		query = query.Where("? = ANY(a.coalition_ids)", *filter.CoalitionID)
	}
	if filter.AgencyType != nil {
		query = query.Where("a.agency_type = ?", *filter.AgencyType)
	}
	if filter.Cursor != nil {
		query = query.Where("(a.created_at_utc, a.id) < (?, ?)", filter.Cursor.CreatedAtUTC, filter.Cursor.ID)
	}
	var rows []agencyRow
	if err = query.Order("a.created_at_utc DESC, a.id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		next = &domain.AgencyCursor{CreatedAtUTC: last.CreatedAtUTC.UTC(), ID: last.ID}
	}
	ids := make([]uuid.UUID, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	coalitions, err := r.coalitions(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	result := make([]*domain.Agency, len(rows))
	for i := range rows {
		result[i] = agencyRowToDomain(rows[i])
		result[i].Coalitions = coalitions[rows[i].ID]
	}
	return result, next, nil
}

func (r *AgencyRepository) visibilityQuery(ctx context.Context, scope domain.AgencyVisibilityScope) (*gorm.DB, bool) {
	query := r.orm.WithContext(ctx).Table("agencies AS a")
	if scope.AgencyID == uuid.Nil {
		return query, false
	}
	if !scope.IncludeCoalitions {
		return query.Where("a.id = ?", scope.AgencyID), true
	}
	return query.Joins("JOIN agencies AS caller ON caller.id = ?", scope.AgencyID).
		Where("a.id = ? OR caller.coalition_ids && a.coalition_ids", scope.AgencyID), true
}

func (r *AgencyRepository) coalitions(ctx context.Context, agencyIDs []uuid.UUID) (map[uuid.UUID][]domain.Coalition, error) {
	result := make(map[uuid.UUID][]domain.Coalition, len(agencyIDs))
	if len(agencyIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		AgencyID uuid.UUID `gorm:"column:agency_id"`
		ID       uuid.UUID `gorm:"column:id"`
		Name     string    `gorm:"column:name"`
	}
	err := r.orm.WithContext(ctx).Table("agencies AS a").
		Select("a.id AS agency_id, c.id, c.name").
		Joins("JOIN coalitions AS c ON c.id = ANY(a.coalition_ids)").
		Where("a.id IN ?", agencyIDs).
		Order("c.name ASC, c.id ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.AgencyID] = append(result[row.AgencyID], domain.Coalition{ID: row.ID, Name: row.Name})
	}
	return result, nil
}

func agencyRowToDomain(row agencyRow) *domain.Agency {
	return &domain.Agency{ID: row.ID, Name: row.Name, Description: row.Description, AgencyType: row.AgencyType, CreatedAtUTC: row.CreatedAtUTC}
}
