package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"gorm.io/gorm"
)

type operatorRow struct {
	ID            uuid.UUID  `gorm:"column:id"`
	Name          string     `gorm:"column:name"`
	Role          string     `gorm:"column:role"`
	AgencyID      uuid.UUID  `gorm:"column:agency_id"`
	IsAvailable   bool       `gorm:"column:is_available"`
	CreatedAtUTC  time.Time  `gorm:"column:created_at_utc"`
	ArchivedAtUTC *time.Time `gorm:"column:archived_at_utc"`
}

func (s *Store) ListDispatcherDirectory(ctx context.Context) (_ []*domain.DispatcherDirectoryEntry, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.list_dispatcher_directory")
	defer func() { support.EndSpan(span, err) }()
	var entries []*domain.DispatcherDirectoryEntry
	err = s.orm.WithContext(ctx).Table("users AS u").Select("u.id, u.name, u.agency_id, a.name AS agency_name").Joins("JOIN agencies AS a ON a.id = u.agency_id").Where("u.role = ? AND u.archived_at_utc IS NULL", "dispatcher").Order("u.name ASC, u.id ASC").Find(&entries).Error
	return entries, err
}

func (s *Store) ListSiteOperators(ctx context.Context, filter domain.SiteOperatorFilter) (_ []*domain.Operator, err error) {
	query := s.siteOperatorQuery(ctx).Where("u.agency_id = ?", filter.AgencyID)
	if !filter.IncludeArchived {
		query = query.Where("u.archived_at_utc IS NULL")
	}
	var rows []operatorRow
	if err = query.Order("u.created_at_utc DESC, u.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]*domain.Operator, len(rows))
	for i := range rows {
		result[i] = rowToOperator(rows[i])
	}
	return result, nil
}

func (s *Store) GetSiteOperator(ctx context.Context, id, agencyID uuid.UUID, includeArchived bool) (_ *domain.Operator, err error) {
	query := s.siteOperatorQuery(ctx).Where("u.id = ? AND u.agency_id = ?", id, agencyID)
	if !includeArchived {
		query = query.Where("u.archived_at_utc IS NULL")
	}
	var row operatorRow
	if err = query.Take(&row).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToOperator(row), nil
}

func (s *Store) CreateSiteOperator(ctx context.Context, input *domain.CreateOperatorDom) (_ *domain.Operator, err error) {
	operator, err := domain.CreateOperator(input)
	if err != nil {
		return nil, err
	}
	if err = dbFromContext(ctx, s.orm).WithContext(ctx).Table("users").Create(map[string]any{"id": operator.ID, "agency_id": operator.AgencyID, "name": operator.Name, "role": operator.Role}).Error; err != nil {
		return nil, err
	}
	return s.GetSiteOperator(ctx, operator.ID, operator.AgencyID, true)
}

func (s *Store) PatchSiteOperator(ctx context.Context, input *domain.PatchOperatorDom) (_ *domain.Operator, err error) {
	var row operatorRow
	if err = dbFromContext(ctx, s.orm).WithContext(ctx).Table("users").Select("id, name, role, agency_id").Where("id = ?", input.ID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	updated, err := domain.PatchOperator(input, rowToOperator(row))
	if err != nil {
		return nil, err
	}
	if err = dbFromContext(ctx, s.orm).WithContext(ctx).Table("users").Where("id = ?", input.ID).Updates(map[string]any{"name": updated.Name, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
		return nil, err
	}
	return s.GetSiteOperator(ctx, input.ID, row.AgencyID, true)
}

func (s *Store) ArchiveSiteOperator(ctx context.Context, id, agencyID uuid.UUID) (_ *domain.Operator, err error) {
	return s.setArchived(ctx, id, agencyID, true)
}
func (s *Store) RestoreSiteOperator(ctx context.Context, id, agencyID uuid.UUID) (_ *domain.Operator, err error) {
	return s.setArchived(ctx, id, agencyID, false)
}
func (s *Store) setArchived(ctx context.Context, id, agencyID uuid.UUID, archived bool) (*domain.Operator, error) {
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if archived {
		updates["archived_at_utc"] = time.Now().UTC()
	} else {
		updates["archived_at_utc"] = nil
	}
	result := dbFromContext(ctx, s.orm).WithContext(ctx).Table("users").Where("id = ? AND agency_id = ?", id, agencyID).Updates(updates)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, domain.ErrNotFound
	}
	return s.GetSiteOperator(ctx, id, agencyID, true)
}

func (s *Store) siteOperatorQuery(ctx context.Context) *gorm.DB {
	return dbFromContext(ctx, s.orm).WithContext(ctx).Table("users AS u").Select("u.id, u.name, u.role, u.agency_id, u.created_at_utc, u.archived_at_utc, COALESCE(res.is_available, false) AS is_available").Joins("LEFT JOIN resources AS res ON res.manned_by_user_id = u.id AND res.archived_at_utc IS NULL")
}
func rowToOperator(row operatorRow) *domain.Operator {
	return &domain.Operator{ID: row.ID, Name: row.Name, Role: row.Role, AgencyID: row.AgencyID, IsAvailable: row.IsAvailable, CreatedAtUTC: row.CreatedAtUTC, ArchivedAtUTC: row.ArchivedAtUTC}
}
