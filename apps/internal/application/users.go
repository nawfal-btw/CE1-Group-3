package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type UserService struct {
	store  *postgres.Store
	logger *slog.Logger
	tracer trace.Tracer
}

func NewUserService(store *postgres.Store, logger *slog.Logger, tracer trace.Tracer) *UserService {
	return &UserService{store: store, logger: logger.With("layer", "application", "component", "application"), tracer: tracer}
}

func (s UserService) GetUser(ctx context.Context, identity support.Identity) (_ *domain.User, err error) {
	ctx, span := s.tracer.Start(ctx, "application.get_user")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	if identity.SubjectID == uuid.Nil {
		return nil, support.ErrUnauthorized
	}
	user, err := s.store.GetUser(ctx, identity.SubjectID)
	if err != nil {
		support.Logger(ctx, s.logger).WarnContext(ctx, "current user lookup failed", "user_id", identity.SubjectID, "error", err)
		return nil, err
	}
	return user, nil
}

func loadUser(ctx context.Context, store *postgres.Store, identity support.Identity) (*domain.User, error) {
	return store.GetUser(ctx, identity.SubjectID)
}
