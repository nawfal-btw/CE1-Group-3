package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type UserResult struct {
	UserID           uuid.UUID
	UserName         string
	Role             string
	AgencyID         uuid.UUID
	AgencyName       string
	AgencyCoalitions []CoalitionResult
}

type CoalitionResult struct {
	CoalitionID   uuid.UUID
	CoalitionName string
}

type UserRepository interface {
	GetIdentity(context.Context, uuid.UUID) (support.Identity, error)
	GetUser(context.Context, uuid.UUID) (*domain.User, error)
	AgenciesShareCoalition(context.Context, uuid.UUID, uuid.UUID) (bool, error)
}

type UserService struct {
	repository UserRepository
	logger     *slog.Logger
	tracer     trace.Tracer
}

func NewUserService(repository UserRepository, logger *slog.Logger, tracer trace.Tracer) *UserService {
	return &UserService{repository: repository, logger: logger.With("layer", "application"), tracer: tracer}
}

func (s UserService) ResolveIdentity(ctx context.Context, identity support.Identity) (support.Identity, error) {
	if identity.SubjectID == uuid.Nil {
		return support.Identity{}, support.ErrUnauthorized
	}
	caller, err := s.repository.GetIdentity(ctx, identity.SubjectID)
	if errors.Is(err, domain.ErrNotFound) {
		return support.Identity{}, support.ErrUnauthorized
	}
	if err != nil {
		return support.Identity{}, err
	}
	caller.Browser = identity.Browser
	return caller, nil
}

func (s UserService) GetUser(ctx context.Context, identity support.Identity) (_ *UserResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetUser")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	if identity.SubjectID == uuid.Nil {
		return nil, support.ErrUnauthorized
	}
	user, err := loadUser(ctx, s.repository, identity)
	if err != nil {
		s.logger.WarnContext(ctx, "current user lookup failed", "user_id", identity.SubjectID, "error", err)
		return nil, err
	}
	return userResult(user), nil
}

func loadUser(ctx context.Context, repository UserRepository, identity support.Identity) (*domain.User, error) {
	if identity.SubjectID == uuid.Nil {
		return nil, support.ErrUnauthorized
	}
	user, err := repository.GetUser(ctx, identity.SubjectID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, support.ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	// This helper resolves the caller. Target/historical user reads use GetUser
	// directly so that archival does not erase existing business references.
	if user.ArchivedAtUTC != nil {
		return nil, support.ErrUnauthorized
	}
	return user, nil
}

func userResult(user *domain.User) *UserResult {
	result := &UserResult{
		UserID:     user.ID,
		UserName:   user.Name,
		Role:       user.Role,
		AgencyID:   user.AgencyID,
		AgencyName: user.AgencyName,
	}
	for _, coalition := range user.Coalitions {
		result.AgencyCoalitions = append(result.AgencyCoalitions, CoalitionResult{CoalitionID: coalition.ID, CoalitionName: coalition.Name})
	}
	return result
}
