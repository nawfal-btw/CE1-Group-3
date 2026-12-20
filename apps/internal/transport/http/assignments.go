// This file exposes resource assignment actions over HTTP. It converts inputs to application
// commands and maps their outcomes to HTTP responses without bypassing dispatch rules.
package http

import (
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository"
	support "github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type AssignmentHandler struct {
	assignmentService *application.AssignmentService
	repo              *repository.Repo
}
type requestAssignmentRequest struct {
	ResourceID  uuid.UUID      `json:"resourceId"`
	RequestNote Option[string] `json:"requestNote"`
}
type assignmentTransitionRequest struct {
	Action string `json:"action"`
}

func NewAssignmentHandler(assignmentService *application.AssignmentService, repo *repository.Repo) *AssignmentHandler {
	return &AssignmentHandler{assignmentService: assignmentService, repo: repo}
}

func (h AssignmentHandler) requestAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(r.Context())
	incidentID, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	request, err := decodeJSON[requestAssignmentRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	assignment, err := h.assignmentService.RequestAssignment(ctx, identity, incidentID, request.ResourceID, request.RequestNote.Value)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, assignment)
}

func (h AssignmentHandler) getAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := pathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	assignment, err := h.repo.GetAssignment(ctx, id)
	if err == nil {
		err = requireIncidentVisible(ctx, h.repo, assignment.IncidentID)
	}
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, assignment)
}

func (h AssignmentHandler) transitionAssignment(w http.ResponseWriter, r *http.Request) {
	identity := support.IdentityFromContext(r.Context())
	id, err := pathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	request, err := decodeJSON[assignmentTransitionRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	assignment, err := h.assignmentService.TransitionAssignment(r.Context(), identity, id, request.Action)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, assignment)
}

func (h AssignmentHandler) listOwnedAssignments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(ctx)
	assignments, err := h.repo.ListOwnedAssignments(ctx, identity.SubjectID)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Assignments []*repository.Assignment `json:"assignments"`
	}{assignments})
}

func (h AssignmentHandler) listIncidentAssignments(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	_, resourceID, agencyID, statuses, err := assignmentListCommand(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := requireIncidentVisible(r.Context(), h.repo, id); err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	h.writeAssignments(w, r, &id, resourceID, agencyID, statuses)
}

func (h AssignmentHandler) writeAssignments(w http.ResponseWriter, r *http.Request, incidentID, resourceID, agencyID *uuid.UUID, statuses []string) {
	filter := repository.ListAssignmentsFilter{IncidentID: incidentID, ResourceID: resourceID, AgencyID: agencyID, Statuses: statuses}
	assignments, err := h.repo.ListAssignments(r.Context(), filter)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Assignments []*repository.Assignment `json:"assignments"`
	}{assignments})
}

func assignmentListCommand(r *http.Request) (incidentID, resourceID, agencyID *uuid.UUID, statuses []string, err error) {
	query := r.URL.Query()
	statuses = queryValues(query["status"])
	if len(statuses) == 0 {
		statuses = []string{"requested", "accepted"}
	}
	for key, target := range map[string]**uuid.UUID{
		"incidentId": &incidentID, "resourceId": &resourceID, "agencyId": &agencyID,
	} {
		if value := query.Get(key); value != "" {
			id, err := uuid.Parse(value)
			if err != nil {
				return nil, nil, nil, nil, fmt.Errorf("%w: %s must be a UUID", errBadRequest, key)
			}
			*target = &id
		}
	}
	return incidentID, resourceID, agencyID, statuses, nil
}
