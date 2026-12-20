// This file implements agency persistence with PostgreSQL. It owns database access
// and mapping while agency policy remains in the domain and application layers.
package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Agency struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Description  *string   `json:"description"`
	AgencyType   string    `json:"agencyType"`
	CreatedAtUTC time.Time `json:"-"`
}

type agencyRow struct {
	ID           uuid.UUID `gorm:"column:id"`
	Name         string    `gorm:"column:name"`
	Description  *string   `gorm:"column:description"`
	AgencyType   string    `gorm:"column:agency_type"`
	CreatedAtUTC time.Time `gorm:"column:created_at_utc"`
}

func (s *Repo) GetSiteAgency(ctx context.Context, id uuid.UUID) (_ *Agency, err error) {
	var row agencyRow
	if err = dbFromContext(ctx, s.orm).WithContext(ctx).Table("agencies").Where("id = ?", id).Take(&row).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return agencyRowToAgency(row), nil
}

func (s *Repo) PatchSiteAgency(ctx context.Context, id uuid.UUID, name, description, agencyType Patch[string]) (_ *Agency, err error) {
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if name.Set {
		if name.Value == nil || strings.TrimSpace(*name.Value) == "" {
			return nil, fmt.Errorf("%w: agency name is required", ErrInvalid)
		}
		updates["name"] = *name.Value
	}
	if description.Set {
		updates["description"] = description.Value
	}
	if agencyType.Set {
		if agencyType.Value == nil || strings.TrimSpace(*agencyType.Value) == "" {
			return nil, fmt.Errorf("%w: agency type is required", ErrInvalid)
		}
		updates["agency_type"] = *agencyType.Value
	}
	err = s.WithinTransaction(ctx, func(ctx context.Context) error {
		before, err := s.GetSiteAgency(ctx, id)
		if err != nil {
			return err
		}
		db := dbFromContext(ctx, s.orm).WithContext(ctx)
		if err := db.Table("agencies").Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		old := map[string]any{"name": before.Name, "description": before.Description, "agency_type": before.AgencyType}
		changes := map[string]any{}
		for column, value := range updates {
			if previous, tracked := old[column]; tracked {
				changes[column] = change(previous, value)
			}
		}
		return recordAudit(ctx, db, auditEntry{EntityType: "agency", EntityID: id, AgencyID: &id, Action: "edited", Changes: changes})
	})
	if err != nil {
		return nil, err
	}
	return s.GetSiteAgency(ctx, id)
}

func agencyRowToAgency(row agencyRow) *Agency {
	return &Agency{ID: row.ID, Name: row.Name, Description: row.Description, AgencyType: row.AgencyType, CreatedAtUTC: row.CreatedAtUTC}
}
