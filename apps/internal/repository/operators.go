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

type Operator struct {
	ID            uuid.UUID
	Name, Role    string
	AgencyID      uuid.UUID
	IsAvailable   bool
	CreatedAtUTC  time.Time
	ArchivedAtUTC *time.Time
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

func (s *Repo) ListDispatcherDirectory(ctx context.Context) (_ []*DispatcherDirectoryEntry, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.list_dispatcher_directory")
	defer span.End()
	var entries []*DispatcherDirectoryEntry
	err = dispatcherDirectoryQuery(s.orm.WithContext(ctx)).Order("u.name ASC, u.id ASC").Find(&entries).Error
	return entries, err
}

func (s *Repo) ListSiteOperators(ctx context.Context, agencyID uuid.UUID, includeArchived bool) (_ []*Operator, err error) {
	query := s.siteOperatorQuery(ctx).Where("u.agency_id = ?", agencyID)
	if !includeArchived {
		query = query.Where("u.archived_at_utc IS NULL")
	}
	var rows []operatorRow
	if err = query.Order("u.created_at_utc DESC, u.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]*Operator, len(rows))
	for i := range rows {
		result[i] = rowToOperator(rows[i])
	}
	return result, nil
}

func (s *Repo) GetSiteOperator(ctx context.Context, id, agencyID uuid.UUID) (_ *Operator, err error) {
	query := s.siteOperatorQuery(ctx).Where("u.id = ? AND u.agency_id = ?", id, agencyID)
	var row operatorRow
	if err = query.Take(&row).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToOperator(row), nil
}

func (s *Repo) CreateSiteOperator(ctx context.Context, id, agencyID uuid.UUID, name, role string) (_ *Operator, err error) {
	if id == uuid.Nil || agencyID == uuid.Nil || strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("%w: operator ID, agency ID, and name are required", ErrInvalid)
	}
	if role != "dispatcher" && role != "responder" && role != "call_taker" && role != "site_administrator" {
		return nil, fmt.Errorf("%w: unknown operator role %q", ErrInvalid, role)
	}
	err = s.WithinTransaction(ctx, func(ctx context.Context) error {
		db := dbFromContext(ctx, s.orm).WithContext(ctx)
		result := db.Exec("INSERT INTO users (id, agency_id, name, role) SELECT ?, id, ?, ? FROM agencies WHERE id = ?", id, name, role, agencyID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return recordAudit(ctx, db, auditEntry{EntityType: "operator", EntityID: id, AgencyID: &agencyID, Action: "created", Changes: map[string]any{"name": change(nil, name), "role": change(nil, role)}})
	})
	if err != nil {
		return nil, err
	}
	return s.GetSiteOperator(ctx, id, agencyID)
}

func (s *Repo) PatchSiteOperator(ctx context.Context, id, agencyID uuid.UUID, name Patch[string]) (_ *Operator, err error) {
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if name.Set {
		if name.Value == nil || strings.TrimSpace(*name.Value) == "" {
			return nil, fmt.Errorf("%w: operator name is required", ErrInvalid)
		}
		updates["name"] = *name.Value
	}
	err = s.WithinTransaction(ctx, func(ctx context.Context) error {
		before, err := s.GetSiteOperator(ctx, id, agencyID)
		if err != nil {
			return err
		}
		db := dbFromContext(ctx, s.orm).WithContext(ctx)
		if err := db.Table("users").Where("id = ? AND agency_id = ?", id, agencyID).Updates(updates).Error; err != nil {
			return err
		}
		changes := map[string]any{}
		if name.Set {
			changes["name"] = change(before.Name, *name.Value)
		}
		return recordAudit(ctx, db, auditEntry{EntityType: "operator", EntityID: id, AgencyID: &agencyID, Action: "edited", Changes: changes})
	})
	if err != nil {
		return nil, err
	}
	return s.GetSiteOperator(ctx, id, agencyID)
}

func (s *Repo) SetSiteOperatorArchived(ctx context.Context, id, agencyID uuid.UUID, archived bool) (*Operator, error) {
	updates := map[string]any{"updated_at_utc": time.Now().UTC()}
	if archived {
		updates["archived_at_utc"] = time.Now().UTC()
	} else {
		updates["archived_at_utc"] = nil
	}
	err := s.WithinTransaction(ctx, func(ctx context.Context) error {
		db := dbFromContext(ctx, s.orm).WithContext(ctx)
		result := db.Table("users").Where("id = ? AND agency_id = ?", id, agencyID).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return recordAudit(ctx, db, auditEntry{EntityType: "operator", EntityID: id, AgencyID: &agencyID, Action: archiveAction(archived), Changes: map[string]any{"archived": change(!archived, archived)}})
	})
	if err != nil {
		return nil, err
	}
	return s.GetSiteOperator(ctx, id, agencyID)
}

func (s *Repo) siteOperatorQuery(ctx context.Context) *gorm.DB {
	return dbFromContext(ctx, s.orm).WithContext(ctx).Table("users AS u").Select("u.id, u.name, u.role, u.agency_id, u.created_at_utc, u.archived_at_utc, COALESCE(res.is_available, false) AS is_available").Joins("LEFT JOIN resources AS res ON res.manned_by_user_id = u.id AND res.archived_at_utc IS NULL")
}
func rowToOperator(row operatorRow) *Operator {
	return &Operator{ID: row.ID, Name: row.Name, Role: row.Role, AgencyID: row.AgencyID, IsAvailable: row.IsAvailable, CreatedAtUTC: row.CreatedAtUTC, ArchivedAtUTC: row.ArchivedAtUTC}
}
