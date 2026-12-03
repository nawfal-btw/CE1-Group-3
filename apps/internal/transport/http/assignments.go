// This file exposes resource assignment actions over HTTP. It converts inputs to application
// commands and maps their outcomes to HTTP responses without bypassing dispatch rules.
package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	"go.opentelemetry.io/otel/trace"
)

type AssignmentHandler struct {
	assignmentService *application.AssignmentService
	logger            *slog.Logger
	tracer            trace.Tracer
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

// POST /ops/incidents/{incidentId}/assignments body.
type requestAssignmentReq struct {
	ResourceID uuid.UUID  `json:"resourceId"`
	OperatorID *uuid.UUID `json:"operatorId"`
}

// POST /ops/assignments/{assignmentId}/accept body. The body is optional.
type acceptAssignmentReq struct {
	ETA *time.Time `json:"eta"` // RFC 3339, e.g. "2026-12-03T17:30:00Z"
}

type assignmentResponse struct {
	ID         uuid.UUID `json:"id"`
	IncidentID uuid.UUID `json:"incidentId"`
	ResourceID uuid.UUID `json:"resourceId"`
	// The agency that owns the resource: only its operators may accept, reject or complete.
	ResourceAgencyID uuid.UUID  `json:"resourceAgencyId"`
	OperatorID       *uuid.UUID `json:"operatorId"`
	Status           string     `json:"status"`
	ETA              *time.Time `json:"eta"`
	RequestedBy      uuid.UUID  `json:"requestedBy"`
	RequestedAt      time.Time  `json:"requestedAt"`
	RespondedBy      *uuid.UUID `json:"respondedBy"`
	RespondedAt      *time.Time `json:"respondedAt"`
	EndedAt          *time.Time `json:"endedAt"`
}

type assignmentListResponse struct {
	Assignments []assignmentResponse `json:"assignments"`
}

// errBadRequest marks errors caused by a malformed request (bad UUID in the URL, bad JSON).
var errBadRequest = errors.New("bad request")

func (h AssignmentHandler) requestAssignment(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, "transport.RequestAssignment", func(ctx context.Context, identity application.Identity) (int, any, error) {
		incidentID, err := pathUUID(r, "incidentId")
		if err != nil {
			return 0, nil, fmt.Errorf("%w: %v", errBadRequest, err)
		}
		request, err := decodeJSON[requestAssignmentReq](r)
		if err != nil {
			return 0, nil, fmt.Errorf("%w: invalid JSON body: %v", errBadRequest, err)
		}
		assignment, err := h.assignmentService.RequestAssignment(ctx, identity, application.RequestAssignmentCommand{
			IncidentID: incidentID,
			ResourceID: request.ResourceID,
			OperatorID: request.OperatorID,
		})
		if err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, toAssignmentResponse(assignment), nil
	})
}

func (h AssignmentHandler) getAssignment(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, "transport.GetAssignment", func(ctx context.Context, identity application.Identity) (int, any, error) {
		id, err := pathUUID(r, "assignmentId")
		if err != nil {
			return 0, nil, fmt.Errorf("%w: %v", errBadRequest, err)
		}
		assignment, err := h.assignmentService.GetAssignment(ctx, identity, id)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, toAssignmentResponse(assignment), nil
	})
}

func (h AssignmentHandler) acceptAssignment(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, "transport.AcceptAssignment", func(ctx context.Context, identity application.Identity) (int, any, error) {
		id, err := pathUUID(r, "assignmentId")
		if err != nil {
			return 0, nil, fmt.Errorf("%w: %v", errBadRequest, err)
		}
		// io.EOF means the body was empty, which is allowed: accepting without an ETA.
		request, err := decodeJSON[acceptAssignmentReq](r)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, nil, fmt.Errorf("%w: invalid JSON body: %v", errBadRequest, err)
		}
		assignment, err := h.assignmentService.AcceptAssignment(ctx, identity, application.AcceptAssignmentCommand{ID: id, ETA: request.ETA})
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, toAssignmentResponse(assignment), nil
	})
}

func (h AssignmentHandler) rejectAssignment(w http.ResponseWriter, r *http.Request) {
	h.changeStatus(w, r, "transport.RejectAssignment", h.assignmentService.RejectAssignment)
}

func (h AssignmentHandler) cancelAssignment(w http.ResponseWriter, r *http.Request) {
	h.changeStatus(w, r, "transport.CancelAssignment", h.assignmentService.CancelAssignment)
}

func (h AssignmentHandler) completeAssignment(w http.ResponseWriter, r *http.Request) {
	h.changeStatus(w, r, "transport.CompleteAssignment", h.assignmentService.CompleteAssignment)
}

func (h AssignmentHandler) listAssignments(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, "transport.ListAssignments", func(ctx context.Context, identity application.Identity) (int, any, error) {
		assignments, err := h.assignmentService.ListAssignments(ctx, identity)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, toAssignmentListResponse(assignments), nil
	})
}

func (h AssignmentHandler) listIncidentAssignments(w http.ResponseWriter, r *http.Request) {
	h.listBy(w, r, "transport.ListIncidentAssignments", "incidentId", h.assignmentService.ListIncidentAssignments)
}

func (h AssignmentHandler) listResourceAssignments(w http.ResponseWriter, r *http.Request) {
	h.listBy(w, r, "transport.ListResourceAssignments", "resourceId", h.assignmentService.ListResourceAssignments)
}

func (h AssignmentHandler) listOperatorAssignments(w http.ResponseWriter, r *http.Request) {
	h.listBy(w, r, "transport.ListOperatorAssignments", "operatorId", h.assignmentService.ListOperatorAssignments)
}

// changeStatus handles reject, cancel and complete: no body, only the {assignmentId} in the URL.
func (h AssignmentHandler) changeStatus(w http.ResponseWriter, r *http.Request, spanName string,
	change func(context.Context, application.Identity, uuid.UUID) (*application.Assignment, error)) {
	h.serve(w, r, spanName, func(ctx context.Context, identity application.Identity) (int, any, error) {
		id, err := pathUUID(r, "assignmentId")
		if err != nil {
			return 0, nil, fmt.Errorf("%w: %v", errBadRequest, err)
		}
		assignment, err := change(ctx, identity, id)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, toAssignmentResponse(assignment), nil
	})
}

// listBy handles the lists filtered by one ID from the URL (incident, resource or operator).
func (h AssignmentHandler) listBy(w http.ResponseWriter, r *http.Request, spanName, pathName string,
	load func(context.Context, application.Identity, uuid.UUID) ([]*application.Assignment, error)) {
	h.serve(w, r, spanName, func(ctx context.Context, identity application.Identity) (int, any, error) {
		id, err := pathUUID(r, pathName)
		if err != nil {
			return 0, nil, fmt.Errorf("%w: %v", errBadRequest, err)
		}
		assignments, err := load(ctx, identity, id)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, toAssignmentListResponse(assignments), nil
	})
}

// serve runs the steps every assignment endpoint shares: start the span, find the
// authenticated identity, run the endpoint-specific work and write the JSON response or error.
func (h AssignmentHandler) serve(w http.ResponseWriter, r *http.Request, spanName string,
	work func(ctx context.Context, identity application.Identity) (status int, body any, err error)) {
	ctx, span := observability.AddMetadataToReq(r, h.tracer, spanName)
	var err error
	defer func() { observability.EndSpan(span, err) }()
	r = r.WithContext(ctx)
	logger := observability.AddPersistentAttributes(ctx, h.logger, "transport")

	identity, ok := identityFromContext(r)
	if !ok {
		err = errors.New("authenticated identity missing from request context")
		writeAssignmentError(w, err)
		return
	}
	status, body, err := work(ctx, identity)
	if err != nil {
		logger.WarnContext(ctx, "assignment request failed", "error", err)
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, status, body)
}

// writeAssignmentError maps an error to an HTTP status code and a JSON body {"error": "..."}.
// The specific domain errors wrap the generic ones (e.g. ErrAssignmentNotFound wraps ErrNotFound),
// so checking the generic error covers every entity.
func writeAssignmentError(w http.ResponseWriter, err error) {
	var status int
	switch {
	case errors.Is(err, errBadRequest), errors.Is(err, application.ErrInvalidEntry):
		status = http.StatusBadRequest // 400: the request itself is wrong
	case errors.Is(err, application.ErrNotFound):
		status = http.StatusNotFound // 404: the assignment, incident or resource does not exist
	case errors.Is(err, application.ErrAssignmentConflict), errors.Is(err, application.ErrResourceBusy):
		status = http.StatusConflict // 409: valid request, but not possible in the current state
	case errors.Is(err, application.ErrUnauthorized):
		status = http.StatusForbidden // 403: known user, action not allowed
	default:
		// 500: our fault. Internal details are logged, not sent to the client.
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": http.StatusText(http.StatusInternalServerError)})
		return
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func toAssignmentResponse(a *application.Assignment) assignmentResponse {
	return assignmentResponse{
		ID:               a.ID,
		IncidentID:       a.IncidentID,
		ResourceID:       a.ResourceID,
		ResourceAgencyID: a.ResourceAgencyID,
		OperatorID:       a.OperatorID,
		Status:           a.Status,
		ETA:              a.ETA,
		RequestedBy:      a.RequestedBy,
		RequestedAt:      a.RequestedAt,
		RespondedBy:      a.RespondedBy,
		RespondedAt:      a.RespondedAt,
		EndedAt:          a.EndedAt,
	}
}

func toAssignmentListResponse(assignments []*application.Assignment) assignmentListResponse {
	response := assignmentListResponse{Assignments: make([]assignmentResponse, 0, len(assignments))}
	for _, a := range assignments {
		response.Assignments = append(response.Assignments, toAssignmentResponse(a))
	}
	return response
}
