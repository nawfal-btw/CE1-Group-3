// This file exposes resource assignment actions over HTTP. It converts inputs to application
// commands and maps their outcomes to HTTP responses without bypassing dispatch rules.
package http

import (
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
)

type AssignmentHandler struct {
	assignmentService *application.AssignmentService
}
type requestAssignmentRequest struct {
	ResourceID  uuid.UUID      `json:"resourceId"`
	RequestNote Option[string] `json:"requestNote"`
}

func NewAssignmentHandler(assignmentService *application.AssignmentService) *AssignmentHandler {
	return &AssignmentHandler{assignmentService: assignmentService}
}

func (h AssignmentHandler) requestAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := endpointIdentity(r)
	incidentID, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, err)
		return
	}
	request, err := decodeAssignmentJSON[requestAssignmentRequest](r)
	if err != nil {
		writeError(w, err)
		return
	}
	assignment, err := h.assignmentService.RequestAssignment(ctx, identity, incidentID, request.ResourceID, request.RequestNote.Value)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, assignment)
}

func (h AssignmentHandler) getAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	assignment, err := h.assignmentService.GetAssignment(ctx, identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assignment)
}

func (h AssignmentHandler) acceptAssignment(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	assignment, err := h.assignmentService.AcceptAssignment(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assignment)
}

func (h AssignmentHandler) rejectAssignment(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	assignment, err := h.assignmentService.RejectAssignment(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assignment)
}

func (h AssignmentHandler) cancelAssignment(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	assignment, err := h.assignmentService.CancelAssignment(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assignment)
}

func (h AssignmentHandler) completeAssignment(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	assignment, err := h.assignmentService.CompleteAssignment(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, assignment)
}

func (h AssignmentHandler) listAssignments(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	command, err := assignmentListCommand(r)
	if err != nil {
		writeError(w, err)
		return
	}
	result, err := h.assignmentService.ListAssignments(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h AssignmentHandler) listIncidentAssignments(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "incidentId")
	if err != nil {
		writeError(w, err)
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeError(w, err)
		return
	}
	command.IncidentID = &id
	result, err := h.assignmentService.ListAssignments(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h AssignmentHandler) listResourceAssignments(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeError(w, err)
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeError(w, err)
		return
	}
	command.ResourceID = &id
	result, err := h.assignmentService.ListAssignments(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func assignmentListCommand(r *http.Request) (application.ListAssignmentsCommand, error) {
	query := r.URL.Query()
	command := application.ListAssignmentsCommand{Statuses: queryValues(query["status"])}
	if len(command.Statuses) == 0 {
		command.Statuses = []string{"requested", "accepted"}
	}
	for key, target := range map[string]**uuid.UUID{
		"incidentId": &command.IncidentID, "resourceId": &command.ResourceID, "agencyId": &command.AgencyID,
	} {
		if value := query.Get(key); value != "" {
			id, err := uuid.Parse(value)
			if err != nil {
				return application.ListAssignmentsCommand{}, fmt.Errorf("%w: %s must be a UUID", errBadRequest, key)
			}
			*target = &id
		}
	}
	return command, nil
}

func decodeAssignmentJSON[T any](r *http.Request) (T, error) {
	request, err := decodeJSON[T](r)
	if err != nil {
		return request, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return request, nil
}
