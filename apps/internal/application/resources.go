// This file implements resource management use cases. It coordinates resource domain rules and
// persistence while keeping transport and SQL details at the application's outer boundaries.
package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type ListResourcesCommand struct {
	AgencyID     *uuid.UUID
	Types        []string
	Availability *string
	IncidentID   *uuid.UUID
}

type ListResourcesResult struct {
	Resources []*domain.Resource
}

type ResourceService struct {
	repository     ResourceRepository
	userRepository UserRepository
	logger         *slog.Logger
	tracer         trace.Tracer
}

type ResourceRepository interface {
	GetResource(context.Context, domain.ResourceID, domain.ResourceVisibilityScope) (*domain.Resource, error)
	ListResources(context.Context, domain.ListResourcesDom) ([]*domain.Resource, error)
	SetResourceManning(context.Context, domain.ResourceID, uuid.UUID) (*domain.Resource, error)
	ClearResourceManning(context.Context, domain.ResourceID, uuid.UUID) (*domain.Resource, error)
}

func (s ResourceService) ManResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *domain.Resource, err error) {
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionManResource); err != nil {
		return nil, err
	}
	resource, err := s.repository.GetResource(ctx, domain.ResourceID(id), domain.ResourceVisibilityScope{AgencyID: user.AgencyID})
	if err != nil {
		return nil, err
	}
	if resource.AgencyID != user.AgencyID {
		return nil, support.ErrUnauthorized
	}
	resource, err = s.repository.SetResourceManning(ctx, domain.ResourceID(id), user.ID)
	if err != nil {
		return nil, err
	}
	return resource, nil
}

func (s ResourceService) UnmanResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *domain.Resource, err error) {
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionManResource); err != nil {
		return nil, err
	}
	resource, err := s.repository.ClearResourceManning(ctx, domain.ResourceID(id), user.ID)
	if err != nil {
		return nil, err
	}
	return resource, nil
}

func NewResourceService(repository ResourceRepository, userRepository UserRepository, logger *slog.Logger, tracer trace.Tracer) *ResourceService {
	return &ResourceService{repository: repository, userRepository: userRepository, logger: logger.With("layer", "application"), tracer: tracer}
}

func (s ResourceService) GetOperationalResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *domain.Resource, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetOperationalResource")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadResources); err != nil {
		return nil, err
	}
	resource, err := s.repository.GetResource(ctx, domain.ResourceID(id), resourceVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	return resource, nil
}

func (s ResourceService) ListVisibleResources(ctx context.Context, identity support.Identity, input ListResourcesCommand) (_ *ListResourcesResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.ListVisibleResources")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadResources); err != nil {
		return nil, err
	}
	filter, err := toListResourcesDom(user, input)
	if err != nil {
		return nil, err
	}
	resources, err := s.repository.ListResources(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &ListResourcesResult{Resources: resources}, nil
}

func toListResourcesDom(user *domain.User, input ListResourcesCommand) (domain.ListResourcesDom, error) {
	filter := domain.ListResourcesDom{Scope: resourceVisibilityScope(user), AgencyID: input.AgencyID, Types: input.Types, IncidentID: input.IncidentID}
	if input.Availability != nil {
		switch *input.Availability {
		case "available":
			available := true
			filter.Available = &available
		case "unavailable":
			available := false
			filter.Available = &available
		default:
			return domain.ListResourcesDom{}, fmt.Errorf("%w: invalid availability %q", ErrInvalidEntry, *input.Availability)
		}
	}
	return filter, nil
}

func resourceVisibilityScope(user *domain.User) domain.ResourceVisibilityScope {
	return domain.ResourceVisibilityScope{AgencyID: user.AgencyID, IncludeCoalitions: true}
}
