// This file provides the authenticated person's profile: who they are and which agency they work for.
package application

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

var ErrUserNotFound = domain.ErrUserNotFound

type User struct {
	ID         uuid.UUID
	AgencyID   uuid.UUID
	AgencyName string
	Name       string
}

// UserRepository is what UserService needs from storage (implemented in repository/postgres).
type UserRepository interface {
	GetUser(ctx context.Context, id uuid.UUID) (*domain.User, bool, error)
}

type UserService struct {
	userRepository UserRepository
	logger         *slog.Logger
	tracer         trace.Tracer
}

func NewUserService(userRepository UserRepository, logger *slog.Logger, tracer trace.Tracer) *UserService {
	return &UserService{
		userRepository: userRepository,
		logger:         logger.With("layer", "application"),
		tracer:         tracer,
	}
}

// GetUser returns an active user, or ErrUserNotFound. The authentication middleware uses it to
// find the agency of every authenticated person; GET /api/v1/me uses it to return the profile.
func (s UserService) GetUser(ctx context.Context, id uuid.UUID) (result *User, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetUser")
	defer func() { observability.EndSpan(span, err) }()

	user, found, err := s.userRepository.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrUserNotFound
	}
	return &User{ID: user.ID, AgencyID: user.AgencyID, AgencyName: user.AgencyName, Name: user.Name}, nil
}
