// This file translates resource HTTP requests and responses. Its scope is protocol handling;
// resource validation and persistence remain in the application and repository packages.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type ResourceHandler struct {
	resourceService *application.ResourceService
	logger          *slog.Logger
	tracer          trace.Tracer
}

type resourceResponse struct {
	ID                uuid.UUID       `json:"id"`
	AgencyID          uuid.UUID       `json:"agencyId"`
	DisplayName       string          `json:"displayName"`
	CanonicalType     string          `json:"canonicalType"`
	Availability      string          `json:"availability"`
	OperationalStatus string          `json:"operationalStatus"`
	MannedByUserID    *uuid.UUID      `json:"mannedByUserId"`
	Attributes        json.RawMessage `json:"attributes"`
	CreatedAtUTC      time.Time       `json:"createdAtUtc"`
	UpdatedAtUTC      time.Time       `json:"updatedAtUtc"`
	// Last reported position; null when the resource has not reported one.
	Location *resourceLocationResponse `json:"location"`
}

type resourceLocationResponse struct {
	Latitude      float64   `json:"latitude"`
	Longitude     float64   `json:"longitude"`
	RecordedAtUTC time.Time `json:"recordedAtUtc"`
}

type resourceListResponse struct {
	Resources  []resourceResponse `json:"resources"`
	NextCursor *string            `json:"nextCursor"`
}

func NewResourceHandler(resourceService *application.ResourceService, logger *slog.Logger, tracer trace.Tracer) *ResourceHandler {
	return &ResourceHandler{
		resourceService: resourceService,
		logger:          logger.With("layer", "transport"),
		tracer:          tracer,
	}
}

func (h ResourceHandler) getOperationalResource(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.GetOperationalResource")
	var err error
	defer func() { support.EndSpan(span, err) }()
	identity, ok := support.IdentityFromContext(ctx)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := h.resourceService.GetOperationalResource(ctx, identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}

func (h ResourceHandler) listVisibleResources(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.ListVisibleResources")
	var err error
	defer func() { support.EndSpan(span, err) }()
	identity, ok := support.IdentityFromContext(ctx)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	command, err := toListResourcesCommand(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resources, err := h.resourceService.ListVisibleResources(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	response := make([]resourceResponse, len(resources.Resources))
	for i, resource := range resources.Resources {
		response[i] = toResourceResponse(&resource)
	}
	writeJSON(w, http.StatusOK, resourceListResponse{Resources: response, NextCursor: resources.NextCursor})
}

func (h ResourceHandler) manResource(w http.ResponseWriter, r *http.Request) {
	h.setResourceManning(w, r, "transport.ManResource", h.resourceService.ManResource)
}

func (h ResourceHandler) unmanResource(w http.ResponseWriter, r *http.Request) {
	h.setResourceManning(w, r, "transport.UnmanResource", h.resourceService.UnmanResource)
}

type resourceManningOperation func(context.Context, support.Identity, uuid.UUID) (*application.ResourceResult, error)

func (h ResourceHandler) setResourceManning(w http.ResponseWriter, r *http.Request, spanName string, operation resourceManningOperation) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, spanName)
	var err error
	defer func() { support.EndSpan(span, err) }()
	identity, ok := support.IdentityFromContext(ctx)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "authenticated identity missing from request context"})
		return
	}
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := operation(ctx, identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}

func toListResourcesCommand(r *http.Request) (application.ListResourcesCommand, error) {
	query := r.URL.Query()
	limit := 50
	if rawLimit := query.Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			return application.ListResourcesCommand{}, errors.New("limit must be an integer")
		}
		limit = parsed
	}
	command := application.ListResourcesCommand{Types: queryValues(query["type"]), Limit: limit}
	if agencyID := query.Get("agencyId"); agencyID != "" {
		parsed, err := uuid.Parse(agencyID)
		if err != nil {
			return application.ListResourcesCommand{}, errors.New("agencyId must be a UUID")
		}
		command.AgencyID = &parsed
	}
	if incidentID := query.Get("incidentId"); incidentID != "" {
		parsed, err := uuid.Parse(incidentID)
		if err != nil {
			return application.ListResourcesCommand{}, errors.New("incidentId must be a UUID")
		}
		command.IncidentID = &parsed
	}
	if availability := query.Get("availability"); availability != "" {
		command.Availability = &availability
	}
	if cursor := query.Get("cursor"); cursor != "" {
		command.Cursor = &cursor
	}
	return command, nil
}

func toResourceResponse(resource *application.ResourceResult) resourceResponse {
	response := resourceResponse{ID: resource.ID, AgencyID: resource.AgencyID, DisplayName: resource.DisplayName, CanonicalType: resource.CanonicalType, Availability: resource.Availability, OperationalStatus: resource.OperationalStatus, MannedByUserID: resource.MannedByUserID, Attributes: resource.Attributes, CreatedAtUTC: resource.CreatedAtUTC, UpdatedAtUTC: resource.UpdatedAtUTC}
	if resource.Location != nil {
		response.Location = &resourceLocationResponse{Latitude: resource.Location.Latitude, Longitude: resource.Location.Longitude, RecordedAtUTC: resource.Location.RecordedAtUTC}
	}
	return response
}
