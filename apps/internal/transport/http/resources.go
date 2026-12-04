// This file translates resource HTTP requests and responses. Its scope is protocol handling;
// resource validation and persistence remain in the application and repository packages.
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

type ResourceHandler struct {
	resourceService *application.ResourceService
	logger          *slog.Logger
	tracer          trace.Tracer
}

func NewResourceHandler(resourceService *application.ResourceService, logger *slog.Logger, tracer trace.Tracer) *ResourceHandler {
	return &ResourceHandler{
		resourceService: resourceService,
		logger:          logger.With("layer", "transport"),
		tracer:          tracer,
	}
}

// resourceListResponse is the JSON body for GET /api/v1/ops/resources.
type resourceListResponse struct {
	Vehicles   []vehicleResponse   `json:"vehicles"`
	Responders []responderResponse `json:"responders"`
}

type vehicleRefResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type responderRefResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Rank *string   `json:"rank"`
}

type vehicleResponse struct {
	ID                uuid.UUID              `json:"id"`
	AgencyID          uuid.UUID              `json:"agencyId"`
	Name              string                 `json:"name"`
	Available         bool                   `json:"available"`
	OnIncident        bool                   `json:"onIncident"`
	CurrentIncidentID *uuid.UUID             `json:"currentIncidentId"`
	Latitude          *float64               `json:"latitude"`
	Longitude         *float64               `json:"longitude"`
	Archived          bool                   `json:"archived"`
	Age               *int16                 `json:"age"`
	Brand             *string                `json:"brand"`
	HandlersAssigned  []responderRefResponse `json:"handlersAssigned"`
	HandlersNow       []responderRefResponse `json:"handlersNow"`
}

type responderResponse struct {
	ID                uuid.UUID            `json:"id"`
	AgencyID          uuid.UUID            `json:"agencyId"`
	Name              string               `json:"name"`
	Available         bool                 `json:"available"`
	OnIncident        bool                 `json:"onIncident"`
	CurrentIncidentID *uuid.UUID           `json:"currentIncidentId"`
	Latitude          *float64             `json:"latitude"`
	Longitude         *float64             `json:"longitude"`
	Archived          bool                 `json:"archived"`
	Age               *int16               `json:"age"`
	Rank              *string              `json:"rank"`
	AssignedVehicles  []vehicleRefResponse `json:"assignedVehicles"`
	CurrentVehicles   []vehicleRefResponse `json:"currentVehicles"`
}

func (h ResourceHandler) listAgencyResources(w http.ResponseWriter, r *http.Request) {
}

func (h ResourceHandler) addMetadataToRequest(r *http.Request, spanName string) (context.Context, trace.Span) {
	ctx := r.Context()
	ctx, span := h.tracer.Start(ctx, spanName)

	metadata, _ := observability.GetMetadataFromContext(ctx)
	metadata.Endpoint = r.Pattern
	metadata.TraceID = trace.SpanContextFromContext(ctx).TraceID().String()
	ctx = observability.AddMetadataToContext(ctx, metadata)

	return ctx, span
}

func (h ResourceHandler) listVisibleResources(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.addMetadataToRequest(r, "transport.ListVisibleResources")
	var err error
	defer func() { endSpan(span, err) }()
	r = r.WithContext(ctx)

	identity, ok := identityFromContext(r)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeError(w, err)
		return
	}

	resources, err := h.resourceService.ListVisibleResources(ctx, identity)
	if err != nil {
		h.logger.WarnContext(ctx, "list visible resources failed", "error", err)
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, toResourceResponse(resources))
}

func (h ResourceHandler) getOperationalResource(w http.ResponseWriter, r *http.Request) {
}

func toResourceResponse(result domain.ListVisibleResourcesResult) resourceListResponse {
	vehicles := make([]vehicleResponse, 0, len(result.Vehicles))
	for _, v := range result.Vehicles {
		vehicles = append(vehicles, toVehicleResponse(v))
	}
	responders := make([]responderResponse, 0, len(result.Responders))
	for _, r := range result.Responders {
		responders = append(responders, toResponderResponse(r))
	}
	return resourceListResponse{Vehicles: vehicles, Responders: responders}
}

func toVehicleResponse(v domain.Vehicle) vehicleResponse {
	return vehicleResponse{
		ID:                uuid.UUID(v.ID),
		AgencyID:          uuid.UUID(v.AgencyID),
		Name:              v.Name,
		Available:         v.Available,
		OnIncident:        v.OnIncident,
		CurrentIncidentID: optionUUID(v.CurrentIncidentID),
		Latitude:          v.Latitude.Value,
		Longitude:         v.Longitude.Value,
		Archived:          v.Archived,
		Age:               v.Age.Value,
		Brand:             v.Brand.Value,
		HandlersAssigned:  toResponderRefs(v.HandlersAssigned),
		HandlersNow:       toResponderRefs(v.HandlersNow),
	}
}

func toResponderResponse(r domain.Responder) responderResponse {
	return responderResponse{
		ID:                uuid.UUID(r.ID),
		AgencyID:          uuid.UUID(r.AgencyID),
		Name:              r.Name,
		Available:         r.Available,
		OnIncident:        r.OnIncident,
		CurrentIncidentID: optionUUID(r.CurrentIncidentID),
		Latitude:          r.Latitude.Value,
		Longitude:         r.Longitude.Value,
		Archived:          r.Archived,
		Age:               r.Age.Value,
		Rank:              r.Rank.Value,
		AssignedVehicles:  toVehicleRefs(r.AssignedVehicles),
		CurrentVehicles:   toVehicleRefs(r.CurrentVehicles),
	}
}

func toVehicleRefs(refs []domain.VehicleRef) []vehicleRefResponse {
	out := make([]vehicleRefResponse, 0, len(refs))
	for _, ref := range refs {
		out = append(out, vehicleRefResponse{ID: uuid.UUID(ref.ID), Name: ref.Name})
	}
	return out
}

func toResponderRefs(refs []domain.ResponderRef) []responderRefResponse {
	out := make([]responderRefResponse, 0, len(refs))
	for _, ref := range refs {
		out = append(out, responderRefResponse{
			ID:   uuid.UUID(ref.ID),
			Name: ref.Name,
			Rank: ref.Rank.Value,
		})
	}
	return out
}

func optionUUID[T ~[16]byte](option domain.Option[T]) *uuid.UUID {
	if option.Value == nil {
		return nil
	}
	id := uuid.UUID(*option.Value)
	return &id
}
