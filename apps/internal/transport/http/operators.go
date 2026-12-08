package http

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
	"log/slog"
)

type OperatorHandler struct {
	operatorService *application.OperatorService
	logger          *slog.Logger
	tracer          trace.Tracer
}

type operatorResponse struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	AgencyID     uuid.UUID `json:"agencyId"`
	Availability string    `json:"availability"`
}

type operatorListResponse struct {
	Operators  []operatorResponse `json:"operators"`
	NextCursor *string            `json:"nextCursor"`
}

func NewOperatorHandler(operatorService *application.OperatorService, logger *slog.Logger, tracer trace.Tracer) *OperatorHandler {
	return &OperatorHandler{operatorService: operatorService, logger: logger.With("layer", "transport"), tracer: tracer}
}

func (h OperatorHandler) listVisibleOperators(w http.ResponseWriter, r *http.Request) {
	identity, ok := operatorIdentity(w, r)
	if !ok {
		return
	}
	command, err := operatorListCommand(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := h.operatorService.ListOperators(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	response := operatorListResponse{Operators: make([]operatorResponse, len(result.Operators)), NextCursor: result.NextCursor}
	for i, operator := range result.Operators {
		response.Operators[i] = toOperatorResponse(operator)
	}
	writeJSON(w, http.StatusOK, response)
}

func (h OperatorHandler) getOperationalOperator(w http.ResponseWriter, r *http.Request) {
	identity, ok := operatorIdentity(w, r)
	if !ok {
		return
	}
	id, err := pathUUID(r, "operatorId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	operator, err := h.operatorService.GetOperator(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(*operator))
}

func (h OperatorHandler) getActiveAssignment(w http.ResponseWriter, r *http.Request) {
	identity, ok := operatorIdentity(w, r)
	if !ok {
		return
	}
	id, err := pathUUID(r, "operatorId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	assignment, err := h.operatorService.GetActiveAssignment(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssignmentResponse(assignment))
}

func operatorListCommand(r *http.Request) (application.ListOperatorsCommand, error) {
	limit, cursor, err := agencyPagination(r)
	if err != nil {
		return application.ListOperatorsCommand{}, err
	}
	command := application.ListOperatorsCommand{Roles: queryValues(r.URL.Query()["role"]), Limit: limit, Cursor: cursor}
	if value := r.URL.Query().Get("agencyId"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil {
			return application.ListOperatorsCommand{}, errors.New("agencyId must be a UUID")
		}
		command.AgencyID = &id
	}
	if value := r.URL.Query().Get("availability"); value != "" {
		command.Availability = &value
	}
	return command, nil
}

func operatorIdentity(w http.ResponseWriter, r *http.Request) (support.Identity, bool) {
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "authenticated identity missing from request context"})
	}
	return identity, ok
}

func toOperatorResponse(operator application.OperatorResult) operatorResponse {
	return operatorResponse{ID: operator.ID, Name: operator.Name, Role: operator.Role, AgencyID: operator.AgencyID, Availability: operator.Availability}
}
