// This file exposes resource assignment actions over HTTP. It converts inputs to application
// commands and maps their outcomes to HTTP responses without bypassing dispatch rules.
package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type AssignmentHandler struct {
	assignmentService *application.AssignmentService
	logger            *slog.Logger
	tracer            trace.Tracer
}

type listAssignmentsRequest struct {
	paginationRequest
	IncidentID *uuid.UUID `json:"incidentId"`
	ResourceID *uuid.UUID `json:"resourceId"`
	Statuses   []string   `json:"status"`
	AgencyID   *uuid.UUID `json:"agencyId"`
}

type listIncidentAssignmentsRequest struct {
	paginationRequest
	Statuses []string `json:"status"`
}

type listAssignmentCrewRequest struct {
	paginationRequest
}

// addCrewMemberRequest identifies the responder added to an accepted assignment's active crew.
type addCrewMemberRequest struct {
	UserID uuid.UUID `json:"userId"`
}

// requestAssignmentRequest identifies the staffed vehicle resource requested for an incident.
type requestAssignmentRequest struct {
	ResourceID  uuid.UUID      `json:"resourceId"`
	RequestNote Option[string] `json:"requestNote"`
}

// acceptAssignmentRequest allows the accepting responder to provide an optional ETA.
type acceptAssignmentRequest struct {
	ETA *time.Time `json:"eta"`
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

type assignmentResponse struct {
	ID                uuid.UUID  `json:"id"`
	IncidentID        uuid.UUID  `json:"incidentId"`
	ResourceID        uuid.UUID  `json:"resourceId"`
	ResourceAgencyID  uuid.UUID  `json:"resourceAgencyId"`
	Status            string     `json:"status"`
	RequestedByUserID uuid.UUID  `json:"requestedByUserId"`
	RequestedAtUTC    time.Time  `json:"requestedAtUtc"`
	AcceptedByUserID  *uuid.UUID `json:"acceptedByUserId"`
	AcceptedAtUTC     *time.Time `json:"acceptedAtUtc"`
	RejectedByUserID  *uuid.UUID `json:"rejectedByUserId"`
	RejectedAtUTC     *time.Time `json:"rejectedAtUtc"`
	CancelledByUserID *uuid.UUID `json:"cancelledByUserId"`
	CancelledAtUTC    *time.Time `json:"cancelledAtUtc"`
	CompletedByUserID *uuid.UUID `json:"completedByUserId"`
	CompletedAtUTC    *time.Time `json:"completedAtUtc"`
	FreedByUserID     *uuid.UUID `json:"freedByUserId"`
	FreedAtUTC        *time.Time `json:"freedAtUtc"`
	ETAUTC            *time.Time `json:"etaUtc"`
	RequestNote       *string    `json:"requestNote"`
}

type assignmentListResponse struct {
	Assignments []assignmentResponse `json:"assignments"`
	NextCursor  *string              `json:"nextCursor"`
}

// assignmentCrewMemberResponse represents one crew-membership record, including a historical
// removal when the member is no longer active.
type assignmentCrewMemberResponse struct {
	UserID          uuid.UUID  `json:"userId"`
	AddedByUserID   uuid.UUID  `json:"addedByUserId"`
	JoinedAtUTC     time.Time  `json:"joinedAtUtc"`
	LeftAtUTC       *time.Time `json:"leftAtUtc"`
	RemovedByUserID *uuid.UUID `json:"removedByUserId"`
}

type assignmentCrewListResponse struct {
	Crew       []assignmentCrewMemberResponse `json:"crew"`
	NextCursor *string                        `json:"nextCursor"`
}

// errBadRequest marks errors caused by a malformed request (bad UUID in the URL, bad JSON).
var errBadRequest = errors.New("bad request")

func (h AssignmentHandler) requestAssignment(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.RequestAssignment")
	if !ok {
		return
	}
	incidentID, err := assignmentPathUUID(r, "incidentID")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	request, err := decodeAssignmentJSON[requestAssignmentRequest](r)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	assignment, err := h.assignmentService.RequestAssignment(ctx, identity, application.RequestAssignmentCommand{
		IncidentID: incidentID, ResourceID: request.ResourceID, RequestNote: toAppOpt(request.RequestNote),
	})
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) getAssignment(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.GetAssignment")
	if !ok {
		return
	}
	id, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	assignment, err := h.assignmentService.GetAssignment(ctx, identity, id)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) acceptAssignment(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.AcceptAssignment")
	if !ok {
		return
	}
	id, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	request, err := decodeAssignmentJSON[acceptAssignmentRequest](r)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	assignment, err := h.assignmentService.AcceptAssignment(ctx, identity, application.AcceptAssignmentCommand{AssignmentID: id, ETA: request.ETA})
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) rejectAssignment(w http.ResponseWriter, r *http.Request) {
	h.transitionAssignment(w, r, "transport.RejectAssignment", func(ctx context.Context, identity support.Identity, id uuid.UUID) (*application.AssignmentResult, error) {
		return h.assignmentService.RejectAssignment(ctx, identity, application.RejectAssignmentCommand{AssignmentID: id})
	})
}

func (h AssignmentHandler) cancelAssignment(w http.ResponseWriter, r *http.Request) {
	h.transitionAssignment(w, r, "transport.CancelAssignment", func(ctx context.Context, identity support.Identity, id uuid.UUID) (*application.AssignmentResult, error) {
		return h.assignmentService.CancelAssignment(ctx, identity, application.CancelAssignmentCommand{AssignmentID: id})
	})
}

func (h AssignmentHandler) completeAssignment(w http.ResponseWriter, r *http.Request) {
	h.transitionAssignment(w, r, "transport.CompleteAssignment", func(ctx context.Context, identity support.Identity, id uuid.UUID) (*application.AssignmentResult, error) {
		return h.assignmentService.CompleteAssignment(ctx, identity, application.CompleteAssignmentCommand{AssignmentID: id})
	})
}

func (h AssignmentHandler) listAssignments(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.ListAssignments")
	if !ok {
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	result, err := h.assignmentService.ListAssignments(ctx, identity, command)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentListResponse(result))
}

func (h AssignmentHandler) listIncidentAssignments(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.ListIncidentAssignments")
	if !ok {
		return
	}
	incidentID, err := assignmentPathUUID(r, "incidentID")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	command.IncidentID = &incidentID
	result, err := h.assignmentService.ListAssignments(ctx, identity, command)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentListResponse(result))
}

func (h AssignmentHandler) listResourceAssignments(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.ListResourceAssignments")
	if !ok {
		return
	}
	resourceID, err := assignmentPathUUID(r, "resourceId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	command.ResourceID = &resourceID
	result, err := h.assignmentService.ListAssignments(ctx, identity, command)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentListResponse(result))
}

func (h AssignmentHandler) listOperatorAssignments(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.ListOperatorAssignments")
	if !ok {
		return
	}
	operatorID, err := assignmentPathUUID(r, "operatorId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	command.OperatorID = &operatorID
	result, err := h.assignmentService.ListAssignments(ctx, identity, command)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentListResponse(result))
}

func (h AssignmentHandler) listAssignmentCrew(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.ListAssignmentCrew")
	if !ok {
		return
	}
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	limit, cursor, err := assignmentPagination(r)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	result, err := h.assignmentService.ListAssignmentCrew(ctx, identity, application.ListAssignmentCrewCommand{AssignmentID: assignmentID, Limit: limit, Cursor: cursor})
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentCrewListResponse(result))
}

func (h AssignmentHandler) addAssignmentCrewMember(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.AddAssignmentCrewMember")
	if !ok {
		return
	}
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	request, err := decodeAssignmentJSON[addCrewMemberRequest](r)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	member, err := h.assignmentService.AddAssignmentCrewMember(ctx, identity, application.AddAssignmentCrewMemberCommand{AssignmentID: assignmentID, UserID: request.UserID})
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAssignmentCrewMemberResponse(member))
}

func (h AssignmentHandler) removeAssignmentCrewMember(w http.ResponseWriter, r *http.Request) {
	ctx, identity, ok := h.assignmentRequest(w, r, "transport.RemoveAssignmentCrewMember")
	if !ok {
		return
	}
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	userID, err := assignmentPathUUID(r, "userId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	member, err := h.assignmentService.RemoveAssignmentCrewMember(ctx, identity, application.RemoveAssignmentCrewMemberCommand{AssignmentID: assignmentID, UserID: userID})
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentCrewMemberResponse(member))
}

type transitionAssignment func(context.Context, support.Identity, uuid.UUID) (*application.AssignmentResult, error)

func (h AssignmentHandler) transitionAssignment(w http.ResponseWriter, r *http.Request, spanName string, transition transitionAssignment) {
	ctx, identity, ok := h.assignmentRequest(w, r, spanName)
	if !ok {
		return
	}
	id, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	assignment, err := transition(ctx, identity, id)
	if err != nil {
		writeAssignmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) assignmentRequest(w http.ResponseWriter, r *http.Request, _ string) (context.Context, support.Identity, bool) {
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		err := errors.New("authenticated identity missing from request context")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return nil, support.Identity{}, false
	}
	return r.Context(), identity, true
}

func toAssignmentResponse(a *application.Assignment) assignmentResponse {
	return assignmentResponse{
		ID:                a.ID,
		IncidentID:        a.IncidentID,
		ResourceID:        a.ResourceID,
		ResourceAgencyID:  a.ResourceAgencyID,
		Status:            a.Status,
		RequestedByUserID: a.RequestedByUserID,
		RequestedAtUTC:    a.RequestedAtUTC,
		AcceptedByUserID:  a.AcceptedByUserID,
		AcceptedAtUTC:     a.AcceptedAtUTC,
		RejectedByUserID:  a.RejectedByUserID,
		RejectedAtUTC:     a.RejectedAtUTC,
		CancelledByUserID: a.CancelledByUserID,
		CancelledAtUTC:    a.CancelledAtUTC,
		CompletedByUserID: a.CompletedByUserID,
		CompletedAtUTC:    a.CompletedAtUTC,
		FreedByUserID:     a.FreedByUserID,
		FreedAtUTC:        a.FreedAtUTC,
		ETAUTC:            a.ETAUTC,
		RequestNote:       a.RequestNote,
	}
}

func toAssignmentListResponse(result *application.ListAssignmentsResult) assignmentListResponse {
	response := assignmentListResponse{Assignments: make([]assignmentResponse, 0, len(result.Assignments)), NextCursor: result.NextCursor}
	for i := range result.Assignments {
		response.Assignments = append(response.Assignments, toAssignmentResponse(&result.Assignments[i]))
	}
	return response
}

func toAssignmentCrewMemberResponse(member *application.AssignmentCrewMemberResult) assignmentCrewMemberResponse {
	return assignmentCrewMemberResponse{
		UserID: member.UserID, AddedByUserID: member.AddedByUserID, JoinedAtUTC: member.JoinedAtUTC,
		LeftAtUTC: member.LeftAtUTC, RemovedByUserID: member.RemovedByUserID,
	}
}

func toAssignmentCrewListResponse(result *application.ListAssignmentCrewResult) assignmentCrewListResponse {
	response := assignmentCrewListResponse{Crew: make([]assignmentCrewMemberResponse, 0, len(result.Crew)), NextCursor: result.NextCursor}
	for i := range result.Crew {
		response.Crew = append(response.Crew, toAssignmentCrewMemberResponse(&result.Crew[i]))
	}
	return response
}

func assignmentListCommand(r *http.Request) (application.ListAssignmentsCommand, error) {
	limit, cursor, err := assignmentPagination(r)
	if err != nil {
		return application.ListAssignmentsCommand{}, err
	}
	query := r.URL.Query()
	command := application.ListAssignmentsCommand{Statuses: queryValues(query["status"]), Limit: limit, Cursor: cursor}
	if len(command.Statuses) == 0 {
		command.Statuses = []string{"requested", "accepted"}
	}
	for key, target := range map[string]**uuid.UUID{
		"incidentId": &command.IncidentID,
		"resourceId": &command.ResourceID,
		"agencyId":   &command.AgencyID,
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

func assignmentPagination(r *http.Request) (int, *string, error) {
	limit := 50
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			return 0, nil, fmt.Errorf("%w: limit must be an integer", errBadRequest)
		}
		limit = parsed
	}
	if limit < 1 || limit > 100 {
		return 0, nil, fmt.Errorf("%w: limit must be between 1 and 100", errBadRequest)
	}
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		return limit, &cursor, nil
	}
	return limit, nil, nil
}

func assignmentPathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := pathUUID(r, name)
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return id, nil
}

func decodeAssignmentJSON[T any](r *http.Request) (T, error) {
	request, err := decodeJSON[T](r)
	if err != nil {
		return request, fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return request, nil
}

func writeAssignmentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errBadRequest):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, domain.ErrInvalidAssignmentState):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeError(w, err)
	}
}
