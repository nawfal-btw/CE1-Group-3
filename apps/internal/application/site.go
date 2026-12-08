package application

import (
	"context"
	"encoding/json"
	"log/slog"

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

type SetResourceOperationalStatusCommand struct {
	ID                uuid.UUID
	OperationalStatus string
}

type ArchiveResourceCommand struct {
	ID uuid.UUID
}

type RestoreResourceCommand struct {
	ID uuid.UUID
}

type SiteRepository interface {
	CreateResource(context.Context, *domain.CreateResourceDom) (*domain.Resource, error)
	PatchResource(context.Context, *domain.PatchResourceDom) (*domain.Resource, error)
	SetResourceOperationalStatus(context.Context, domain.ResourceID, domain.ResourceOperationalStatus) (*domain.Resource, error)
	ArchiveResource(context.Context, domain.ResourceID) (*domain.Resource, error)
	RestoreResource(context.Context, domain.ResourceID) (*domain.Resource, error)
}

// SiteService coordinates site-administration use cases and persistence.
type SiteService struct {
	siteRepository SiteRepository
	logger         *slog.Logger
	tracer         trace.Tracer
}

// NewSiteService constructs a site-administration service.
func NewSiteService(
	siteRepository SiteRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SiteService {
	return &SiteService{
		siteRepository: siteRepository,
		logger:         logger.With("layer", "application"),
		tracer:         tracer,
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
