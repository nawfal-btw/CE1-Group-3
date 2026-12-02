package http

import (
	"log/slog"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type SiteAdminHandler struct {
	siteService *application.SiteService
	logger      *slog.Logger
	tracer      trace.Tracer
}

func NewSiteAdminHandler(
	siteService *application.SiteService,
	logger *slog.Logger,
	tracer trace.Tracer,
) *SiteAdminHandler {
	return &SiteAdminHandler{
		siteService: siteService,
		logger:      logger.With("layer", "transport", "scope", "site-admin"),
		tracer:      tracer,
	}
}
