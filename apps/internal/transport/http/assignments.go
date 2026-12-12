// This file exposes resource assignment actions over HTTP. It converts inputs to application
// commands and maps their outcomes to HTTP responses without bypassing dispatch rules.
package http

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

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
type addCrewMemberRequest struct {
	UserID uuid.UUID `json:"userId"`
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

func (h AssignmentHandler) requestAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	incidentID, err := assignmentPathUUID(r, "incidentID")
	if err != nil {
		writeError(w, err)
		return
	}
	request, err := decodeAssignmentJSON[requestAssignmentRequest](r)
	if err != nil {
		writeError(w, err)
		return
	}
	command := application.RequestAssignmentCommand{
		IncidentID: incidentID, ResourceID: request.ResourceID, RequestNote: toAppOpt(request.RequestNote),
	}
	assignment, err := h.assignmentService.RequestAssignment(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) getAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	id, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	assignment, err := h.assignmentService.GetAssignment(ctx, identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) acceptAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	id, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	command := application.AcceptAssignmentCommand{AssignmentID: id}
	assignment, err := h.assignmentService.AcceptAssignment(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) rejectAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	command := application.RejectAssignmentCommand{AssignmentID: assignmentID}
	assignment, err := h.assignmentService.RejectAssignment(
		ctx,
		identity,
		command,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) cancelAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	command := application.CancelAssignmentCommand{AssignmentID: assignmentID}
	assignment, err := h.assignmentService.CancelAssignment(
		ctx,
		identity,
		command,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) completeAssignment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	command := application.CompleteAssignmentCommand{AssignmentID: assignmentID}
	assignment, err := h.assignmentService.CompleteAssignment(
		ctx,
		identity,
		command,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func (h AssignmentHandler) listAssignments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	command, err := assignmentListCommand(r)
	if err != nil {
		writeError(w, err)
		return
	}
	result, err := h.assignmentService.ListAssignments(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentListResponse(result))
}

func (h AssignmentHandler) listIncidentAssignments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	incidentID, err := assignmentPathUUID(r, "incidentID")
	if err != nil {
		writeError(w, err)
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeError(w, err)
		return
	}
	command.IncidentID = &incidentID
	result, err := h.assignmentService.ListAssignments(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentListResponse(result))
}

func (h AssignmentHandler) listResourceAssignments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	resourceID, err := assignmentPathUUID(r, "resourceId")
	if err != nil {
		writeError(w, err)
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeError(w, err)
		return
	}
	command.ResourceID = &resourceID
	result, err := h.assignmentService.ListAssignments(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentListResponse(result))
}

func (h AssignmentHandler) listOperatorAssignments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	operatorID, err := assignmentPathUUID(r, "operatorId")
	if err != nil {
		writeError(w, err)
		return
	}
	command, err := assignmentListCommand(r)
	if err != nil {
		writeError(w, err)
		return
	}
	command.OperatorID = &operatorID
	result, err := h.assignmentService.ListAssignments(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentListResponse(result))
}

func (h AssignmentHandler) listAssignmentCrew(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	limit, cursor, err := assignmentPagination(r)
	if err != nil {
		writeError(w, err)
		return
	}
	command := application.ListAssignmentCrewCommand{
		AssignmentID: assignmentID,
		Limit:        limit,
		Cursor:       cursor,
	}
	result, err := h.assignmentService.ListAssignmentCrew(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentCrewListResponse(result))
}

func (h AssignmentHandler) addAssignmentCrewMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	request, err := decodeAssignmentJSON[addCrewMemberRequest](r)
	if err != nil {
		writeError(w, err)
		return
	}
	command := application.AddAssignmentCrewMemberCommand{
		AssignmentID: assignmentID,
		UserID:       request.UserID,
	}
	member, err := h.assignmentService.AddAssignmentCrewMember(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAssignmentCrewMemberResponse(member))
}

func (h AssignmentHandler) removeAssignmentCrewMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity, _ := support.IdentityFromContext(ctx)
	assignmentID, err := assignmentPathUUID(r, "assignmentId")
	if err != nil {
		writeError(w, err)
		return
	}
	userID, err := assignmentPathUUID(r, "userId")
	if err != nil {
		writeError(w, err)
		return
	}
	command := application.RemoveAssignmentCrewMemberCommand{
		AssignmentID: assignmentID,
		UserID:       userID,
	}
	member, err := h.assignmentService.RemoveAssignmentCrewMember(ctx, identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentCrewMemberResponse(member))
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
