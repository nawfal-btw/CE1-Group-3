package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type User struct {
	ID         uuid.UUID
	Name, Role string
	AgencyID   uuid.UUID
	AgencyName string
}

type DispatcherDirectoryEntry struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	AgencyID   uuid.UUID `json:"agencyId"`
	AgencyName string    `json:"agencyName"`
}

type userRow struct {
	ID         uuid.UUID `gorm:"column:id"`
	Name       string    `gorm:"column:name"`
	Role       string    `gorm:"column:role"`
	AgencyID   uuid.UUID `gorm:"column:agency_id"`
	AgencyName string    `gorm:"column:agency_name"`
}

func (s *Repo) GetUser(ctx context.Context, id uuid.UUID) (_ *User, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_user")
	defer span.End()

	var row userRow
	err = s.orm.WithContext(ctx).Table("users").
		Select("id, name, role, agency_id, agency_name").
		Take(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	return &User{ID: row.ID, Name: row.Name, Role: row.Role, AgencyID: row.AgencyID, AgencyName: row.AgencyName}, nil
}

func (s *Repo) GetDispatcherDirectoryEntry(ctx context.Context, id uuid.UUID) (_ *DispatcherDirectoryEntry, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_dispatcher_directory_entry")
	defer span.End()
	var entry DispatcherDirectoryEntry
	err = s.orm.WithContext(ctx).Table("users").
		Select("id, name, agency_id, agency_name").
		Where("id = ? AND role = ? AND archived_at_utc IS NULL", id, "dispatcher").
		Take(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &entry, nil
}
