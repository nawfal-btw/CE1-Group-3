// This file implements resource persistence with PostgreSQL and GORM. It owns query execution
// and mapping, while resource availability rules remain in the domain and application layers.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type ResourceRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type resourceRow struct {
	ID             uuid.UUID       `gorm:"column:id"`
	AgencyID       uuid.UUID       `gorm:"column:agency_id"`
	DisplayName    string          `gorm:"column:display_name"`
	CanonicalType  string          `gorm:"column:canonical_type"`
	IsAvailable    bool            `gorm:"column:is_available"`
	IsOperational  bool            `gorm:"column:is_operational"`
	MannedByUserID *uuid.UUID      `gorm:"column:manned_by_user_id"`
	Attributes     json.RawMessage `gorm:"column:attributes"`
	CreatedAtUTC   time.Time       `gorm:"column:created_at_utc"`
	UpdatedAtUTC   time.Time       `gorm:"column:updated_at_utc"`
	ArchivedAtUTC  *time.Time      `gorm:"column:archived_at_utc"`
	// Last reported position, filled by withLocation's LEFT JOIN on resource_locations.
	// Read-only ("->"): never written to the resources table. NULL when no position was reported.
	LocationLatitude      *float64   `gorm:"column:location_latitude;->"`
	LocationLongitude     *float64   `gorm:"column:location_longitude;->"`
	LocationRecordedAtUTC *time.Time `gorm:"column:location_recorded_at_utc;->"`
}

// withLocation adds each resource's last reported position to a query on "resources AS r".
// LEFT JOIN keeps resources that have no position yet.
func withLocation(query *gorm.DB) *gorm.DB {
	return query.
		Joins("LEFT JOIN resource_locations AS rl ON rl.resource_id = r.id").
		Select("r.*, rl.latitude AS location_latitude, rl.longitude AS location_longitude, rl.recorded_at_utc AS location_recorded_at_utc")
}

func NewResourceRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *ResourceRepository {
	return &ResourceRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}

func (r *ResourceRepository) GetResource(ctx context.Context, id domain.ResourceID, scope domain.ResourceVisibilityScope) (_ *domain.Resource, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetResource")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	query, visible := r.resourceVisibilityQuery(ctx, scope)
	if !visible {
		return nil, domain.ErrResourceNotFound
	}
	var row resourceRow
	err = withLocation(query).Where("r.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrResourceNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *ResourceRepository) ListResources(ctx context.Context, filter domain.ListResourcesDom) (resources []*domain.Resource, nextCursor *domain.ResourceCursor, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.ListResources")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	query, visible := r.resourceVisibilityQuery(ctx, filter.Scope)
	if !visible {
		return []*domain.Resource{}, nil, nil
	}
	if filter.AgencyID != nil {
		query = query.Where("r.agency_id = ?", *filter.AgencyID)
	}
	if len(filter.Types) > 0 {
		query = query.Where("r.canonical_type IN ?", filter.Types)
	}
	if filter.Available != nil {
		query = query.Where("r.is_available = ?", *filter.Available)
	}
	if filter.IncidentID != nil {
		assignmentResources := r.orm.WithContext(ctx).Table("assignments").
			Select("resource_id").
			Where("incident_id = ?", *filter.IncidentID)
		query = query.Where("r.id IN (?)", assignmentResources)
	}
	if filter.Cursor != nil {
		query = query.Where("(r.created_at_utc, r.id) < (?, ?)", filter.Cursor.CreatedAtUTC, uuid.UUID(filter.Cursor.ID))
	}
	var rows []resourceRow
	if err = withLocation(query).Order("r.created_at_utc DESC, r.id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		nextCursor = &domain.ResourceCursor{CreatedAtUTC: last.CreatedAtUTC.UTC(), ID: domain.ResourceID(last.ID)}
	}
	resources = make([]*domain.Resource, len(rows))
	for i, row := range rows {
		resources[i] = rowToResource(row)
	}
	return resources, nextCursor, nil
}

func (r *ResourceRepository) SetResourceManning(ctx context.Context, id domain.ResourceID, userID uuid.UUID) (*domain.Resource, error) {
	var row resourceRow
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND (manned_by_user_id IS NULL OR manned_by_user_id = ?)", uuid.UUID(id), userID).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrResourceNotFound
			}
			return err
		}
		if _, err := domain.SetResourceManning(rowToResource(row), userID); err != nil {
			return err
		}
		if err := tx.Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(map[string]any{"manned_by_user_id": userID, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
			return err
		}
		row.MannedByUserID = &userID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *ResourceRepository) ClearResourceManning(ctx context.Context, id domain.ResourceID, userID uuid.UUID) (*domain.Resource, error) {
	var row resourceRow
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND manned_by_user_id = ?", uuid.UUID(id), userID).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrResourceNotFound
			}
			return err
		}
		if _, err := domain.ClearResourceManning(rowToResource(row), userID); err != nil {
			return err
		}
		if err := tx.Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(map[string]any{"manned_by_user_id": nil, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
			return err
		}
		row.MannedByUserID = nil
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *ResourceRepository) resourceVisibilityQuery(ctx context.Context, scope domain.ResourceVisibilityScope) (*gorm.DB, bool) {
	query := r.orm.WithContext(ctx).Table("resources AS r").Where("r.archived_at_utc IS NULL")
	if scope.AgencyID == uuid.Nil {
		return query, false
	}
	if !scope.IncludeCoalitions {
		return query.Where("r.agency_id = ?", scope.AgencyID), true
	}
	query = query.Joins("JOIN agencies AS resource_agency ON resource_agency.id = r.agency_id").
		Joins("JOIN agencies AS caller_agency ON caller_agency.id = ?", scope.AgencyID)
	return query.Where("r.agency_id = ? OR caller_agency.coalition_ids && resource_agency.coalition_ids", scope.AgencyID), true
}

func rowToResource(row resourceRow) *domain.Resource {
	resource := &domain.Resource{ID: domain.ResourceID(row.ID), AgencyID: row.AgencyID, DisplayName: row.DisplayName, CanonicalType: row.CanonicalType, IsAvailable: row.IsAvailable, IsOperational: row.IsOperational, MannedByUserID: row.MannedByUserID, Attributes: row.Attributes, CreatedAtUTC: row.CreatedAtUTC, UpdatedAtUTC: row.UpdatedAtUTC, ArchivedAtUTC: row.ArchivedAtUTC}
	if row.LocationLatitude != nil && row.LocationLongitude != nil && row.LocationRecordedAtUTC != nil {
		resource.Location = &domain.ResourceLocation{Latitude: *row.LocationLatitude, Longitude: *row.LocationLongitude, RecordedAtUTC: row.LocationRecordedAtUTC.UTC()}
	}
	return resource
}

func (resourceRow) TableName() string {
	return "resources"
}
