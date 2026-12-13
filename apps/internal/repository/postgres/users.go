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
	ID            uuid.UUID  `gorm:"column:id"`
	Name          string     `gorm:"column:name"`
	Role          string     `gorm:"column:role"`
	AgencyID      uuid.UUID  `gorm:"column:agency_id"`
	AgencyName    string     `gorm:"column:agency_name"`
	ArchivedAtUTC *time.Time `gorm:"column:archived_at_utc"`
}

type coalitionRow struct {
	ID   uuid.UUID `gorm:"column:id"`
	Name string    `gorm:"column:name"`
}

func NewUserRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *UserRepository {
	return &UserRepository{orm: orm, logger: logger.With("layer", "repository"), tracer: tracer}
}

func (r *UserRepository) GetIdentity(ctx context.Context, id uuid.UUID) (support.Identity, error) {
	var identity support.Identity
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Table("users").
		Select("id AS subject_id, role, agency_id").
		Where("id = ? AND archived_at_utc IS NULL", id).Take(&identity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return support.Identity{}, domain.ErrNotFound
	}
	if err != nil {
		return support.Identity{}, err
	}
	return identity, nil
}

func (r *UserRepository) GetUser(ctx context.Context, id uuid.UUID) (_ *domain.User, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetUser")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	var row userRow
	err = dbFromContext(ctx, r.orm).WithContext(ctx).Table("users AS u").
		Select("u.id, u.name, u.role, u.archived_at_utc, a.id AS agency_id, a.name AS agency_name").
		Joins("JOIN agencies AS a ON a.id = u.agency_id").
		Take(&row, "u.id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	var coalitions []coalitionRow
	if err = dbFromContext(ctx, r.orm).WithContext(ctx).Table("coalitions AS c").
		Select("c.id, c.name").
		Joins("JOIN agencies AS a ON c.id = ANY(a.coalition_ids)").
		Where("a.id = ?", row.AgencyID).
		Order("c.name ASC, c.id ASC").
		Find(&coalitions).Error; err != nil {
		return nil, err
	}
	user := &domain.User{ID: row.ID, Name: row.Name, Role: row.Role, AgencyID: row.AgencyID, AgencyName: row.AgencyName, ArchivedAtUTC: row.ArchivedAtUTC}
	for _, coalition := range coalitions {
		user.Coalitions = append(user.Coalitions, domain.Coalition{ID: coalition.ID, Name: coalition.Name})
	}
	return user, nil
}

func (r *UserRepository) AgenciesShareCoalition(ctx context.Context, firstAgencyID, secondAgencyID uuid.UUID) (_ bool, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.AgenciesShareCoalition")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	var count int64
	err = r.orm.WithContext(ctx).Table("agencies AS first_agency").
		Joins("JOIN agencies AS second_agency ON first_agency.coalition_ids && second_agency.coalition_ids").
		Where("first_agency.id = ? AND second_agency.id = ?", firstAgencyID, secondAgencyID).
		Count(&count).Error
	return count > 0, err
}
