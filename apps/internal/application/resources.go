// This file implements resource management use cases. It coordinates resource domain rules and
// persistence while keeping transport and SQL details at the application's outer boundaries.
package application

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type ResourceCatalogueResult struct {
	Resources []*domain.ResourceCatalogueEntry
}

type ResourceService struct {
	store  *postgres.Store
	logger *slog.Logger
	tracer trace.Tracer
}

func (s ResourceService) ManResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *domain.Resource, err error) {
	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionManResource); err != nil {
		return nil, err
	}
	resource, err := s.store.GetResource(ctx, domain.ResourceID(id), domain.ResourceVisibilityScope{AgencyID: user.AgencyID})
	if err != nil {
		return nil, err
	}
	if resource.AgencyID != user.AgencyID {
		return nil, support.ErrUnauthorized
	}
	resource, err = s.store.SetResourceManning(ctx, domain.ResourceID(id), user.ID)
	if err != nil {
		return nil, err
	}
	return resource, nil
}

func (s ResourceService) UnmanResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *domain.Resource, err error) {
	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionManResource); err != nil {
		return nil, err
	}
	resource, err := s.store.GetResource(ctx, domain.ResourceID(id), domain.ResourceVisibilityScope{AgencyID: user.AgencyID})
	if err != nil {
		return nil, err
	}
	if resource.AgencyID != user.AgencyID {
		return nil, support.ErrUnauthorized
	}
	resource, err = s.store.ClearResourceManning(ctx, domain.ResourceID(id), user.ID)
	if err != nil {
		return nil, err
	}
	return resource, nil
}

func NewResourceService(store *postgres.Store, logger *slog.Logger, tracer trace.Tracer) *ResourceService {
	return &ResourceService{store: store, logger: logger.With("layer", "application", "component", "application"), tracer: tracer}
}

func (s ResourceService) GetResourceCatalogue(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *domain.ResourceCatalogueEntry, err error) {
	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadResourceCatalogue); err != nil {
		return nil, support.ErrUnauthorized
	}
	return s.store.GetResourceCatalogue(ctx, domain.ResourceID(id), domain.ResourceCataloguePolicy{})
}

func (s ResourceService) ListResourceCatalogue(ctx context.Context, identity support.Identity) (_ *ResourceCatalogueResult, err error) {
	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadResourceCatalogue); err != nil {
		return nil, support.ErrUnauthorized
	}
	resources, err := s.store.ListResourceCatalogue(ctx, domain.ResourceCataloguePolicy{})
	if err != nil {
		return nil, err
	}
	return &ResourceCatalogueResult{Resources: resources}, nil
}

func resourceVisibilityScope(user *domain.User) domain.ResourceVisibilityScope {
	return domain.ResourceVisibilityScope{AgencyID: user.AgencyID}
}
