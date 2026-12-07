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

type CreateResourceCommand struct {
	DisplayName       string
	CanonicalType     string
	OperationalStatus string
	Attributes        json.RawMessage
}

type PatchResourceCommand struct {
	ID                uuid.UUID
	DisplayName       Option[string]
	CanonicalType     Option[string]
	OperationalStatus Option[string]
	Attributes        Option[json.RawMessage]
}

type SetResourceAvailabilityCommand struct {
	ID                uuid.UUID
	OperationalStatus string
}

type ArchiveResourceCommand struct {
	ID uuid.UUID
}

type RestoreResourceCommand struct {
	ID uuid.UUID
}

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
	CreateResource(context.Context, *domain.CreateResourceDom) (*domain.Resource, error)
	GetResource(context.Context, domain.ResourceID) (*domain.Resource, error)
	PatchResource(context.Context, *domain.PatchResourceDom) (*domain.Resource, error)
	SetResourceOperationalStatus(context.Context, domain.ResourceID, domain.ResourceOperationalStatus) (*domain.Resource, error)
	ArchiveResource(context.Context, domain.ResourceID) (*domain.Resource, error)
	RestoreResource(context.Context, domain.ResourceID) (*domain.Resource, error)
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

func toCreateResourceDom(agencyID uuid.UUID, command CreateResourceCommand) domain.CreateResourceDom {
	return domain.CreateResourceDom{
		ID:                domain.ResourceID(uuid.New()),
		AgencyID:          agencyID,
		DisplayName:       command.DisplayName,
		CanonicalType:     command.CanonicalType,
		OperationalStatus: domain.ResourceOperationalStatus(command.OperationalStatus),
		Attributes:        command.Attributes,
	}
}

func toPatchResourceDom(command PatchResourceCommand) domain.PatchResourceDom {
	return domain.PatchResourceDom{
		ID:                domain.ResourceID(command.ID),
		DisplayName:       toDomainOption(command.DisplayName, func(value string) string { return value }),
		CanonicalType:     toDomainOption(command.CanonicalType, func(value string) string { return value }),
		OperationalStatus: toDomainOption(command.OperationalStatus, func(value string) domain.ResourceOperationalStatus { return domain.ResourceOperationalStatus(value) }),
		Attributes:        toDomainOption(command.Attributes, func(value json.RawMessage) json.RawMessage { return value }),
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
