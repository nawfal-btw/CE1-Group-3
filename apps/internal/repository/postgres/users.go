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

type UserRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type userRow struct {
	ID         uuid.UUID `gorm:"column:id"`
	Name       string    `gorm:"column:name"`
	Role       string    `gorm:"column:role"`
	AgencyID   uuid.UUID `gorm:"column:agency_id"`
	AgencyName string    `gorm:"column:agency_name"`
}

func NewUserRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *UserRepository {
	return &UserRepository{orm: orm, logger: logger.With("layer", "repository", "component", "postgres"), tracer: tracer}
}

func (r *UserRepository) GetUser(ctx context.Context, id uuid.UUID) (_ *domain.User, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.get_user")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	var row userRow
	err = r.orm.WithContext(ctx).Table("users AS u").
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

func (r *UserRepository) GetDispatcherDirectoryEntry(ctx context.Context, id uuid.UUID, _ domain.DispatcherDirectoryPolicy) (_ *domain.DispatcherDirectoryEntry, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.get_dispatcher_directory_entry")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	var entry domain.DispatcherDirectoryEntry
	err = r.orm.WithContext(ctx).Table("users AS u").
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
