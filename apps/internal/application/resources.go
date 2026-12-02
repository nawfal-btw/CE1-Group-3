// This file implements resource management use cases. It coordinates resource domain rules and
// persistence while keeping transport and SQL details at the application's outer boundaries.
package application

import (
	"log/slog"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"go.opentelemetry.io/otel/trace"
)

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
