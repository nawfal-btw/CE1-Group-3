// This file translates agency HTTP requests and responses. It coordinates protocol handling
// while agency validation and persistence remain in the application and repository layers.
package http

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type AgencyHandler struct {
	agencyService *application.AgencyService
	logger        *slog.Logger
	tracer        trace.Tracer
}

type listAgenciesRequest struct {
	paginationRequest
	CoalitionID *uuid.UUID `json:"coalitionId"`
	Branch      *string    `json:"branch"`
}

type listAgencyResourcesRequest struct {
	paginationRequest
}

// patchAgencyProfileRequest exposes the mutable agency profile fields. Agency type and
// coalition membership are not mutable through the MVP API.
type patchAgencyProfileRequest struct {
	Name        Option[string] `json:"name"`
	Description Option[string] `json:"description"`
}

func NewAgencyHandler(
	agencyService *application.AgencyService,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AgencyHandler {
	return &AgencyHandler{
		agencyService: agencyService,
		logger:        logger.With("layer", "transport"),
		tracer:        tracer,
	}
}

func (h AgencyHandler) listVisibleAgencies(w http.ResponseWriter, r *http.Request) {
}

func (h AgencyHandler) getOperationalAgency(w http.ResponseWriter, r *http.Request) {
}

func (h AgencyHandler) listAgencyResources(w http.ResponseWriter, r *http.Request) {
}
