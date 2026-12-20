// This file implements resource persistence with PostgreSQL and GORM. It owns query execution
// and mapping, while resource availability rules remain in the domain and application layers.
package repository

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"gorm.io/gorm"
)

type Resource struct {
	ID, AgencyID               uuid.UUID
	DisplayName, CanonicalType string
	IsAvailable, IsOperational bool
	MannedByUserID             *uuid.UUID
	Attributes                 json.RawMessage
	ArchivedAtUTC              *time.Time
	CreatedAtUTC, UpdatedAtUTC time.Time
}

type ResourceCatalogueEntry struct {
	ID, AgencyID                           uuid.UUID
	AgencyName, DisplayName, CanonicalType string
	IsAvailable, IsOperational, IsManned   bool
	Location                               *ResourceLocation `json:"location"` // last reported position, nil if none
}

// MannedResource returns the resource the user is currently manning (a responder's own vehicle).
func (s *Repo) MannedResource(ctx context.Context, userID uuid.UUID) (*ResourceCatalogueEntry, error) {
	var row resourceCatalogueRow
	if err := s.catalogueQuery(ctx).Where("r.manned_by_user_id = ?", userID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return catalogueRowToDomain(row), nil
}

type ResourceLocation struct {
	Latitude      float64   `json:"latitude"`
	Longitude     float64   `json:"longitude"`
	RecordedAtUTC time.Time `json:"recordedAtUtc"`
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
	TerminalSecret *string         `gorm:"column:terminal_secret"`
	CreatedAtUTC   time.Time       `gorm:"column:created_at_utc"`
	UpdatedAtUTC   time.Time       `gorm:"column:updated_at_utc"`
	ArchivedAtUTC  *time.Time      `gorm:"column:archived_at_utc"`
}

func (s *Repo) GetResource(ctx context.Context, id uuid.UUID, agencyID uuid.UUID) (_ *Resource, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_resource")
	defer span.End()
	if agencyID == uuid.Nil {
		return nil, ErrNotFound
	}
	query := s.orm.WithContext(ctx).Table("resources AS r").Where("r.archived_at_utc IS NULL AND r.agency_id = ?", agencyID)
	var row resourceRow
	err = query.Select("r.*").Where("r.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (s *Repo) GetResourceCatalogue(ctx context.Context, id uuid.UUID) (_ *ResourceCatalogueEntry, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_resource_catalogue")
	defer span.End()
	var row resourceCatalogueRow
	if err = s.catalogueQuery(ctx).Where("r.id = ?", uuid.UUID(id)).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return catalogueRowToDomain(row), nil
}

func (s *Repo) ListResourceCatalogue(ctx context.Context, agencyID *uuid.UUID, types []string) (_ []*ResourceCatalogueEntry, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.list_resource_catalogue")
	defer span.End()
	query := s.catalogueQuery(ctx)
	if agencyID != nil {
		query = query.Where("r.agency_id = ?", *agencyID)
	}
	if len(types) > 0 {
		query = query.Where("r.canonical_type IN ?", types)
	}
	var rows []resourceCatalogueRow
	if err = query.Order("r.created_at_utc DESC, r.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]*ResourceCatalogueEntry, len(rows))
	for i, row := range rows {
		result[i] = catalogueRowToDomain(row)
	}
	return result, nil
}

func (s *Repo) SetResourceManning(ctx context.Context, id, agencyID, userID uuid.UUID, terminalSecret string) (*Resource, error) {
	var row resourceRow
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND agency_id = ? AND archived_at_utc IS NULL AND (manned_by_user_id IS NULL OR manned_by_user_id = ?)", id, agencyID, userID).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if !matchesTerminalSecret(row.TerminalSecret, terminalSecret) {
			return support.ErrUnauthorized
		}
		if err := tx.Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(map[string]any{"manned_by_user_id": userID, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
			return err
		}
		return recordAudit(ctx, tx, auditEntry{EntityType: "resource", EntityID: id, AgencyID: &agencyID, Action: "manned", Changes: map[string]any{"manned_by_user_id": change(row.MannedByUserID, userID)}})
	})
	if err != nil {
		return nil, err
	}
	row.MannedByUserID = &userID
	return rowToResource(row), nil
}

func (s *Repo) ClearResourceManning(ctx context.Context, id, agencyID, userID uuid.UUID, terminalSecret string) (*Resource, error) {
	var row resourceRow
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ? AND agency_id = ? AND archived_at_utc IS NULL AND manned_by_user_id = ?", id, agencyID, userID).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if !matchesTerminalSecret(row.TerminalSecret, terminalSecret) {
			return support.ErrUnauthorized
		}
		if err := tx.Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(map[string]any{"manned_by_user_id": nil, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
			return err
		}
		return recordAudit(ctx, tx, auditEntry{EntityType: "resource", EntityID: id, AgencyID: &agencyID, Action: "unmanned", Changes: map[string]any{"manned_by_user_id": change(row.MannedByUserID, nil)}})
	})
	if err != nil {
		return nil, err
	}
	row.MannedByUserID = nil
	return rowToResource(row), nil
}

// VerifyResourceTerminalSecret checks a resource-local terminal credential without exposing it
// through the public Resource model or transport responses.
func (s *Repo) VerifyResourceTerminalSecret(ctx context.Context, id, agencyID uuid.UUID, terminalSecret string) error {
	var row resourceRow
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Select("terminal_secret").Where("id = ? AND agency_id = ? AND archived_at_utc IS NULL", id, agencyID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !matchesTerminalSecret(row.TerminalSecret, terminalSecret) {
		return support.ErrUnauthorized
	}
	return nil
}

func (s *Repo) ListSiteResources(ctx context.Context, agencyID uuid.UUID, includeArchived bool) (_ []*Resource, err error) {
	query := dbFromContext(ctx, s.orm).WithContext(ctx).Table("resources").Where("agency_id = ?", agencyID)
	if !includeArchived {
		query = query.Where("archived_at_utc IS NULL")
	}
	var rows []resourceRow
	if err = query.Order("created_at_utc DESC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]*Resource, len(rows))
	for i := range rows {
		result[i] = rowToResource(rows[i])
	}
	return result, nil
}

func (s *Repo) GetSiteResource(ctx context.Context, id uuid.UUID, agencyID uuid.UUID) (_ *Resource, err error) {
	query := dbFromContext(ctx, s.orm).WithContext(ctx).Where("id = ? AND agency_id = ?", uuid.UUID(id), agencyID)
	var row resourceRow
	if err = query.Take(&row).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (s *Repo) CreateSiteResource(ctx context.Context, agencyID uuid.UUID, displayName, canonicalType string, isOperational bool, attributes json.RawMessage) (_ *Resource, err error) {
	if err := validateSiteResource(displayName, canonicalType, attributes); err != nil {
		return nil, err
	}
	if err := s.checkResourceType(ctx, canonicalType); err != nil {
		return nil, err
	}
	row := resourceRow{ID: uuid.New(), AgencyID: agencyID, DisplayName: displayName, CanonicalType: canonicalType, IsAvailable: true, IsOperational: isOperational, Attributes: attributes}
	err = s.WithinTransaction(ctx, func(ctx context.Context) error {
		db := dbFromContext(ctx, s.orm).WithContext(ctx)
		if err := db.Create(&row).Error; err != nil {
			return err
		}
		return recordAudit(ctx, db, auditEntry{EntityType: "resource", EntityID: row.ID, AgencyID: &agencyID, Action: "created", Changes: map[string]any{
			"display_name": change(nil, displayName), "canonical_type": change(nil, canonicalType), "is_operational": change(nil, isOperational)}})
	})
	if err != nil {
		return nil, err
	}
	return s.GetSiteResource(ctx, uuid.UUID(row.ID), agencyID)
}

func (s *Repo) PatchSiteResource(ctx context.Context, id uuid.UUID, agencyID uuid.UUID, displayName, canonicalType Patch[string], isOperational Patch[bool], attributes Patch[json.RawMessage]) (_ *Resource, err error) {
	var row resourceRow
	if err = dbFromContext(ctx, s.orm).WithContext(ctx).Where("id = ? AND agency_id = ?", uuid.UUID(id), agencyID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if displayName.Set {
		if displayName.Value == nil || strings.TrimSpace(*displayName.Value) == "" {
			return nil, fmt.Errorf("%w: resource display name is required", ErrInvalid)
		}
		updates["display_name"] = *displayName.Value
	}
	if canonicalType.Set {
		if canonicalType.Value == nil || strings.TrimSpace(*canonicalType.Value) == "" {
			return nil, fmt.Errorf("%w: resource canonical type is required", ErrInvalid)
		}
		if err := s.checkResourceType(ctx, *canonicalType.Value); err != nil {
			return nil, err
		}
		updates["canonical_type"] = *canonicalType.Value
	}
	if isOperational.Set {
		if isOperational.Value == nil {
			return nil, fmt.Errorf("%w: resource operational status cannot be null", ErrInvalid)
		}
		updates["is_operational"] = *isOperational.Value
	}
	if attributes.Set {
		if attributes.Value != nil && !json.Valid(*attributes.Value) {
			return nil, fmt.Errorf("%w: attributes must be valid JSON", ErrInvalid)
		}
		updates["attributes"] = attributes.Value
	}
	before := map[string]any{"display_name": row.DisplayName, "canonical_type": row.CanonicalType, "is_operational": row.IsOperational, "attributes": row.Attributes}
	changes := map[string]any{}
	for column, value := range updates {
		if old, tracked := before[column]; tracked {
			changes[column] = change(old, value)
		}
	}
	err = s.WithinTransaction(ctx, func(ctx context.Context) error {
		db := dbFromContext(ctx, s.orm).WithContext(ctx)
		if err := db.Table("resources").Where("id = ? AND agency_id = ?", uuid.UUID(id), agencyID).Updates(updates).Error; err != nil {
			return err
		}
		return recordAudit(ctx, db, auditEntry{EntityType: "resource", EntityID: id, AgencyID: &agencyID, Action: "edited", Changes: changes})
	})
	if err != nil {
		return nil, err
	}
	return s.GetSiteResource(ctx, id, agencyID)
}

func (s *Repo) SetSiteResourceArchived(ctx context.Context, id uuid.UUID, agencyID uuid.UUID, archived bool) (*Resource, error) {
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if archived {
		now := time.Now().UTC()
		updates["archived_at_utc"] = now
		updates["is_operational"] = false
	} else {
		updates["archived_at_utc"] = nil
	}
	err := s.WithinTransaction(ctx, func(ctx context.Context) error {
		db := dbFromContext(ctx, s.orm).WithContext(ctx)
		result := db.Table("resources").Where("id = ? AND agency_id = ?", uuid.UUID(id), agencyID).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return recordAudit(ctx, db, auditEntry{EntityType: "resource", EntityID: id, AgencyID: &agencyID, Action: archiveAction(archived), Changes: map[string]any{"archived": change(!archived, archived)}})
	})
	if err != nil {
		return nil, err
	}
	return s.GetSiteResource(ctx, id, agencyID)
}

type resourceCatalogueRow struct {
	ID                    uuid.UUID
	AgencyID              uuid.UUID
	AgencyName            string
	DisplayName           string
	CanonicalType         string
	IsAvailable           bool
	IsOperational         bool
	IsManned              bool
	Latitude, Longitude   *float64
	LocationRecordedAtUTC *time.Time
}

func (s *Repo) catalogueQuery(ctx context.Context) *gorm.DB {
	return s.orm.WithContext(ctx).Table("resources AS r").Select("r.id, r.agency_id, a.name AS agency_name, r.display_name, r.canonical_type, r.is_available, r.is_operational, (r.manned_by_user_id IS NOT NULL) AS is_manned, rl.latitude, rl.longitude, rl.recorded_at_utc AS location_recorded_at_utc").Joins("JOIN agencies AS a ON a.id = r.agency_id").Joins("LEFT JOIN resource_locations AS rl ON rl.resource_id = r.id").Where("r.archived_at_utc IS NULL")
}
func catalogueRowToDomain(row resourceCatalogueRow) *ResourceCatalogueEntry {
	entry := &ResourceCatalogueEntry{ID: uuid.UUID(row.ID), AgencyID: row.AgencyID, AgencyName: row.AgencyName, DisplayName: row.DisplayName, CanonicalType: row.CanonicalType, IsAvailable: row.IsAvailable, IsOperational: row.IsOperational, IsManned: row.IsManned}
	if row.Latitude != nil && row.Longitude != nil && row.LocationRecordedAtUTC != nil {
		entry.Location = &ResourceLocation{Latitude: *row.Latitude, Longitude: *row.Longitude, RecordedAtUTC: row.LocationRecordedAtUTC.UTC()}
	}
	return entry
}
func rowToResource(row resourceRow) *Resource {
	return &Resource{ID: uuid.UUID(row.ID), AgencyID: row.AgencyID, DisplayName: row.DisplayName, CanonicalType: row.CanonicalType, IsAvailable: row.IsAvailable, IsOperational: row.IsOperational, MannedByUserID: row.MannedByUserID, Attributes: row.Attributes, CreatedAtUTC: row.CreatedAtUTC, UpdatedAtUTC: row.UpdatedAtUTC, ArchivedAtUTC: row.ArchivedAtUTC}
}

func matchesTerminalSecret(stored *string, supplied string) bool {
	return stored != nil && supplied != "" && subtle.ConstantTimeCompare([]byte(*stored), []byte(supplied)) == 1
}

// ResourceTypeOption is one node of the resource_types catalogue (levels 1-3).
type ResourceTypeOption struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Level      int     `json:"level"`
	ParentCode *string `json:"parentCode"`
}

func (s *Repo) GetResourceTypes(ctx context.Context) (types []ResourceTypeOption, err error) {
	err = s.orm.WithContext(ctx).Raw("SELECT code, name, level, parent_code FROM resource_types WHERE is_active ORDER BY level, sort_order").Scan(&types).Error
	return types, err
}

// checkResourceType accepts only active level-3 codes: the only types a resource can have.
func (s *Repo) checkResourceType(ctx context.Context, code string) error {
	var found bool
	if err := dbFromContext(ctx, s.orm).WithContext(ctx).Raw("SELECT EXISTS (SELECT 1 FROM resource_types WHERE code = ? AND level = 3 AND is_active)", code).Scan(&found).Error; err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("%w: unknown resource type %q", ErrInvalid, code)
	}
	return nil
}

func validateSiteResource(displayName, canonicalType string, attributes json.RawMessage) error {
	if strings.TrimSpace(displayName) == "" || strings.TrimSpace(canonicalType) == "" {
		return fmt.Errorf("%w: resource display name and canonical type are required", ErrInvalid)
	}
	if len(attributes) > 0 && !json.Valid(attributes) {
		return fmt.Errorf("%w: attributes must be valid JSON", ErrInvalid)
	}
	return nil
}
func (resourceRow) TableName() string { return "resources" }

func archiveAction(archived bool) string {
	if archived {
		return "archived"
	}
	return "restored"
}
