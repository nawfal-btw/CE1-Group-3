package http

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type IncidentHandler struct {
	incidentService *application.IncidentService
}

type createIncidentRequest struct {
	OwnerUserID uuid.UUID       `json:"ownerUserId"`
	Type        string          `json:"type"`
	Priority    string          `json:"priority"`
	Description Option[string]  `json:"description"`
	Location    locationRequest `json:"location"`
}
type patchIncidentRequest struct {
	Type        Option[string]  `json:"type"`
	Priority    Option[string]  `json:"priority"`
	Description Option[string]  `json:"description"`
	Location    locationRequest `json:"location"`
}

type listIncidentsRequest struct {
	Status   []string   `json:"status"`
	AgencyID *uuid.UUID `json:"agencyId"`
	Priority []string   `json:"priority"`
	Type     []string   `json:"type"`
}

type incidentResponse struct {
	ID              uuid.UUID        `json:"id"`
	OwnerUserID     uuid.UUID        `json:"ownerUserId"`
	OwnerAgencyID   uuid.UUID        `json:"ownerAgencyId"`
	CreatedByUserID uuid.UUID        `json:"createdByUserId"`
	Status          string           `json:"status"`
	Type            string           `json:"type"`
	Priority        string           `json:"priority"`
	Description     *string          `json:"description"`
	Location        locationResponse `json:"location"`
	CreatedAtUTC    time.Time        `json:"createdAtUtc"`
	UpdatedAtUTC    time.Time        `json:"updatedAtUtc"`
	ResolvedAtUTC   *time.Time       `json:"resolvedAtUtc"`
	CancelledAtUTC  *time.Time       `json:"cancelledAtUtc"`
	ClosedAtUTC     *time.Time       `json:"closedAtUtc"`
	Version         int64            `json:"version"`
}

type incidentListResponse struct {
	Incidents []incidentResponse `json:"incidents"`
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

func NewIncidentHandler(incidentService *application.IncidentService) *IncidentHandler {
	return &IncidentHandler{incidentService: incidentService}
}

func (h IncidentHandler) createIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r = r.WithContext(ctx)
	identity := endpointIdentity(r)
	createIncidentReq, err := decodeJSON[createIncidentRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		support.ActiveLogger(ctx).WarnContext(ctx, "incident request body rejected")
		return
	}
	createIncidentCommand := toCreateIncidentInput(createIncidentReq)

	incident, err := h.incidentService.CreateIncident(ctx, identity, createIncidentCommand)
	if err != nil {
		writeError(w, err) // 400 / 403 / 404 / 500, see helpers.go
		return
	}
	writeJSON(w, http.StatusCreated, toIncidentResponse(incident))
}

func (h IncidentHandler) getIncidentOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r = r.WithContext(ctx)
	identity := endpointIdentity(r)

	options, err := h.incidentService.GetIncidentOptions(ctx, identity)
	if err != nil {
		support.ActiveLogger(ctx).ErrorContext(ctx, "incident options request failed", "error", err)
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, options)
}

func (h IncidentHandler) patchIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r = r.WithContext(ctx)
	identity := endpointIdentity(r)
	patchIncidentReq, err := decodeJSON[patchIncidentRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		support.ActiveLogger(ctx).WarnContext(ctx, "incident patch request body rejected")
		return
	}
	incidentID, err := pathUUID(r, "incidentId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		support.ActiveLogger(ctx).WarnContext(ctx, "incident patch request has invalid ID")
		return
	}
	patchIncidentCommand := toPatchIncidentInput(incidentID, patchIncidentReq)
	incident, err := h.incidentService.PatchIncident(ctx, identity, patchIncidentCommand)
	if err != nil {
		support.ActiveLogger(ctx).WarnContext(ctx, "incident patch request failed", "incident_id", incidentID, "error", err)
		writeError(w, err) // 400 / 403 / 404 / 500, see helpers.go
		return
	}
	writeJSON(w, http.StatusOK, toIncidentResponse(incident))
}

func (h IncidentHandler) getIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r = r.WithContext(ctx)
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "incidentId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		support.ActiveLogger(ctx).WarnContext(ctx, "incident ID could not be parsed")
		return
	}
	incidentResponse, err := h.incidentService.GetIncident(ctx, identity, id)
	if err != nil {
		support.ActiveLogger(ctx).WarnContext(ctx, "incident get request failed", "incident_id", id, "error", err)
		writeError(w, err) // 400 / 403 / 404 / 500, see helpers.go
		return
	}
	writeJSON(w, http.StatusOK, toIncidentResponse(incidentResponse))
}

func (h IncidentHandler) listIncidents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r = r.WithContext(ctx)
	identity := endpointIdentity(r)
	request, err := toListIncidentsRequest(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := toListIncidentsCommand(request)
	incidents, err := h.incidentService.ListIncidents(ctx, identity, command)
	if err != nil {
		support.ActiveLogger(ctx).WarnContext(ctx, "retrieving incidents resulted in error", "error", err)
		writeError(w, err)
		return
	}
	incidentsResponse := make([]incidentResponse, len(incidents.Incidents))
	for i, incident := range incidents.Incidents {
		incidentsResponse[i] = toIncidentResponse(incident)
	}
	writeJSON(w, http.StatusOK, incidentListResponse{Incidents: incidentsResponse})
}

func (h IncidentHandler) resolveIncident(w http.ResponseWriter, r *http.Request) {
	h.transitionIncident(w, r, domain.IncidentActionResolve)
}

func (h IncidentHandler) cancelIncident(w http.ResponseWriter, r *http.Request) {
	h.transitionIncident(w, r, domain.IncidentActionCancel)
}

func (h IncidentHandler) closeIncident(w http.ResponseWriter, r *http.Request) {
	h.transitionIncident(w, r, domain.IncidentActionClose)
}

func (h IncidentHandler) transitionIncident(
	w http.ResponseWriter,
	r *http.Request,
	action domain.IncidentAction,
) {
	ctx := r.Context()
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "incidentId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var incident *domain.Incident
	switch action {
	case domain.IncidentActionResolve:
		incident, err = h.incidentService.ResolveIncident(
			ctx,
			identity,
			application.ResolveIncidentCommand{ID: id},
		)
	case domain.IncidentActionCancel:
		incident, err = h.incidentService.CancelIncident(
			ctx,
			identity,
			application.CancelIncidentCommand{ID: id},
		)
	case domain.IncidentActionClose:
		incident, err = h.incidentService.CloseIncident(
			ctx,
			identity,
			application.CloseIncidentCommand{ID: id},
		)
	default:
		err = errors.New("unsupported incident transition")
	}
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

func toCreateIncidentInput(request createIncidentRequest) domain.CreateIncidentDom {
	return domain.CreateIncidentDom{
		OwnerUserID: request.OwnerUserID,
		Type:        domain.IncidentType(request.Type),
		Priority:    domain.IncidentPriority(request.Priority),
		Description: request.Description.Value,
		Location: domain.Location{
			Latitude:            request.Location.Latitude.Value,
			Longitude:           request.Location.Longitude.Value,
			Address:             request.Location.Address.Value,
			LocationDescription: request.Location.LocationDescription.Value,
		},
	}
}
func toPatchIncidentInput(id uuid.UUID, request patchIncidentRequest) domain.PatchIncidentDom {
	typePatch := toDomainPatch(request.Type)
	priorityPatch := toDomainPatch(request.Priority)
	return domain.PatchIncidentDom{
		ID:          id,
		Type:        domain.Patch[domain.IncidentType]{Set: typePatch.Set, Value: convertIncidentType(typePatch.Value)},
		Priority:    domain.Patch[domain.IncidentPriority]{Set: priorityPatch.Set, Value: convertIncidentPriority(priorityPatch.Value)},
		Description: toDomainPatch(request.Description),
		Location: domain.PatchLocation{
			Latitude:            toDomainPatch(request.Location.Latitude),
			Longitude:           toDomainPatch(request.Location.Longitude),
			Address:             toDomainPatch(request.Location.Address),
			LocationDescription: toDomainPatch(request.Location.LocationDescription),
		},
	}
}

func convertIncidentType(value *string) *domain.IncidentType {
	if value == nil {
		return nil
	}
	result := domain.IncidentType(*value)
	return &result
}
func convertIncidentPriority(value *string) *domain.IncidentPriority {
	if value == nil {
		return nil
	}
	result := domain.IncidentPriority(*value)
	return &result
}

func toListIncidentsRequest(r *http.Request) (listIncidentsRequest, error) {
	query := r.URL.Query()
	request := listIncidentsRequest{
		Status:   queryValues(query["status"]),
		Priority: queryValues(query["priority"]),
		Type:     queryValues(query["type"]),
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
	return request, nil
}

func toListIncidentsCommand(request listIncidentsRequest) application.ListIncidentsCommand {
	return application.ListIncidentsCommand{
		Statuses:      request.Status,
		OwnerAgencyID: request.AgencyID,
		Priorities:    request.Priority,
		Types:         request.Type,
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

func toIncidentResponse(incident *domain.Incident) incidentResponse {
	return incidentResponse{
		ID:              uuid.UUID(incident.ID),
		OwnerUserID:     incident.OwnerUserID,
		OwnerAgencyID:   incident.OwnerAgencyID,
		CreatedByUserID: incident.CreatedByUserID,
		Status:          string(incident.Status),
		Type:            string(incident.Type),
		Priority:        string(incident.Priority),
		Description:     incident.Description,
		CreatedAtUTC:    incident.CreatedAtUTC,
		UpdatedAtUTC:    incident.UpdatedAtUTC,
		ResolvedAtUTC:   incident.ResolvedAtUTC,
		CancelledAtUTC:  incident.CancelledAtUTC,
		ClosedAtUTC:     incident.ClosedAtUTC,
		Version:         incident.Version,
		Location: locationResponse{
			Latitude:            incident.Location.Latitude,
			Longitude:           incident.Location.Longitude,
			Address:             incident.Location.Address,
			LocationDescription: incident.Location.LocationDescription,
		},
	}
}
