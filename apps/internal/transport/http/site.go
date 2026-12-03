package http

import (
	"log/slog"
	"net/http"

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

func (h SiteAdminHandler) getAgencyProfile(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) patchAgencyProfile(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) listResources(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) createResource(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) getResource(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) patchResource(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) setResourceAvailability(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) archiveResource(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) restoreResource(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) listOperators(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) createOperator(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) getOperator(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) patchOperator(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) setOperatorAvailability(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) archiveOperator(w http.ResponseWriter, r *http.Request) {}

func (h SiteAdminHandler) restoreOperator(w http.ResponseWriter, r *http.Request) {}
