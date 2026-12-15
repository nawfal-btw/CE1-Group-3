package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type IncidentHandler struct {
	incidentService *application.IncidentService
	logger          *slog.Logger
	tracer          trace.Tracer
}

type createIncidentRequest struct {
	OwnerUserID        uuid.UUID        `json:"ownerUserId"`
	Type               string           `json:"type"`
	Priority           string           `json:"priority"`
	Description        Option[string]   `json:"description"`
	Location           locationRequest  `json:"location"`
	ProximateLandmarks Option[[]string] `json:"proximateLandmarks"`
}
type patchIncidentRequest struct {
	Type               Option[string]   `json:"type"`
	Priority           Option[string]   `json:"priority"`
	Description        Option[string]   `json:"description"`
	Location           locationRequest  `json:"location"`
	ProximateLandmarks Option[[]string] `json:"proximateLandmarks"`
}

type listIncidentsRequest struct {
	Status   []string   `json:"status"`
	AgencyID *uuid.UUID `json:"agencyId"`
	Priority []string   `json:"priority"`
	Type     []string   `json:"type"`
	Limit    int        `json:"limit"`
	Cursor   *string    `json:"cursor"`
}

type incidentResponse struct {
	ID                 uuid.UUID        `json:"id"`
	OwnerUserID        uuid.UUID        `json:"ownerUserId"`
	OwnerAgencyID      uuid.UUID        `json:"ownerAgencyId"`
	CreatedByUserID    uuid.UUID        `json:"createdByUserId"`
	Status             string           `json:"status"`
	Type               string           `json:"type"`
	Priority           string           `json:"priority"`
	Description        *string          `json:"description"`
	Location           locationResponse `json:"location"`
	ProximateLandmarks []string         `json:"proximateLandmarks"`
	CreatedAtUTC       time.Time        `json:"createdAtUtc"`
	UpdatedAtUTC       time.Time        `json:"updatedAtUtc"`
	ResolvedAtUTC      *time.Time       `json:"resolvedAtUtc"`
	CancelledAtUTC     *time.Time       `json:"cancelledAtUtc"`
	ClosedAtUTC        *time.Time       `json:"closedAtUtc"`
	Version            int64            `json:"version"`
}

type incidentOptionsResponse struct {
	Types      []string `json:"types"`
	Priorities []string `json:"priorities"`
}

type incidentListResponse struct {
	Incidents  []incidentResponse `json:"incidents"`
	NextCursor *string            `json:"nextCursor"`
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

func NewIncidentHandler(incidentService *application.IncidentService, logger *slog.Logger, tracer trace.Tracer) *IncidentHandler {
	return &IncidentHandler{
		incidentService: incidentService,
		logger:          logger.With("layer", "transport"),
		tracer:          tracer,
	}
}

func (h IncidentHandler) createIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.CreateIncident")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	createIncidentReq, err := decodeJSON[createIncidentRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		h.logger.WarnContext(ctx, "incident request body rejected")
		return
	}
	createIncidentCommand := toCreateIncidentCommand(createIncidentReq)

	incident, err := h.incidentService.CreateIncident(ctx, identity, createIncidentCommand)
	if err != nil {
		writeError(w, err) // 400 / 403 / 404 / 500, see helpers.go
		return
	}
	writeJSON(w, http.StatusCreated, toIncidentResponse(incident))
}

func (h IncidentHandler) getIncidentOptions(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.GetIncidentOptions")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	options, err := h.incidentService.GetIncidentOptions(ctx, identity)
	if err != nil {
		h.logger.ErrorContext(ctx, "incident options request failed", "error", err)
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, incidentOptionsResponse{
		Types:      options.Types,
		Priorities: options.Priorities,
	})
}

func (h IncidentHandler) patchIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.PatchIncident")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	patchIncidentReq, err := decodeJSON[patchIncidentRequest](r)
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
		writeError(w, err) // 400 / 403 / 404 / 500, see helpers.go
		return
	}
	writeJSON(w, http.StatusOK, toIncidentResponse(incident))
}

func (h IncidentHandler) getIncident(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.GetIncident")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	id, err := uuid.Parse(r.PathValue("incidentID"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		h.logger.WarnContext(ctx, "incident ID could not be parsed")
		return
	}
	incidentResponse, err := h.incidentService.GetIncident(ctx, identity, id)
	if err != nil {
		h.logger.WarnContext(ctx, "incident get request failed", "incident_id", id, "error", err)
		writeError(w, err) // 400 / 403 / 404 / 500, see helpers.go
		return
	}
	writeJSON(w, http.StatusOK, toIncidentResponse(incidentResponse))
}

func (h IncidentHandler) listIncidents(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.listIncidents")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	request, err := toListIncidentsRequest(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := toListIncidentsCommand(request)
	incidents, err := h.incidentService.ListIncidents(ctx, identity, command)
	if err != nil {
		h.logger.WarnContext(ctx, "retrieving incidents resulted in error", "error", err)
		writeError(w, err)
		return
	}
	incidentsResponse := make([]incidentResponse, len(incidents.Incidents))
	for i, n := range incidents.Incidents {
		incidentsResponse[i] = toIncidentResponse(&n)
	}
	writeJSON(w, http.StatusOK, incidentListResponse{Incidents: incidentsResponse, NextCursor: incidents.NextCursor})
}

func (h IncidentHandler) resolveIncident(w http.ResponseWriter, r *http.Request) {
	h.transitionIncident(w, r, "transport.ResolveIncident", func(ctx context.Context, identity support.Identity, id uuid.UUID) (*application.IncidentResult, error) {
		return h.incidentService.ResolveIncident(ctx, identity, application.ResolveIncidentCommand{ID: id})
	})
}

func (h IncidentHandler) cancelIncident(w http.ResponseWriter, r *http.Request) {
	h.transitionIncident(w, r, "transport.CancelIncident", func(ctx context.Context, identity support.Identity, id uuid.UUID) (*application.IncidentResult, error) {
		return h.incidentService.CancelIncident(ctx, identity, application.CancelIncidentCommand{ID: id})
	})
}

func (h IncidentHandler) closeIncident(w http.ResponseWriter, r *http.Request) {
	h.transitionIncident(w, r, "transport.CloseIncident", func(ctx context.Context, identity support.Identity, id uuid.UUID) (*application.IncidentResult, error) {
		return h.incidentService.CloseIncident(ctx, identity, application.CloseIncidentCommand{ID: id})
	})
}

type transitionIncident func(context.Context, support.Identity, uuid.UUID) (*application.IncidentResult, error)

func (h IncidentHandler) transitionIncident(w http.ResponseWriter, r *http.Request, spanName string, transition transitionIncident) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, spanName)
	var err error
	defer func() { support.EndSpan(span, err) }()
	identity, ok := support.IdentityFromContext(ctx)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	id, err := uuid.Parse(r.PathValue("incidentID"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	incident, err := transition(ctx, identity, id)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidIncidentState) {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toIncidentResponse(incident))
}

// Helpers

func toCreateIncidentCommand(request createIncidentRequest) application.CreateIncidentCommand {
	return application.CreateIncidentCommand{
		OwnerUserID:        request.OwnerUserID,
		Type:               request.Type,
		Priority:           request.Priority,
		Description:        toAppOpt(request.Description),
		ProximateLandmarks: toAppOpt(request.ProximateLandmarks),
		Location: application.Location{
			Latitude:            toAppOpt(request.Location.Latitude),
			Longitude:           toAppOpt(request.Location.Longitude),
			Address:             toAppOpt(request.Location.Address),
			LocationDescription: toAppOpt(request.Location.LocationDescription),
		},
	}
}
func toPatchIncidentCommand(id uuid.UUID, request patchIncidentRequest) application.PatchIncidentCommand {
	return application.PatchIncidentCommand{
		ID:                 id,
		Type:               toAppOpt(request.Type),
		Priority:           toAppOpt(request.Priority),
		Description:        toAppOpt(request.Description),
		ProximateLandmarks: toAppOpt(request.ProximateLandmarks),
		Location: application.Location{
			Latitude:            toAppOpt(request.Location.Latitude),
			Longitude:           toAppOpt(request.Location.Longitude),
			Address:             toAppOpt(request.Location.Address),
			LocationDescription: toAppOpt(request.Location.LocationDescription),
		},
	}
}

func toListIncidentsRequest(r *http.Request) (listIncidentsRequest, error) {
	query := r.URL.Query()
	limit := 50
	if rawLimit := query.Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			return listIncidentsRequest{}, errors.New("limit must be an integer")
		}
		limit = parsed
	}
	request := listIncidentsRequest{
		Status:   queryValues(query["status"]),
		Priority: queryValues(query["priority"]),
		Type:     queryValues(query["type"]),
		Limit:    limit,
	}
	if len(request.Status) == 0 {
		request.Status = []string{"open", "in_progress", "cancelled"}
	}
	if agencyID := query.Get("agencyId"); agencyID != "" {
		parsed, err := uuid.Parse(agencyID)
		if err != nil {
			return listIncidentsRequest{}, errors.New("agencyId must be a UUID")
		}
		request.AgencyID = &parsed
	}
	if cursor := query.Get("cursor"); cursor != "" {
		request.Cursor = &cursor
	}
	return request, nil
}

func toListIncidentsCommand(request listIncidentsRequest) application.ListIncidentsCommand {
	return application.ListIncidentsCommand{
		Statuses:      request.Status,
		OwnerAgencyID: request.AgencyID,
		Priorities:    request.Priority,
		Types:         request.Type,
		Limit:         request.Limit,
		Cursor:        request.Cursor,
	}
}

func queryValues(values []string) []string {
	var result []string
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if part != "" {
				result = append(result, part)
			}
		}
	}
	return result
}

func toIncidentResponse(incident *application.IncidentResult) incidentResponse {
	return incidentResponse{
		ID:                 incident.ID,
		OwnerUserID:        incident.OwnerUserID,
		OwnerAgencyID:      incident.OwnerAgencyID,
		CreatedByUserID:    incident.CreatedByUserID,
		Status:             incident.Status,
		Type:               incident.Type,
		Priority:           incident.Priority,
		Description:        incident.Description.Value,
		ProximateLandmarks: incident.ProximateLandmarks,
		CreatedAtUTC:       incident.CreatedAtUTC,
		UpdatedAtUTC:       incident.UpdatedAtUTC,
		ResolvedAtUTC:      incident.ResolvedAtUTC,
		CancelledAtUTC:     incident.CancelledAtUTC,
		ClosedAtUTC:        incident.ClosedAtUTC,
		Version:            incident.Version,
		Location: locationResponse{
			Latitude:            incident.Location.Latitude.Value,
			Longitude:           incident.Location.Longitude.Value,
			Address:             incident.Location.Address.Value,
			LocationDescription: incident.Location.LocationDescription.Value,
		},
	}
}

func (h IncidentHandler) streamIncidents(w http.ResponseWriter, r *http.Request) {
	ctx, span := support.AddMetadataToReq(r, h.tracer, "transport.StreamIncidents")
	var err error
	defer func() { support.EndSpan(span, err) }()
	r = r.WithContext(ctx)

	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "authentication required"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}

	ch, unsubscribe, err := h.incidentService.SubscribeIncident(r.Context(), identity)
	if err != nil {
		writeError(w, err)
		return
	}
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case incident, open := <-ch:
			if !open {
				return
			}
			payload, err := json.Marshal(toIncidentResponse(&incident))
			if err != nil {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", payload)
			flusher.Flush()
		}
	}
}
