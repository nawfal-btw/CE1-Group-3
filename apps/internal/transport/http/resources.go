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

type listAgencyResourcesRequest struct {
	paginationRequest
}

// createResourceRequest mirrors the resources table. Assignment availability is derived
// from assignments, so only administrative operational status is accepted from clients.
type createResourceRequest struct {
	DisplayName       string          `json:"displayName"`
	CanonicalType     string          `json:"canonicalType"`
	OperationalStatus string          `json:"operationalStatus"`
	Attributes        json.RawMessage `json:"attributes"`
}

type patchResourceRequest struct {
	DisplayName       Option[string]          `json:"displayName"`
	CanonicalType     Option[string]          `json:"canonicalType"`
	OperationalStatus Option[string]          `json:"operationalStatus"`
	Attributes        Option[json.RawMessage] `json:"attributes"`
}

type setResourceAvailabilityRequest struct {
	OperationalStatus string `json:"operationalStatus"`
}

type resourceResponse struct {
	ID                uuid.UUID                 `json:"id"`
	AgencyID          uuid.UUID                 `json:"agencyId"`
	DisplayName       string                    `json:"displayName"`
	CanonicalType     string                    `json:"canonicalType"`
	Availability      string                    `json:"availability"`
	OperationalStatus string                    `json:"operationalStatus"`
	Attributes        json.RawMessage           `json:"attributes"`
	Location          *resourceLocationResponse `json:"location"`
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

func (h ResourceHandler) listAgencyResources(w http.ResponseWriter, r *http.Request) {
}

func (h ResourceHandler) listVisibleResources(w http.ResponseWriter, r *http.Request) {
}

func (h ResourceHandler) getOperationalResource(w http.ResponseWriter, r *http.Request) {
}

func toCreateResourceCommand(request createResourceRequest) application.CreateResourceCommand {
	return application.CreateResourceCommand{
		DisplayName:       request.DisplayName,
		CanonicalType:     request.CanonicalType,
		OperationalStatus: request.OperationalStatus,
		Attributes:        request.Attributes,
	}
}

func toPatchResourceCommand(id uuid.UUID, request patchResourceRequest) application.PatchResourceCommand {
	return application.PatchResourceCommand{
		ID:                id,
		DisplayName:       toAppOpt(request.DisplayName),
		CanonicalType:     toAppOpt(request.CanonicalType),
		OperationalStatus: toAppOpt(request.OperationalStatus),
		Attributes:        toAppOpt(request.Attributes),
	}
}

func toSetResourceAvailabilityCommand(id uuid.UUID, request setResourceAvailabilityRequest) application.SetResourceAvailabilityCommand {
	return application.SetResourceAvailabilityCommand{
		ID:                id,
		OperationalStatus: request.OperationalStatus,
	}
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
		ID:                result.ID,
		AgencyID:          result.AgencyID,
		DisplayName:       result.DisplayName,
		CanonicalType:     result.CanonicalType,
		Availability:      result.Availability,
		OperationalStatus: result.OperationalStatus,
		Attributes:        result.Attributes,
		Location:          locationResponse,
	}
}
