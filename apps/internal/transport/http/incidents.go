package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	observability "github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

// Field records whether a JSON property was present. A JSON null value is
// represented by Set=true and Value=nil.
type IncidentHandler struct {
	incidentService *application.IncidentService
	logger          *slog.Logger
	tracer          trace.Tracer
}

type createIncidentReq struct {
	Type        Option[int16]   `json:"type"`
	Priority    Option[int8]    `json:"priority"`
	Description Option[string]  `json:"description"`
	Location    locationRequest `json:"location"`
}
type patchIncidentReq struct {
	Type        Option[int16]   `json:"type"`
	Priority    Option[int8]    `json:"priority"`
	Description Option[string]  `json:"description"`
	Location    locationRequest `json:"location"`
}

type incidentResponse struct {
	ID          uuid.UUID        `json:"id"`
	Type        *int16           `json:"type"`
	Status      *int8            `json:"status"`
	Priority    *int8            `json:"priority"`
	Location    locationResponse `json:"location"`
	Description *string          `json:"description"`
}

type locationRequest struct {
	Latitude            Option[float64] `json:"latitude"`
	Longitude           Option[float64] `json:"longitude"`
	Address             Option[string]  `json:"address"`
	LocationDescription Option[string]  `json:"locationDescription"`
}
type locationResponse struct {
	Latitude            *float64 `json:"latitude"`
	Longitude           *float64 `json:"longitude"`
	Address             *string  `json:"address"`
	LocationDescription *string  `json:"locationDescription"`
}

type contextKey struct{}

func NewIncidentHandler(incidentService *application.IncidentService, logger *slog.Logger, tracer trace.Tracer) *IncidentHandler {
	return &IncidentHandler{
		incidentService: incidentService,
		logger:          logger.With("layer", "transport"),
		tracer:          tracer,
	}
}

func (h IncidentHandler) createIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := observability.AddMetadataToReq(r, h.tracer, "transport.CreateIncident")
	var err error
	defer func() { observability.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := identityFromContext(r)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	createIncidentReq, err := decodeJSON[createIncidentReq](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		h.logger.WarnContext(ctx, "incident request body rejected")
		return
	}
	createIncidentCommand := toCreateIncidentCommand(createIncidentReq)

	incident, err := h.incidentService.PostIncident(ctx, identity, createIncidentCommand)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, application.ErrInvalidEntry) {
			status = http.StatusBadRequest
		} else if errors.Is(err, application.ErrUnauthorized) {
			status = http.StatusForbidden
		} else if errors.Is(err, application.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, toIncidentResponse(incident))
}

func (h IncidentHandler) patchIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := observability.AddMetadataToReq(r, h.tracer, "transport.PatchIncident")
	var err error
	defer func() { observability.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := identityFromContext(r)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	patchIncidentReq, err := decodeJSON[patchIncidentReq](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		h.logger.WarnContext(ctx, "incident patch request body rejected")
		return
	}
	incidentID, err := uuid.Parse(r.PathValue("incidentID"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		h.logger.WarnContext(ctx, "incident patch request has invalid ID")
		return
	}
	patchIncidentCommand := toPatchIncidentCommand(incidentID, patchIncidentReq)
	incident, err := h.incidentService.PatchIncident(ctx, identity, patchIncidentCommand)
	if err != nil {
		h.logger.WarnContext(ctx, "incident patch request failed", "incident_id", incidentID, "error", err)
		status := http.StatusInternalServerError
		if errors.Is(err, application.ErrInvalidEntry) {
			status = http.StatusBadRequest
		} else if errors.Is(err, application.ErrUnauthorized) {
			status = http.StatusForbidden
		} else if errors.Is(err, application.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, toIncidentResponse(incident))
}

func (h IncidentHandler) getIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := observability.AddMetadataToReq(r, h.tracer, "transport.GetIncident")
	var err error
	defer func() { observability.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := identityFromContext(r)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	id, err := uuid.Parse(r.PathValue("incidentID"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		h.logger.WarnContext(ctx, "incident get request has invalid ID")
		return
	}
	incident, err := h.incidentService.GetIncident(ctx, identity, id)
	if err != nil {
		h.logger.WarnContext(ctx, "incident get request failed", "incident_id", id, "error", err)
		status := http.StatusInternalServerError
		if errors.Is(err, application.ErrInvalidEntry) {
			status = http.StatusBadRequest
		} else if errors.Is(err, application.ErrUnauthorized) {
			status = http.StatusForbidden
		} else if errors.Is(err, application.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, toIncidentResponse(incident))
}

func (h IncidentHandler) listIncidents(w http.ResponseWriter, r *http.Request) {
}

func (h IncidentHandler) resolveIncident(w http.ResponseWriter, r *http.Request) {
}

func (h IncidentHandler) cancelIncident(w http.ResponseWriter, r *http.Request) {
}

func (h IncidentHandler) closeIncident(w http.ResponseWriter, r *http.Request) {
}

func (h IncidentHandler) getIncidentTimeline(w http.ResponseWriter, r *http.Request) {
}

// Helpers

func toCreateIncidentCommand(request createIncidentReq) application.CreateIncidentCommand {
	return application.CreateIncidentCommand{
		Type:        toAppOpt(request.Type),
		Priority:    toAppOpt(request.Priority),
		Description: toAppOpt(request.Description),
		Location: application.Location{
			Latitude:            toAppOpt(request.Location.Latitude),
			Longitude:           toAppOpt(request.Location.Longitude),
			Address:             toAppOpt(request.Location.Address),
			LocationDescription: toAppOpt(request.Location.LocationDescription),
		},
	}
}
func toPatchIncidentCommand(id uuid.UUID, request patchIncidentReq) application.PatchIncidentCommand {
	return application.PatchIncidentCommand{
		ID:          id,
		Type:        toAppOpt(request.Type),
		Priority:    toAppOpt(request.Priority),
		Description: toAppOpt(request.Description),
		Location: application.Location{
			Latitude:            toAppOpt(request.Location.Latitude),
			Longitude:           toAppOpt(request.Location.Longitude),
			Address:             toAppOpt(request.Location.Address),
			LocationDescription: toAppOpt(request.Location.LocationDescription),
		},
	}
}

func toIncidentResponse(incident *application.Incident) incidentResponse {
	return incidentResponse{
		ID:          incident.ID,
		Type:        incident.Type.Value,
		Status:      incident.Status.Value,
		Priority:    incident.Priority.Value,
		Description: incident.Description.Value,
		Location: locationResponse{
			Latitude:            incident.Location.Latitude.Value,
			Longitude:           incident.Location.Longitude.Value,
			Address:             incident.Location.Address.Value,
			LocationDescription: incident.Location.LocationDescription.Value,
		},
	}
}
