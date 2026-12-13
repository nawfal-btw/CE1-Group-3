package postgres

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SiteRepository struct {
	db     *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

func NewSiteRepository(db *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *SiteRepository {
	return &SiteRepository{db: db, logger: logger.With("layer", "repository"), tracer: tracer}
}

func (r *SiteRepository) GetAgency(ctx context.Context, id uuid.UUID) (*domain.Agency, error) {
	var row agencyRow
	if err := r.db.WithContext(ctx).Table("agencies").Where("id = ?", id).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	agency := agencyRowToDomain(row)
	coalitions, err := (&AgencyRepository{orm: r.db}).coalitions(ctx, []uuid.UUID{id})
	if err != nil {
		return nil, err
	}
	agency.Coalitions = coalitions[id]
	return agency, nil
}

func (r *SiteRepository) PatchAgency(ctx context.Context, input *domain.PatchAgencyDom) (*domain.Agency, error) {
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
	result := r.db.WithContext(ctx).Table("agencies").Where("id = ?", input.ID).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return r.GetAgency(ctx, input.ID)
}

func (r *SiteRepository) ListResources(ctx context.Context, filter domain.SiteResourceFilter) ([]*domain.Resource, *domain.ResourceCursor, error) {
	query := r.db.WithContext(ctx).Table("resources").Where("agency_id = ?", filter.AgencyID)
	if !filter.IncludeArchived {
		query = query.Where("archived_at_utc IS NULL")
	}
	if filter.Cursor != nil {
		query = query.Where("(created_at_utc, id) < (?, ?)", filter.Cursor.CreatedAtUTC, uuid.UUID(filter.Cursor.ID))
	}
	var rows []resourceRow
	if err := query.Order("created_at_utc DESC, id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var next *domain.ResourceCursor
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		next = &domain.ResourceCursor{CreatedAtUTC: last.CreatedAtUTC, ID: domain.ResourceID(last.ID)}
	}
	resources := make([]*domain.Resource, len(rows))
	for i := range rows {
		resources[i] = rowToResource(rows[i])
	}
	return resources, next, nil
}

func (r *SiteRepository) GetResource(ctx context.Context, id domain.ResourceID, agencyID uuid.UUID, includeArchived bool) (*domain.Resource, error) {
	query := dbFromContext(ctx, r.db).WithContext(ctx).Where("id = ? AND agency_id = ?", uuid.UUID(id), agencyID)
	if !includeArchived {
		query = query.Where("archived_at_utc IS NULL")
	}
	var row resourceRow
	if err := query.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrResourceNotFound
		}
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *SiteRepository) CreateResource(ctx context.Context, input *domain.CreateResourceDom) (*domain.Resource, error) {
	resource, err := domain.CreateResource(input)
	if err != nil {
		return nil, err
	}
	row := resourceRow{ID: uuid.UUID(resource.ID), AgencyID: resource.AgencyID, DisplayName: resource.DisplayName, CanonicalType: resource.CanonicalType, IsAvailable: resource.IsAvailable, IsOperational: resource.IsOperational, Attributes: resource.Attributes, TailscaleNodeID: resource.TailscaleNodeID}
	if err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockResourceAdmin(ctx, tx, resource.AgencyID); err != nil {
			return err
		}
		return tx.Create(&row).Error
	}); err != nil {
		if terminalAssociationConflict(err) {
			return nil, support.ErrConsoleConflict
		}
		return nil, err
	}
	return r.GetResource(ctx, resource.ID, resource.AgencyID, true)
}

func (r *SiteRepository) PatchResource(ctx context.Context, input *domain.PatchResourceDom) (*domain.Resource, error) {
	var row resourceRow
	actor, _ := support.IdentityFromContext(ctx)
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockResourceAdmin(ctx, tx, actor.AgencyID); err != nil {
			return err
		}
		if err := tx.Where("id = ? AND agency_id = ?", uuid.UUID(input.ID), actor.AgencyID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error; err != nil {
			return err
		}
		updated, err := domain.PatchResource(input, rowToResource(row))
		if err != nil {
			return err
		}
		updates := map[string]any{"updated_at_utc": gorm.Expr("clock_timestamp()")}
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
		if input.TailscaleNodeID.Set {
			updates["tailscale_node_id"] = updated.TailscaleNodeID
		}
		changed := (row.TailscaleNodeID == nil) != (updated.TailscaleNodeID == nil) || row.TailscaleNodeID != nil && updated.TailscaleNodeID != nil && *row.TailscaleNodeID != *updated.TailscaleNodeID
		if changed || !updated.IsOperational {
			if err := clearConsoleClaims(tx, row.ID); err != nil {
				return err
			}
		}
		return tx.Model(&resourceRow{}).Where("id = ?", row.ID).Updates(updates).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrResourceNotFound
		}
		if terminalAssociationConflict(err) {
			return nil, support.ErrConsoleConflict
		}
		return nil, err
	}
	return r.GetResource(ctx, input.ID, row.AgencyID, true)
}

func (r *SiteRepository) ArchiveResource(ctx context.Context, id domain.ResourceID, agencyID uuid.UUID) (*domain.Resource, error) {
	return r.setResourceArchived(ctx, id, agencyID, true)
}
func (r *SiteRepository) RestoreResource(ctx context.Context, id domain.ResourceID, agencyID uuid.UUID) (*domain.Resource, error) {
	return r.setResourceArchived(ctx, id, agencyID, false)
}

func (r *SiteRepository) setResourceArchived(ctx context.Context, id domain.ResourceID, agencyID uuid.UUID, archive bool) (*domain.Resource, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockResourceAdmin(ctx, tx, agencyID); err != nil {
			return err
		}
		var row resourceRow
		if err := tx.Where("id = ? AND agency_id = ?", uuid.UUID(id), agencyID).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&row).Error; err != nil {
			return err
		}
		if err := clearConsoleClaims(tx, row.ID); err != nil {
			return err
		}
		updates := map[string]any{"archived_at_utc": nil, "updated_at_utc": gorm.Expr("clock_timestamp()")}
		if archive {
			updates["archived_at_utc"] = gorm.Expr("clock_timestamp()")
			updates["is_operational"] = false
		}
		return tx.Model(&resourceRow{}).Where("id = ?", row.ID).Updates(updates).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrResourceNotFound
	}
	if err != nil {
		return nil, err
	}
	return r.GetResource(ctx, id, agencyID, true)
}

func lockResourceAdmin(ctx context.Context, tx *gorm.DB, agency uuid.UUID) error {
	actor, ok := support.IdentityFromContext(ctx)
	if !ok || actor.AgencyID != agency || actor.Role != support.RoleSiteAdministrator {
		return support.ErrUnauthorized
	}
	var id uuid.UUID
	err := tx.Raw("SELECT id FROM users WHERE id=? AND agency_id=? AND role='site_administrator' AND archived_at_utc IS NULL AND NOT browser_login_blocked FOR SHARE", actor.SubjectID, agency).Row().Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return support.ErrUnauthorized
	}
	return err
}

// Every caller holds the resource lock first. Order session locks identically to
// console mutations; restoration and association round trips never restore grants.
func clearConsoleClaims(tx *gorm.DB, id uuid.UUID) error {
	var hashes []struct{ TokenHash []byte }
	if err := tx.Table("auth.sessions").Select("token_hash").Where("claimed_resource_id = ?", id).Order("token_hash").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&hashes).Error; err != nil {
		return err
	}
	return tx.Table("auth.sessions").Where("claimed_resource_id = ?", id).Update("claimed_resource_id", nil).Error
}

func terminalAssociationConflict(err error) bool {
	var state interface{ SQLState() string }
	return errors.As(err, &state) && state.SQLState() == "23505"
}

func (r *SiteRepository) ListOperators(ctx context.Context, filter domain.SiteOperatorFilter) ([]*domain.Operator, *domain.OperatorCursor, error) {
	query := r.db.WithContext(ctx).Table("users AS u").Select("u.id, u.name, u.role, u.agency_id, u.created_at_utc, u.archived_at_utc, COALESCE(r.is_available, false) AS is_available").Joins("LEFT JOIN resources AS r ON r.manned_by_user_id = u.id AND r.archived_at_utc IS NULL").Where("u.agency_id = ?", filter.AgencyID)
	if !filter.IncludeArchived {
		query = query.Where("u.archived_at_utc IS NULL")
	}
	if filter.Cursor != nil {
		query = query.Where("(u.created_at_utc, u.id) < (?, ?)", filter.Cursor.CreatedAtUTC, filter.Cursor.ID)
	}
	var rows []operatorRow
	if err := query.Order("u.created_at_utc DESC, u.id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var next *domain.OperatorCursor
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		next = &domain.OperatorCursor{CreatedAtUTC: last.CreatedAtUTC, ID: last.ID}
	}
	result := make([]*domain.Operator, len(rows))
	for i := range rows {
		result[i] = rowToOperator(rows[i])
	}
	return result, next, nil
}
func (r *SiteRepository) GetOperator(ctx context.Context, id, agencyID uuid.UUID, includeArchived bool) (*domain.Operator, error) {
	query := r.db.WithContext(ctx).Table("users AS u").Select("u.id, u.name, u.role, u.agency_id, u.created_at_utc, u.archived_at_utc, COALESCE(r.is_available, false) AS is_available").Joins("LEFT JOIN resources AS r ON r.manned_by_user_id = u.id AND r.archived_at_utc IS NULL").Where("u.id = ? AND u.agency_id = ?", id, agencyID)
	if !includeArchived {
		query = query.Where("u.archived_at_utc IS NULL")
	}
	var row operatorRow
	if err := query.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return rowToOperator(row), nil
}
func (r *SiteRepository) CreateOperator(ctx context.Context, input *domain.CreateOperatorDom) (*domain.Operator, error) {
	operator, err := domain.CreateOperator(input)
	if err != nil {
		return nil, err
	}
	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer tx.Rollback()
	if err = tx.Table("users").Create(map[string]any{"id": operator.ID, "agency_id": operator.AgencyID, "name": operator.Name, "role": operator.Role}).Error; err != nil {
		return nil, err
	}
	scoped := *r
	scoped.db = tx
	result, err := scoped.GetOperator(ctx, operator.ID, operator.AgencyID, true)
	if err != nil {
		return nil, err
	}
	if tx.Commit().Error != nil {
		return nil, application.ErrProvisioningUncertain
	}
	return result, nil
}
func (r *SiteRepository) PatchOperator(ctx context.Context, input *domain.PatchOperatorDom) (*domain.Operator, error) {
	var row userRow
	if err := r.db.WithContext(ctx).Table("users").Select("id, name, role, agency_id").Where("id = ?", input.ID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	current := &domain.Operator{ID: row.ID, Name: row.Name, Role: row.Role, AgencyID: row.AgencyID}
	updated, err := domain.PatchOperator(input, current)
	if err != nil {
		return nil, err
	}
	if err = r.db.WithContext(ctx).Table("users").Where("id = ?", input.ID).Updates(map[string]any{"name": updated.Name, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
		return nil, err
	}
	return r.GetOperator(ctx, input.ID, row.AgencyID, true)
}
func (r *SiteRepository) ArchiveOperator(ctx context.Context, id, agencyID uuid.UUID) (*domain.Operator, error) {
	if err := r.db.WithContext(ctx).Table("users").Where("id = ? AND agency_id = ?", id, agencyID).Updates(map[string]any{"archived_at_utc": time.Now().UTC(), "updated_at_utc": time.Now().UTC()}).Error; err != nil {
		return nil, err
	}
	return r.GetOperator(ctx, id, agencyID, true)
}
func (r *SiteRepository) RestoreOperator(ctx context.Context, id, agencyID uuid.UUID) (*domain.Operator, error) {
	if err := r.db.WithContext(ctx).Table("users").Where("id = ? AND agency_id = ?", id, agencyID).Updates(map[string]any{"archived_at_utc": nil, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
		return nil, err
	}
	return r.GetOperator(ctx, id, agencyID, true)
}
