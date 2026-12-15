package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type IncidentHandler struct {
	incidentService *application.IncidentService
	sessions        *postgres.Repo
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
type incidentTransitionRequest struct {
	Action string `json:"action"`
}

type listIncidentsRequest struct {
	Status   []string   `json:"status"`
	AgencyID *uuid.UUID `json:"agencyId"`
	Priority []string   `json:"priority"`
	Type     []string   `json:"type"`
}

type incidentListResponse struct {
	Incidents []*postgres.Incident `json:"incidents"`
}

type locationRequest struct {
	Latitude            Option[float64] `json:"latitude"`
	Longitude           Option[float64] `json:"longitude"`
	Address             Option[string]  `json:"address"`
	LocationDescription Option[string]  `json:"locationDescription"`
}

func NewIncidentHandler(incidentService *application.IncidentService) *IncidentHandler {
	return &IncidentHandler{incidentService: incidentService}
}

func (h IncidentHandler) createIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(r.Context())
	createIncidentReq, err := decodeJSON[createIncidentRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	createIncidentCommand := toCreateIncidentInput(createIncidentReq)

	incident, err := h.incidentService.CreateIncident(ctx, identity, createIncidentCommand)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, incident)
}

func (h IncidentHandler) getIncidentOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(r.Context())

	options, err := h.incidentService.GetIncidentOptions(ctx, identity)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, options)
}

func (h IncidentHandler) patchIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(r.Context())
	patchIncidentReq, err := decodeJSON[patchIncidentRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	incidentID, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	patchIncidentCommand := toPatchIncidentInput(incidentID, patchIncidentReq)
	incident, err := h.incidentService.PatchIncident(ctx, identity, patchIncidentCommand)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, incident)
}

func (h IncidentHandler) getIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(r.Context())
	id, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	incidentResponse, err := h.incidentService.GetIncident(ctx, identity, id)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, incidentResponse)
}

func (h IncidentHandler) listIncidents(w http.ResponseWriter, r *http.Request) {
	ctx, span := otel.Tracer("incident-api").Start(r.Context(), "http.list_incidents")
	defer span.End()
	identity := support.IdentityFromContext(r.Context())
	request, err := toListIncidentsRequest(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	incidents, err := h.incidentService.ListIncidents(ctx, identity, request.Status, request.AgencyID, request.Priority, request.Type)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, incidentListResponse{Incidents: incidents})
}

func (h IncidentHandler) transitionIncident(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(r.Context())
	id, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	request, err := decodeJSON[incidentTransitionRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	incident, err := h.incidentService.TransitionIncident(ctx, identity, id, request.Action)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, incident)
}

func (h IncidentHandler) streamOwnedIncidents(w http.ResponseWriter, r *http.Request) {
	h.streamIncidents(w, r, uuid.Nil)
}

func (h IncidentHandler) streamAssignedIncident(w http.ResponseWriter, r *http.Request) {
	incidentID, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	h.streamIncidents(w, r, incidentID)
}

func (h IncidentHandler) streamIncidents(w http.ResponseWriter, r *http.Request, incidentID uuid.UUID) {
	identity := support.IdentityFromContext(r.Context())
	// Recheck before every event and heartbeat; an open connection is not a session.
	validSession := func() bool {
		return time.Now().Before(identity.TokenExpiresAt) && h.sessions.Session(r.Context(), identity, "check", "") == nil
	}
	notifications, unsubscribe, err := h.incidentService.SubscribeIncidents(r.Context(), support.IdentityFromContext(r.Context()), incidentID)
	if err != nil {
		status, mapped := mapError(err)
		writeError(w, status, mapped)
		return
	}
	defer unsubscribe()

	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, "event: ready\ndata: {}\n\n")
	if err := controller.Flush(); err != nil {
		return
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if !validSession() {
				return
			}
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		case notification := <-notifications:
			if !validSession() {
				return
			}
			payload, err := json.Marshal(struct {
				IncidentID uuid.UUID `json:"incidentId"`
			}{IncidentID: notification.IncidentID})
			if err != nil {
				return
			}
			event := "incident-invalidated"
			if notification.Revoked {
				event = "access-revoked"
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
				return
			}
			if err := controller.Flush(); err != nil || notification.Revoked {
				return
			}
		}
	}
}

// Helpers

func toCreateIncidentInput(request createIncidentRequest) postgres.CreateIncident {
	return postgres.CreateIncident{
		OwnerUserID: request.OwnerUserID,
		Type:        string(request.Type),
		Priority:    string(request.Priority),
		Description: request.Description.Value,
		Location: postgres.Location{
			Latitude:            request.Location.Latitude.Value,
			Longitude:           request.Location.Longitude.Value,
			Address:             request.Location.Address.Value,
			LocationDescription: request.Location.LocationDescription.Value,
		},
	}
}
func toPatchIncidentInput(id uuid.UUID, request patchIncidentRequest) postgres.PatchIncident {
	return postgres.PatchIncident{
		ID:          id,
		Type:        toDomainPatch(request.Type),
		Priority:    toDomainPatch(request.Priority),
		Description: toDomainPatch(request.Description),
		Location: postgres.PatchLocation{
			Latitude:            toDomainPatch(request.Location.Latitude),
			Longitude:           toDomainPatch(request.Location.Longitude),
			Address:             toDomainPatch(request.Location.Address),
			LocationDescription: toDomainPatch(request.Location.LocationDescription),
		},
	}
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
