// This file implements resource management use cases. It coordinates resource domain rules and
// persistence while keeping transport and SQL details at the application's outer boundaries.
package application

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"go.opentelemetry.io/otel/trace"
)

type Resource struct {
	ID        uuid.UUID
	AgencyID  uuid.UUID
	Name      string
	Available bool
}

type ResourceService struct {
	resourceRepository *postgres.ResourceRepository
	logger             *slog.Logger
	tracer             trace.Tracer
}

func NewResourceService(
	resourceRepository *postgres.ResourceRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *ResourceService {
	return &ResourceService{
		resourceRepository: resourceRepository,
		logger:             logger.With("layer", "application"),
		tracer:             tracer,
	}
}

func (s *ResourceService) ListVisibleResources(
	ctx context.Context,
	identity Identity,
) (result domain.ListVisibleResourcesResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.ListVisibleResources")
	defer func() { observability.EndSpan(span, err) }()
	logger := observability.AddPersistentAttributes(ctx, s.logger, "application")
	// επιτρέπεται μόνο αν ξέρουμε το agency του που ρωτάει
	if identity.AgencyID == uuid.Nil {
		logger.WarnContext(ctx, "list visible resources denied: missing agency")
		return domain.ListVisibleResourcesResult{}, ErrUnauthorized
	}
	// τι θα δει = φίλτρο στο repository με το δικό του agency
	result, err = s.resourceRepository.ListVisibleByAgency(
		ctx,
		domain.AgencyID(identity.AgencyID),
	)
	if err != nil {
		logger.ErrorContext(ctx, "list visible resources failed",
			"agency_id", identity.AgencyID, "error", err)
		return domain.ListVisibleResourcesResult{}, err
	}

	logger.InfoContext(ctx, "list visible resources ok",
		"agency_id", identity.AgencyID,
		"vehicles", len(result.Vehicles),
		"responders", len(result.Responders),
	)

	return result, nil
}
