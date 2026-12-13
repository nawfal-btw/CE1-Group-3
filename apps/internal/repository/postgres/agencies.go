// This file implements agency persistence with PostgreSQL. It owns database access
// and mapping while agency policy remains in the domain and application layers.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"gorm.io/gorm"
)

type agencyRow struct {
	ID           uuid.UUID `gorm:"column:id"`
	Name         string    `gorm:"column:name"`
	Description  *string   `gorm:"column:description"`
	AgencyType   string    `gorm:"column:agency_type"`
	CreatedAtUTC time.Time `gorm:"column:created_at_utc"`
}

func (s *Store) GetSiteAgency(ctx context.Context, id uuid.UUID) (_ *domain.Agency, err error) {
	var row agencyRow
	if err = dbFromContext(ctx, s.orm).WithContext(ctx).Table("agencies").Where("id = ?", id).Take(&row).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return agencyRowToDomain(row), nil
}

func (s *Store) PatchSiteAgency(ctx context.Context, input *domain.PatchAgencyDom) (_ *domain.Agency, err error) {
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if input.Name.Set {
		updates["name"] = input.Name.Value
	}
	if input.Description.Set {
		updates["description"] = input.Description.Value
	}
	if input.AgencyType.Set {
		updates["agency_type"] = input.AgencyType.Value
	}
	result := dbFromContext(ctx, s.orm).WithContext(ctx).Table("agencies").Where("id = ?", input.ID).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return s.GetSiteAgency(ctx, input.ID)
}

func agencyRowToDomain(row agencyRow) *domain.Agency {
	return &domain.Agency{ID: row.ID, Name: row.Name, Description: row.Description, AgencyType: row.AgencyType, CreatedAtUTC: row.CreatedAtUTC}
}
