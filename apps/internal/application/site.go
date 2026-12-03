package application

import (
	"log/slog"

	repository "github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"go.opentelemetry.io/otel/trace"
)

// SiteService coordinates site-administration use cases and persistence.
type SiteService struct {
	siteRepository *repository.SiteRepository
	logger         *slog.Logger
	tracer         trace.Tracer
}

// NewSiteService constructs a site-administration service.
func NewSiteService(
	siteRepository *repository.SiteRepository,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SiteService {
	return &SiteService{
		siteRepository: siteRepository,
		logger:         logger.With("layer", "application"),
		tracer:         tracer,
	}
}
