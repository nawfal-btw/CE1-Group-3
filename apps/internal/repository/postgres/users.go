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

type userRow struct {
	ID         uuid.UUID `gorm:"column:id"`
	Name       string    `gorm:"column:name"`
	Role       string    `gorm:"column:role"`
	AgencyID   uuid.UUID `gorm:"column:agency_id"`
	AgencyName string    `gorm:"column:agency_name"`
}

func (s *Store) GetUser(ctx context.Context, id uuid.UUID) (_ *domain.User, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_user")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	var row userRow
	err = s.orm.WithContext(ctx).Table("users AS u").
		Select("u.id, u.name, u.role, a.id AS agency_id, a.name AS agency_name").
		Joins("JOIN agencies AS a ON a.id = u.agency_id").
		Take(&row, "u.id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return &domain.User{ID: row.ID, Name: row.Name, Role: row.Role, AgencyID: row.AgencyID, AgencyName: row.AgencyName}, nil
}

func (s *Store) GetDispatcherDirectoryEntry(ctx context.Context, id uuid.UUID) (_ *domain.DispatcherDirectoryEntry, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_dispatcher_directory_entry")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	var entry domain.DispatcherDirectoryEntry
	err = s.orm.WithContext(ctx).Table("users AS u").
		Select("u.id, u.name, u.agency_id, a.name AS agency_name").
		Joins("JOIN agencies AS a ON a.id = u.agency_id").
		Where("u.id = ? AND u.role = ? AND u.archived_at_utc IS NULL", id, "dispatcher").
		Take(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &entry, nil
}
