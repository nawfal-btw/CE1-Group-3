package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type IncidentHandler struct {
	incidentService *application.IncidentService
	repo            *repository.Repo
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

type incidentListResponse struct {
	Incidents []*repository.Incident `json:"incidents"`
}

type locationRequest struct {
	Latitude            Option[float64] `json:"latitude"`
	Longitude           Option[float64] `json:"longitude"`
	Address             Option[string]  `json:"address"`
	LocationDescription Option[string]  `json:"locationDescription"`
}

func NewIncidentHandler(incidentService *application.IncidentService, repo *repository.Repo) *IncidentHandler {
	return &IncidentHandler{incidentService: incidentService, repo: repo}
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
	id, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var incidentResponse *repository.Incident
	err = requireIncidentVisible(ctx, h.repo, id)
	if err == nil {
		incidentResponse, err = h.repo.GetIncident(ctx, id)
	}
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, incidentResponse)
}

// getIncidentHistory returns who changed what and when on one incident and its assignments
// (FR-4.4). Only users who take part in the incident may read it (FR-2.2): its owner, its
// creator and its responders. Everyone else gets 404, so the endpoint does not reveal whether
// an incident exists.
func (h IncidentHandler) getIncidentHistory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err = requireIncidentVisible(ctx, h.repo, id)
	var events []*repository.AuditEvent
	if err == nil {
		events, err = h.repo.ListIncidentAuditEvents(ctx, id)
	}
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, auditEventsResponse{Events: events})
}

type auditEventsResponse struct {
	Events []*repository.AuditEvent `json:"events"`
}

func (h IncidentHandler) listOwnedIncidents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(ctx)
	filter := repository.ListIncidentsFilter{OwnerUserID: &identity.SubjectID}
	incidents, err := h.repo.ListIncidents(ctx, filter)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, incidentListResponse{Incidents: incidents})
}

func (h IncidentHandler) listAssignedIncidents(w http.ResponseWriter, r *http.Request) {
	identity := support.IdentityFromContext(r.Context())
	h.listIncidents(w, r, repository.ListIncidentsFilter{AcceptedByUserID: &identity.SubjectID})
}

// listCreatedIncidents returns the incidents the caller created (the call-taker's own calls).
func (h IncidentHandler) listCreatedIncidents(w http.ResponseWriter, r *http.Request) {
	identity := support.IdentityFromContext(r.Context())
	h.listIncidents(w, r, repository.ListIncidentsFilter{CreatedByUserID: &identity.SubjectID})
}

func (h IncidentHandler) listIncidents(w http.ResponseWriter, r *http.Request, filter repository.ListIncidentsFilter) {
	ctx := r.Context()
	incidents, err := h.repo.ListIncidents(ctx, filter)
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
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		case notification := <-notifications:
			payload, err := json.Marshal(struct {
				IncidentID uuid.UUID `json:"incidentId"`
			}{IncidentID: notification.IncidentID})
			if err != nil {
				return
			}
			event := "incident-invalidated"
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		}
	}
}

// Helpers

func toCreateIncidentInput(request createIncidentRequest) repository.CreateIncident {
	return repository.CreateIncident{
		OwnerUserID: request.OwnerUserID,
		Type:        string(request.Type),
		Priority:    string(request.Priority),
		Description: request.Description.Value,
		Location: repository.Location{
			Latitude:            request.Location.Latitude.Value,
			Longitude:           request.Location.Longitude.Value,
			Address:             request.Location.Address.Value,
			LocationDescription: request.Location.LocationDescription.Value,
		},
	}
}
func toPatchIncidentInput(id uuid.UUID, request patchIncidentRequest) repository.PatchIncident {
	return repository.PatchIncident{
		ID:          id,
		Type:        toDomainPatch(request.Type),
		Priority:    toDomainPatch(request.Priority),
		Description: toDomainPatch(request.Description),
		Location: repository.PatchLocation{
			Latitude:            toDomainPatch(request.Location.Latitude),
			Longitude:           toDomainPatch(request.Location.Longitude),
			Address:             toDomainPatch(request.Location.Address),
			LocationDescription: toDomainPatch(request.Location.LocationDescription),
		},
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
