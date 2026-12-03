// This file translates agency HTTP requests and responses. It coordinates protocol handling
// while agency validation and persistence remain in the application and repository layers.
package http

import (
	"log/slog"
	"net/http"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type AgencyHandler struct {
	agencyService *application.AgencyService
	logger        *slog.Logger
	tracer        trace.Tracer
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
