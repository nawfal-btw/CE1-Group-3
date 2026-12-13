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
}

func NewResourceRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *ResourceRepository {
	return &ResourceRepository{
		orm:    orm,
		logger: logger.With("layer", "repository", "component", "postgres"),
		tracer: tracer,
	}
}

func (r *ResourceRepository) GetResource(ctx context.Context, id domain.ResourceID, scope domain.ResourceVisibilityScope) (_ *domain.Resource, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.get_resource")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	query, visible := r.resourceVisibilityQuery(ctx, scope)
	if !visible {
		return nil, domain.ErrResourceNotFound
	}
	var row resourceRow
	err = query.Select("r.*").Where("r.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrResourceNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *ResourceRepository) GetResourceCatalogue(ctx context.Context, id domain.ResourceID, _ domain.ResourceCataloguePolicy) (_ *domain.ResourceCatalogueEntry, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.get_resource_catalogue")
	defer func() { support.EndSpan(span, err) }()
	var row resourceCatalogueRow
	if err = r.catalogueQuery(ctx).Where("r.id = ?", uuid.UUID(id)).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrResourceNotFound
		}
		return nil, err
	}
	return catalogueRowToDomain(row), nil
}

func (r *ResourceRepository) ListResourceCatalogue(ctx context.Context, _ domain.ResourceCataloguePolicy) (_ []*domain.ResourceCatalogueEntry, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.list_resource_catalogue")
	defer func() { support.EndSpan(span, err) }()
	var rows []resourceCatalogueRow
	if err = r.catalogueQuery(ctx).Order("r.created_at_utc DESC, r.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]*domain.ResourceCatalogueEntry, len(rows))
	for i, row := range rows {
		result[i] = catalogueRowToDomain(row)
	}
	return result, nil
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
		return tx.Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(map[string]any{"manned_by_user_id": userID, "updated_at_utc": time.Now().UTC()}).Error
	})
	if err != nil {
		return nil, err
	}
	row.MannedByUserID = &userID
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
		return tx.Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(map[string]any{"manned_by_user_id": nil, "updated_at_utc": time.Now().UTC()}).Error
	})
	if err != nil {
		return nil, err
	}
	row.MannedByUserID = nil
	return rowToResource(row), nil
}

func (r *ResourceRepository) ListSiteResources(ctx context.Context, filter domain.SiteResourceFilter) (_ []*domain.Resource, err error) {
	query := dbFromContext(ctx, r.orm).WithContext(ctx).Table("resources").Where("agency_id = ?", filter.AgencyID)
	if !filter.IncludeArchived {
		query = query.Where("archived_at_utc IS NULL")
	}
	var rows []resourceRow
	if err = query.Order("created_at_utc DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]*domain.Resource, len(rows))
	for i := range rows {
		result[i] = rowToResource(rows[i])
	}
	return result, nil
}

func (r *ResourceRepository) GetSiteResource(ctx context.Context, id domain.ResourceID, agencyID uuid.UUID, includeArchived bool) (_ *domain.Resource, err error) {
	query := dbFromContext(ctx, r.orm).WithContext(ctx).Where("id = ? AND agency_id = ?", uuid.UUID(id), agencyID)
	if !includeArchived {
		query = query.Where("archived_at_utc IS NULL")
	}
	var row resourceRow
	if err = query.Take(&row).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrResourceNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *ResourceRepository) CreateSiteResource(ctx context.Context, input *domain.CreateResourceDom) (_ *domain.Resource, err error) {
	resource, err := domain.CreateResource(input)
	if err != nil {
		return nil, err
	}
	row := resourceRow{ID: uuid.UUID(resource.ID), AgencyID: resource.AgencyID, DisplayName: resource.DisplayName, CanonicalType: resource.CanonicalType, IsAvailable: resource.IsAvailable, IsOperational: resource.IsOperational, Attributes: resource.Attributes}
	if err = dbFromContext(ctx, r.orm).WithContext(ctx).Create(&row).Error; err != nil {
		return nil, err
	}
	return r.GetSiteResource(ctx, resource.ID, resource.AgencyID, true)
}

func (r *ResourceRepository) PatchSiteResource(ctx context.Context, input *domain.PatchResourceDom) (_ *domain.Resource, err error) {
	var row resourceRow
	if err = dbFromContext(ctx, r.orm).WithContext(ctx).Where("id = ?", uuid.UUID(input.ID)).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrResourceNotFound
		}
		return nil, err
	}
	updated, err := domain.PatchResource(input, rowToResource(row))
	if err != nil {
		return nil, err
	}
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if input.DisplayName.Set {
		updates["display_name"] = updated.DisplayName
	}
	if input.CanonicalType.Set {
		updates["canonical_type"] = updated.CanonicalType
	}
	if input.IsOperational.Set {
		updates["is_operational"] = updated.IsOperational
	}
	if input.Attributes.Set {
		updates["attributes"] = updated.Attributes
	}
	if err = dbFromContext(ctx, r.orm).WithContext(ctx).Table("resources").Where("id = ?", uuid.UUID(input.ID)).Updates(updates).Error; err != nil {
		return nil, err
	}
	return r.GetSiteResource(ctx, input.ID, row.AgencyID, true)
}

func (r *ResourceRepository) ArchiveSiteResource(ctx context.Context, id domain.ResourceID, agencyID uuid.UUID) (_ *domain.Resource, err error) {
	return r.setSiteResourceArchived(ctx, id, agencyID, true)
}
func (r *ResourceRepository) RestoreSiteResource(ctx context.Context, id domain.ResourceID, agencyID uuid.UUID) (_ *domain.Resource, err error) {
	return r.setSiteResourceArchived(ctx, id, agencyID, false)
}
func (r *ResourceRepository) setSiteResourceArchived(ctx context.Context, id domain.ResourceID, agencyID uuid.UUID, archived bool) (*domain.Resource, error) {
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if archived {
		now := time.Now().UTC()
		updates["archived_at_utc"] = now
		updates["is_operational"] = false
	} else {
		updates["archived_at_utc"] = nil
	}
	result := dbFromContext(ctx, r.orm).WithContext(ctx).Table("resources").Where("id = ? AND agency_id = ?", uuid.UUID(id), agencyID).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, domain.ErrResourceNotFound
	}
	return r.GetSiteResource(ctx, id, agencyID, true)
}

func (r *ResourceRepository) resourceVisibilityQuery(ctx context.Context, scope domain.ResourceVisibilityScope) (*gorm.DB, bool) {
	query := r.orm.WithContext(ctx).Table("resources AS r").Where("r.archived_at_utc IS NULL")
	if scope.AgencyID == uuid.Nil {
		return query, false
	}
	return query.Where("r.agency_id = ?", scope.AgencyID), true
}

type resourceCatalogueRow struct {
	ID            uuid.UUID
	AgencyID      uuid.UUID
	AgencyName    string
	DisplayName   string
	CanonicalType string
	IsAvailable   bool
	IsOperational bool
	IsManned      bool
}

func (r *ResourceRepository) catalogueQuery(ctx context.Context) *gorm.DB {
	return r.orm.WithContext(ctx).Table("resources AS r").Select("r.id, r.agency_id, a.name AS agency_name, r.display_name, r.canonical_type, r.is_available, r.is_operational, (r.manned_by_user_id IS NOT NULL) AS is_manned").Joins("JOIN agencies AS a ON a.id = r.agency_id").Where("r.archived_at_utc IS NULL")
}
func catalogueRowToDomain(row resourceCatalogueRow) *domain.ResourceCatalogueEntry {
	return &domain.ResourceCatalogueEntry{ID: domain.ResourceID(row.ID), AgencyID: row.AgencyID, AgencyName: row.AgencyName, DisplayName: row.DisplayName, CanonicalType: row.CanonicalType, IsAvailable: row.IsAvailable, IsOperational: row.IsOperational, IsManned: row.IsManned}
}
func rowToResource(row resourceRow) *domain.Resource {
	return &domain.Resource{ID: domain.ResourceID(row.ID), AgencyID: row.AgencyID, DisplayName: row.DisplayName, CanonicalType: row.CanonicalType, IsAvailable: row.IsAvailable, IsOperational: row.IsOperational, MannedByUserID: row.MannedByUserID, Attributes: row.Attributes, CreatedAtUTC: row.CreatedAtUTC, UpdatedAtUTC: row.UpdatedAtUTC, ArchivedAtUTC: row.ArchivedAtUTC}
}
func (resourceRow) TableName() string { return "resources" }
