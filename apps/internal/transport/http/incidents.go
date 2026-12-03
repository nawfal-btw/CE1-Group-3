package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type IncidentHandler struct {
	incidentService *application.IncidentService
	logger          *slog.Logger
	tracer          trace.Tracer
}

// Field records whether a JSON property was present. A JSON null value is
// represented by Set=true and Value=nil.
type Field[T any] struct {
	Value *T
	Set   bool
}

type createIncidentReq struct {
	Type        Field[int16]    `json:"type"`
	Priority    Field[int8]     `json:"priority"`
	Description Field[string]   `json:"description"`
	Location    locationRequest `json:"location"`
}

type patchIncidentReq struct {
	Type        Field[int16]    `json:"type"`
	Status      Field[int8]     `json:"status"`
	Priority    Field[int8]     `json:"priority"`
	Description Field[string]   `json:"description"`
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
	Latitude            Field[float64] `json:"latitude"`
	Longitude           Field[float64] `json:"longitude"`
	Address             Field[string]  `json:"address"`
	LocationDescription Field[string]  `json:"locationDescription"`
}
type locationResponse struct {
	Latitude            *float64 `json:"latitude"`
	Longitude           *float64 `json:"longitude"`
	Address             *string  `json:"address"`
	LocationDescription *string  `json:"locationDescription"`
}

func NewIncidentHandler(incidentService *application.IncidentService, logger *slog.Logger, tracer trace.Tracer) *IncidentHandler {
	return &IncidentHandler{
		incidentService: incidentService,
		logger:          logger.With("layer", "transport"),
		tracer:          tracer,
	}
}

func (field *Field[T]) UnmarshalJSON(data []byte) error {
	field.Set = true
	if string(data) == "null" {
		field.Value = nil
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	field.Value = &value
	return nil
}

func (h IncidentHandler) createIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.addMetadataToRequest(r, "transport.CreateIncident")
	var err error
	defer func() { endSpan(span, err) }()
	r = r.WithContext(ctx)
	logger := observability.AddPersistentAttributes(ctx, h.logger, "transport")
	identity, ok := identityFromContext(r)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeError(w, err)
		return
	}
	var request createIncidentReq
	if err = decodeJSON(r, &request); err != nil {
		writeBadRequest(w, "invalid JSON body: "+err.Error())
		logger.WarnContext(ctx, "incident request body rejected", "error", err)
		return
	}
	incident, err := h.incidentService.PostIncident(ctx, identity, toCreateIncidentCommand(request))
	if err != nil {
		logger.WarnContext(ctx, "incident post request failed", "error", err)
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toIncidentResponse(incident))
}

func (h IncidentHandler) patchIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.addMetadataToRequest(r, "transport.PatchIncident")
	var err error
	defer func() { endSpan(span, err) }()
	r = r.WithContext(ctx)
	logger := observability.AddPersistentAttributes(ctx, h.logger, "transport")
	identity, ok := identityFromContext(r)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeError(w, err)
		return
	}
	id, err := parseIncidentID(r)
	if err != nil {
		writeBadRequest(w, "invalid incident id: must be a UUID")
		logger.WarnContext(ctx, "incident patch request has invalid ID")
		return
	}
	var request patchIncidentReq
	if err = decodeJSON(r, &request); err != nil {
		writeBadRequest(w, "invalid JSON body: "+err.Error())
		logger.WarnContext(ctx, "incident patch request body rejected", "incident_id", id, "error", err)
		return
	}
	incident, err := h.incidentService.PatchIncident(ctx, identity, toPatchIncidentCommand(id, request))
	if err != nil {
		logger.WarnContext(ctx, "incident patch request failed", "incident_id", id, "error", err)
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toIncidentResponse(incident))
}

func (h IncidentHandler) getIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.addMetadataToRequest(r, "transport.GetIncident")
	var err error
	defer func() { endSpan(span, err) }()
	r = r.WithContext(ctx)
	logger := observability.AddPersistentAttributes(ctx, h.logger, "transport")
	identity, ok := identityFromContext(r)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeError(w, err)
		return
	}
	id, err := parseIncidentID(r)
	if err != nil {
		writeBadRequest(w, "invalid incident id: must be a UUID")
		logger.WarnContext(ctx, "incident get request has invalid ID")
		return
	}
	incident, err := h.incidentService.GetIncident(ctx, identity, id)
	if err != nil {
		logger.WarnContext(ctx, "incident get request failed", "incident_id", id, "error", err)
		writeError(w, err)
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

// addMetadataToRequest starts the span for this endpoint and stores the route pattern and
// trace ID in the request metadata, so every log line below this point includes them.
func (h IncidentHandler) addMetadataToRequest(r *http.Request, spanName string) (context.Context, trace.Span) {
	ctx, span := h.tracer.Start(r.Context(), spanName)

	metadata := observability.GetMetadataFromContext(ctx)
	metadata.Endpoint = r.Pattern
	metadata.TraceID = trace.SpanContextFromContext(ctx).TraceID().String()
	ctx = observability.AddMetadataToContext(ctx, metadata)

	return ctx, span
}

func endSpan(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}

// decodeJSON reads the request body into target and rejects fields the API does not know.
func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func parseIncidentID(r *http.Request) (uuid.UUID, error) {
	// The name must match the wildcard in router.go: /incidents/{incidentId}.
	return uuid.Parse(r.PathValue("incidentId"))
}

func toCreateIncidentCommand(request createIncidentReq) application.CreateIncidentCommand {
	return application.CreateIncidentCommand{
		Type:        toApplicationField(request.Type),
		Priority:    toApplicationField(request.Priority),
		Description: toApplicationField(request.Description),
		Location:    toApplicationLocation(request.Location),
	}
}

func toPatchIncidentCommand(id uuid.UUID, request patchIncidentReq) application.PatchIncidentCommand {
	return application.PatchIncidentCommand{
		ID:          id,
		Type:        toApplicationField(request.Type),
		Status:      toApplicationField(request.Status),
		Priority:    toApplicationField(request.Priority),
		Description: toApplicationField(request.Description),
		Location:    toApplicationLocation(request.Location),
	}
}

func toApplicationLocation(location locationRequest) application.Location {
	return application.Location{
		Latitude:            toApplicationField(location.Latitude),
		Longitude:           toApplicationField(location.Longitude),
		Address:             toApplicationField(location.Address),
		LocationDescription: toApplicationField(location.LocationDescription),
	}
}

func toApplicationField[T any](field Field[T]) application.Option[T] {
	return application.Option[T]{Value: field.Value, Set: field.Set}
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

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// writeError maps an application error to an HTTP status code and a JSON body {"error": "..."}.
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, application.ErrInvalidIncident):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()}) // 400: the data broke a domain rule
	case errors.Is(err, application.ErrIncidentNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()}) // 404: no incident with that ID
	case errors.Is(err, application.ErrUnauthorized):
		writeJSON(w, http.StatusForbidden, errorResponse{Error: err.Error()}) // 403: known user, action not allowed
	default:
		// 500: our fault. Do not send internal details (e.g. database errors) to the client;
		// they are already logged by the layer where they happened.
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: http.StatusText(http.StatusInternalServerError)})
	}
}

func writeBadRequest(w http.ResponseWriter, message string) {
	writeJSON(w, http.StatusBadRequest, errorResponse{Error: message})
}

type errorResponse struct {
	Error string `json:"error"`
}
