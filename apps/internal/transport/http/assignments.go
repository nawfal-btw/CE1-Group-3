// This file exposes resource assignment actions over HTTP. It converts inputs to application
// commands and maps their outcomes to HTTP responses without bypassing dispatch rules.
package http

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type AssignmentHandler struct {
	assignmentService *application.AssignmentService
	logger            *slog.Logger
	tracer            trace.Tracer
}
type requestAssignmentRequest struct {
	ResourceID  uuid.UUID      `json:"resourceId"`
	RequestNote Option[string] `json:"requestNote"`
}

func NewAssignmentHandler(
	assignmentService *application.AssignmentService,
	logger *slog.Logger,
	tracer trace.Tracer,
) *AssignmentHandler {
	return &AssignmentHandler{
		assignmentService: assignmentService,
		logger:            logger.With("layer", "transport"),
		tracer:            tracer,
	}
}

func (h AssignmentHandler) requestAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	incidentID, err := pathUUID(r, "incidentID")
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
	identity, _ := support.IdentityFromContext(ctx)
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
	identity, _ := support.IdentityFromContext(r.Context())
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
	identity, _ := support.IdentityFromContext(r.Context())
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
	identity, _ := support.IdentityFromContext(r.Context())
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
	identity, _ := support.IdentityFromContext(r.Context())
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
	identity, _ := support.IdentityFromContext(r.Context())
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
	identity, _ := support.IdentityFromContext(r.Context())
	id, err := pathUUID(r, "incidentID")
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
	identity, _ := support.IdentityFromContext(r.Context())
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
