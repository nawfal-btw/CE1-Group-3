// This file translates resource HTTP requests and responses. Its scope is protocol handling;
// resource validation and persistence remain in the application and repository packages.
package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"go.opentelemetry.io/otel/trace"
)

type ResourceHandler struct {
	resourceService *application.ResourceService
	logger          *slog.Logger
	tracer          trace.Tracer
}

type listResourcesRequest struct {
	paginationRequest
	AgencyID   *uuid.UUID `json:"agencyId"`
	Type       []string   `json:"type"`
	Status     []string   `json:"status"`
	IncidentID *uuid.UUID `json:"incidentId"`
}

type resourceResponse struct {
	ID           uuid.UUID                 `json:"id"`
	AgencyID     uuid.UUID                 `json:"agencyId"`
	Name         string                    `json:"displayName"`
	Type         string                    `json:"canonicalType"`
	Availability string                    `json:"availability"`
	Status       string                    `json:"operationalStatus"`
	Attributes   json.RawMessage           `json:"attributes"`
	Location     *resourceLocationResponse `json:"location"`
}

type resourceLocationResponse struct {
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	RecordedAt time.Time `json:"recordedAt"`
}

func NewResourceHandler(resourceService *application.ResourceService, logger *slog.Logger, tracer trace.Tracer) *ResourceHandler {
	return &ResourceHandler{
		resourceService: resourceService,
		logger:          logger.With("layer", "transport"),
		tracer:          tracer,
	}
}

func (h ResourceHandler) listVisibleResources(w http.ResponseWriter, r *http.Request) {
}

func (h ResourceHandler) getOperationalResource(w http.ResponseWriter, r *http.Request) {
}

func toResourceResponse(result application.ResourceResult, location *application.ResourceLocationResult) resourceResponse {
	var locationResponse *resourceLocationResponse
	if location != nil {
		locationResponse = &resourceLocationResponse{
			Latitude:   location.Latitude,
			Longitude:  location.Longitude,
			RecordedAt: location.RecordedAt,
		}
	}
	return resourceResponse{
		ID:           result.ID,
		AgencyID:     result.AgencyID,
		Name:         result.DisplayName,
		Type:         result.CanonicalType,
		Availability: result.Availability,
		Status:       result.OperationalStatus,
		Attributes:   result.Attributes,
		Location:     locationResponse,
	}
}
