package postgres

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

// UserRepository reads the users table. Roles are not stored there (they come from the
// identity provider), so this repository only provides who the person is and their agency.
type UserRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

// NewUserRepository receives the single GORM connection opened in main.go (setupDB).
func NewUserRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *UserRepository {
	return &UserRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}

// GetUser loads one active (not archived) user with their agency's name.
// found is false when there is no such user.
func (r *UserRepository) GetUser(ctx context.Context, id uuid.UUID) (user *domain.User, found bool, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetUser")
	defer func() { observability.EndSpan(span, err) }()

	var row userRow
	err = r.orm.WithContext(ctx).
		Table("users").
		Select("users.id, users.agency_id, agencies.name AS agency_name, users.name").
		Joins("JOIN agencies ON agencies.id = users.agency_id").
		Where("users.id = ? AND users.archived_at_utc IS NULL", id).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		observability.AddPersistentAttributes(ctx, r.logger, "repository").ErrorContext(ctx, "user lookup failed", "user_id", id, "error", err)
		return nil, false, err
	}
	return &domain.User{ID: row.ID, AgencyID: row.AgencyID, AgencyName: row.AgencyName, Name: row.Name}, true, nil
}

// userRow is the result of the query in GetUser (users joined with agencies).
type userRow struct {
	ID         uuid.UUID `gorm:"column:id"`
	AgencyID   uuid.UUID `gorm:"column:agency_id"`
	AgencyName string    `gorm:"column:agency_name"`
	Name       string    `gorm:"column:name"`
}
