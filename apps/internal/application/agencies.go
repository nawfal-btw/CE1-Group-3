// This file implements agency management use cases. It coordinates agency domain rules
// and persistence while keeping transport and repository concerns outside the application layer.
package application

import (
	"log/slog"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"go.opentelemetry.io/otel/trace"
)

type AgencyService struct {
	agencyRepository *postgres.AgencyRepository
	logger           *slog.Logger
	tracer           trace.Tracer
}

func NewAgencyService(
	agencyRepository *postgres.AgencyRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AgencyService {
	return &AgencyService{
		agencyRepository: agencyRepository,
		logger:           logger.With("layer", "application"),
		tracer:           tracer,
	}
}
