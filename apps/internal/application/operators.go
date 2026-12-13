package application

import (
	"context"
	"log/slog"

	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type DispatcherDirectoryResult struct {
	Dispatchers []*domain.DispatcherDirectoryEntry
}

type OperatorService struct {
	store  *postgres.Store
	logger *slog.Logger
	tracer trace.Tracer
}

func NewOperatorService(store *postgres.Store, logger *slog.Logger, tracer trace.Tracer) *OperatorService {
	return &OperatorService{store: store, logger: logger.With("layer", "application", "component", "application"), tracer: tracer}
}

// ListDispatcherDirectory is global by design, but is available only to call
// takers so they can choose any dispatcher as an incident owner.
func (s OperatorService) ListDispatcherDirectory(ctx context.Context, identity support.Identity) (*DispatcherDirectoryResult, error) {
	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadDispatcherDirectory); err != nil {
		return nil, support.ErrUnauthorized
	}
	dispatchers, err := s.store.ListDispatcherDirectory(ctx, domain.DispatcherDirectoryPolicy{})
	if err != nil {
		return nil, err
	}
	return &DispatcherDirectoryResult{Dispatchers: dispatchers}, nil
}
