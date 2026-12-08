package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type SiteAdminHandler struct {
	siteService *application.SiteService
	logger      *slog.Logger
	tracer      trace.Tracer
}

// createResourceRequest mirrors the resources table. Assignment availability is derived
// from assignments, so only administrative operational status is accepted from clients.
type createResourceRequest struct {
	Name       string          `json:"displayName"`
	Type       string          `json:"canonicalType"`
	Status     string          `json:"operationalStatus"`
	Attributes json.RawMessage `json:"attributes"`
}

type patchResourceRequest struct {
	Name       Option[string]          `json:"displayName"`
	Type       Option[string]          `json:"canonicalType"`
	Status     Option[string]          `json:"operationalStatus"`
	Attributes Option[json.RawMessage] `json:"attributes"`
}

type setResourceOperationalStatusRequest struct {
	OperationalStatus string `json:"operationalStatus"`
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

func toCreateResourceCommand(request createResourceRequest) application.CreateResourceCommand {
	return application.CreateResourceCommand{
		DisplayName:       request.Name,
		CanonicalType:     request.Type,
		OperationalStatus: request.Status,
		Attributes:        request.Attributes,
	}
}

func toPatchResourceCommand(id uuid.UUID, request patchResourceRequest) application.PatchResourceCommand {
	return application.PatchResourceCommand{
		ID:                id,
		DisplayName:       toAppOpt(request.Name),
		CanonicalType:     toAppOpt(request.Type),
		OperationalStatus: toAppOpt(request.Status),
		Attributes:        toAppOpt(request.Attributes),
	}
}

func toSetResourceOperationalStatusCommand(id uuid.UUID, request setResourceOperationalStatusRequest) application.SetResourceOperationalStatusCommand {
	return application.SetResourceOperationalStatusCommand{
		ID:                id,
		OperationalStatus: request.OperationalStatus,
	}
}
