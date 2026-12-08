// This file implements resource management use cases. It coordinates resource domain rules and
// persistence while keeping transport and SQL details at the application's outer boundaries.
package application

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"go.opentelemetry.io/otel/trace"
)

type ResourceResult struct {
	ID                uuid.UUID
	AgencyID          uuid.UUID
	DisplayName       string
	CanonicalType     string
	Availability      string
	OperationalStatus string
	Attributes        json.RawMessage
	ArchivedAt        *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type ResourceLocationResult struct {
	Latitude   float64
	Longitude  float64
	RecordedAt time.Time
}

// ResourceRepository is owned by the application layer. Its PostgreSQL
// implementation translates these domain DTOs to rows and queries.
type ResourceRepository interface {
	GetResource(context.Context, domain.ResourceID) (*domain.Resource, error)
	GetResourceLocation(context.Context, domain.ResourceID) (*domain.ResourceLocation, error)
}

type ResourceService struct {
	resourceRepository ResourceRepository
	logger             *slog.Logger
	tracer             trace.Tracer
}

func NewResourceService(
	resourceRepository ResourceRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *ResourceService {
	return &ResourceService{
		resourceRepository: resourceRepository,
		logger:             logger.With("layer", "application"),
		tracer:             tracer,
	}
}

func fromDomainResource(resource *domain.Resource) ResourceResult {
	return ResourceResult{
		ID:                uuid.UUID(resource.ID),
		AgencyID:          resource.AgencyID,
		DisplayName:       resource.DisplayName,
		CanonicalType:     resource.CanonicalType,
		Availability:      string(resource.Availability),
		OperationalStatus: string(resource.OperationalStatus),
		Attributes:        resource.Attributes,
		ArchivedAt:        resource.ArchivedAt,
		CreatedAt:         resource.CreatedAt,
		UpdatedAt:         resource.UpdatedAt,
	}
}

func fromDomainResourceLocation(location *domain.ResourceLocation) *ResourceLocationResult {
	if location == nil {
		return nil
	}
	return &ResourceLocationResult{
		Latitude:   location.Latitude,
		Longitude:  location.Longitude,
		RecordedAt: location.RecordedAt,
	}
}
