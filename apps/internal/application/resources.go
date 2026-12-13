// This file implements resource management use cases. It coordinates resource domain rules and
// persistence while keeping transport and SQL details at the application's outer boundaries.
package application

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type ResourceResult struct {
	ID                uuid.UUID
	AgencyID          uuid.UUID
	DisplayName       string
	CanonicalType     string
	Availability      string
	OperationalStatus string
	MannedByUserID    *uuid.UUID
	Attributes        json.RawMessage
	CreatedAtUTC      time.Time
	UpdatedAtUTC      time.Time
	Location          *ResourceLocationResult // nil when the resource has not reported a position
}

type ResourceLocationResult struct {
	Latitude      float64
	Longitude     float64
	RecordedAtUTC time.Time
}

type ListResourcesCommand struct {
	AgencyID     *uuid.UUID
	Types        []string
	Availability *string
	IncidentID   *uuid.UUID
	Limit        int
	Cursor       *string
}

type ListResourcesResult struct {
	Resources  []ResourceResult
	NextCursor *string
}

type ResourceService struct {
	repository     ResourceRepository
	userRepository UserRepository
	logger         *slog.Logger
	tracer         trace.Tracer
}

type ResourceRepository interface {
	GetResource(context.Context, domain.ResourceID, domain.ResourceVisibilityScope) (*domain.Resource, error)
	ListResources(context.Context, domain.ListResourcesDom) ([]*domain.Resource, *domain.ResourceCursor, error)
	SetResourceManning(context.Context, domain.ResourceID, uuid.UUID) (*domain.Resource, error)
	ClearResourceManning(context.Context, domain.ResourceID, uuid.UUID) (*domain.Resource, error)
}

func (s ResourceService) ManResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *ResourceResult, err error) {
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
	return fromDomainResource(resource), nil
}

func (s ResourceService) UnmanResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *ResourceResult, err error) {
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
	return fromDomainResource(resource), nil
}

func NewResourceService(repository ResourceRepository, userRepository UserRepository, logger *slog.Logger, tracer trace.Tracer) *ResourceService {
	return &ResourceService{repository: repository, userRepository: userRepository, logger: logger.With("layer", "application"), tracer: tracer}
}

func (s ResourceService) GetOperationalResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *ResourceResult, err error) {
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
	return fromDomainResource(resource), nil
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
	resources, nextCursor, err := s.repository.ListResources(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListResourcesResult{Resources: make([]ResourceResult, len(resources))}
	for i, resource := range resources {
		result.Resources[i] = *fromDomainResource(resource)
	}
	if nextCursor != nil {
		cursor, err := encodeResourceCursor(*nextCursor)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

func toListResourcesDom(user *domain.User, input ListResourcesCommand) (domain.ListResourcesDom, error) {
	if input.Limit < 1 || input.Limit > 100 {
		return domain.ListResourcesDom{}, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.ListResourcesDom{Scope: resourceVisibilityScope(user), AgencyID: input.AgencyID, Types: input.Types, IncidentID: input.IncidentID, Limit: input.Limit}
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
	if input.Cursor != nil {
		cursor, err := decodeResourceCursor(*input.Cursor)
		if err != nil {
			return domain.ListResourcesDom{}, err
		}
		filter.Cursor = &cursor
	}
	return filter, nil
}

func resourceVisibilityScope(user *domain.User) domain.ResourceVisibilityScope {
	return domain.ResourceVisibilityScope{AgencyID: user.AgencyID, IncludeCoalitions: true}
}

type resourceCursorPayload struct {
	CreatedAtUTC time.Time `json:"createdAtUtc"`
	ID           uuid.UUID `json:"id"`
}

func encodeResourceCursor(cursor domain.ResourceCursor) (string, error) {
	encoded, err := json.Marshal(resourceCursorPayload{CreatedAtUTC: cursor.CreatedAtUTC, ID: uuid.UUID(cursor.ID)})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeResourceCursor(value string) (domain.ResourceCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return domain.ResourceCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	var payload resourceCursorPayload
	if err = json.Unmarshal(decoded, &payload); err != nil || payload.ID == uuid.Nil || payload.CreatedAtUTC.IsZero() {
		return domain.ResourceCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	return domain.ResourceCursor{CreatedAtUTC: payload.CreatedAtUTC, ID: domain.ResourceID(payload.ID)}, nil
}

func fromDomainResource(resource *domain.Resource) *ResourceResult {
	attributes := resource.Attributes
	if len(attributes) == 0 {
		attributes = json.RawMessage("{}")
	}
	availability := "unavailable"
	if resource.IsAvailable {
		availability = "available"
	}
	operationalStatus := "nonoperational"
	if resource.IsOperational {
		operationalStatus = "operational"
	}
	result := &ResourceResult{ID: uuid.UUID(resource.ID), AgencyID: resource.AgencyID, DisplayName: resource.DisplayName, CanonicalType: resource.CanonicalType, Availability: availability, OperationalStatus: operationalStatus, MannedByUserID: resource.MannedByUserID, Attributes: attributes, CreatedAtUTC: resource.CreatedAtUTC, UpdatedAtUTC: resource.UpdatedAtUTC}
	if resource.Location != nil {
		result.Location = &ResourceLocationResult{Latitude: resource.Location.Latitude, Longitude: resource.Location.Longitude, RecordedAtUTC: resource.Location.RecordedAtUTC}
	}
	return result
}
