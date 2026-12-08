// This file implements persistence for site-administration operations. It owns database access
// and mapping while site-administration policies remain in the application and domain layers.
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

type SiteRepository struct {
	db     *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func (r *SiteRepository) CreateResource(ctx context.Context, input *domain.CreateResourceDom) (resource *domain.Resource, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.CreateResource")
	defer func() { support.EndSpan(span, err) }()

	row := resourceRow{
		ID:                uuid.UUID(input.ID),
		AgencyID:          input.AgencyID,
		DisplayName:       input.DisplayName,
		CanonicalType:     input.CanonicalType,
		Availability:      string(domain.ResourceUnassigned),
		OperationalStatus: string(input.OperationalStatus),
		Attributes:        input.Attributes,
	}
	if err = r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, err
	}
	return r.getResource(ctx, input.ID)
}

func (r *SiteRepository) PatchResource(ctx context.Context, input *domain.PatchResourceDom) (resource *domain.Resource, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.PatchResource")
	defer func() { support.EndSpan(span, err) }()

	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if input.DisplayName.Set {
		updates["display_name"] = input.DisplayName.Value
	}
	if input.CanonicalType.Set {
		updates["canonical_type"] = input.CanonicalType.Value
	}
	if input.OperationalStatus.Set {
		updates["operational_status"] = input.OperationalStatus.Value
	}
	if input.Attributes.Set {
		updates["attributes"] = input.Attributes.Value
	}

	if err = r.updateResource(ctx, input.ID, updates); err != nil {
		return nil, err
	}
	return r.getResource(ctx, input.ID)
}

func (r *SiteRepository) SetResourceOperationalStatus(ctx context.Context, id domain.ResourceID, status domain.ResourceOperationalStatus) (resource *domain.Resource, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.SetResourceOperationalStatus")
	defer func() { support.EndSpan(span, err) }()

	if err = r.updateResource(ctx, id, map[string]any{
		"operational_status": string(status),
		"updated_at_utc":     time.Now().UTC(),
	}); err != nil {
		return nil, err
	}
	return r.getResource(ctx, id)
}

func (r *SiteRepository) ArchiveResource(ctx context.Context, id domain.ResourceID) (resource *domain.Resource, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.ArchiveResource")
	defer func() { support.EndSpan(span, err) }()

	now := time.Now().UTC()
	if err = r.updateResource(ctx, id, map[string]any{"archived_at_utc": now, "updated_at_utc": now}); err != nil {
		return nil, err
	}
	return r.getResource(ctx, id)
}

func (r *SiteRepository) RestoreResource(ctx context.Context, id domain.ResourceID) (resource *domain.Resource, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.RestoreResource")
	defer func() { support.EndSpan(span, err) }()

	if err = r.updateResource(ctx, id, map[string]any{"archived_at_utc": nil, "updated_at_utc": time.Now().UTC()}); err != nil {
		return nil, err
	}
	return r.getResource(ctx, id)
}

func (r *SiteRepository) updateResource(ctx context.Context, id domain.ResourceID, updates map[string]any) error {
	result := r.db.WithContext(ctx).Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return domain.ErrResourceNotFound
	}
	return nil
}

func (r *SiteRepository) getResource(ctx context.Context, id domain.ResourceID) (*domain.Resource, error) {
	var row resourceRow
	if err := r.db.WithContext(ctx).Where("id = ?", uuid.UUID(id)).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrResourceNotFound
		}
		return nil, err
	}
	return rowToResource(row), nil
}

func NewSiteRepository(
	db *gorm.DB,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SiteRepository {
	return &SiteRepository{
		db:     db,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}
