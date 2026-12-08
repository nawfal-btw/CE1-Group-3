package http

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
	"log/slog"
)

type AgencyHandler struct {
	agencyService *application.AgencyService
	logger        *slog.Logger
	tracer        trace.Tracer
}

type agencyResponse struct {
	ID          uuid.UUID                 `json:"id"`
	Name        string                    `json:"name"`
	Description *string                   `json:"description"`
	AgencyType  string                    `json:"agencyType"`
	Coalitions  []agencyCoalitionResponse `json:"coalitions"`
}

type agencyCoalitionResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type agencyListResponse struct {
	Agencies   []agencyResponse `json:"agencies"`
	NextCursor *string          `json:"nextCursor"`
}

func NewAgencyHandler(agencyService *application.AgencyService, logger *slog.Logger, tracer trace.Tracer) *AgencyHandler {
	return &AgencyHandler{agencyService: agencyService, logger: logger.With("layer", "transport"), tracer: tracer}
}

func (h AgencyHandler) listVisibleAgencies(w http.ResponseWriter, r *http.Request) {
	identity, ok := agencyIdentity(w, r)
	if !ok {
		return
	}
	command, err := agencyListCommand(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := h.agencyService.ListAgencies(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	response := agencyListResponse{Agencies: make([]agencyResponse, len(result.Agencies)), NextCursor: result.NextCursor}
	for i, agency := range result.Agencies {
		response.Agencies[i] = toAgencyResponse(agency)
	}
	writeJSON(w, http.StatusOK, response)
}

func (h AgencyHandler) getOperationalAgency(w http.ResponseWriter, r *http.Request) {
	identity, ok := agencyIdentity(w, r)
	if !ok {
		return
	}
	id, err := pathUUID(r, "agencyId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := h.agencyService.GetAgency(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAgencyResponse(*result))
}

func (h AgencyHandler) listAgencyResources(w http.ResponseWriter, r *http.Request) {
	identity, ok := agencyIdentity(w, r)
	if !ok {
		return
	}
	id, err := pathUUID(r, "agencyId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command, err := toListResourcesCommand(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := h.agencyService.ListAgencyResources(r.Context(), identity, id, command)
	if err != nil {
		writeError(w, err)
		return
	}
	resources := make([]resourceResponse, len(result.Resources))
	for i, resource := range result.Resources {
		resources[i] = toResourceResponse(&resource)
	}
	writeJSON(w, http.StatusOK, resourceListResponse{Resources: resources, NextCursor: result.NextCursor})
}

func (h AgencyHandler) listAgencyOperators(w http.ResponseWriter, r *http.Request) {
	identity, ok := agencyIdentity(w, r)
	if !ok {
		return
	}
	id, err := pathUUID(r, "agencyId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	limit, cursor, err := agencyPagination(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := h.agencyService.ListAgencyOperators(r.Context(), identity, id, limit, cursor)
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

func agencyIdentity(w http.ResponseWriter, r *http.Request) (support.Identity, bool) {
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "authenticated identity missing from request context"})
	}
	return identity, ok
}

func agencyListCommand(r *http.Request) (application.ListAgenciesCommand, error) {
	limit, cursor, err := agencyPagination(r)
	if err != nil {
		return application.ListAgenciesCommand{}, err
	}
	command := application.ListAgenciesCommand{Limit: limit, Cursor: cursor}
	if value := r.URL.Query().Get("coalitionId"); value != "" {
		id, err := uuid.Parse(value)
		if err != nil {
			return application.ListAgenciesCommand{}, errors.New("coalitionId must be a UUID")
		}
		command.CoalitionID = &id
	}
	if value := r.URL.Query().Get("agency_type"); value != "" {
		command.AgencyType = &value
	}
	return command, nil
}

func agencyPagination(r *http.Request) (int, *string, error) {
	limit := 50
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return 0, nil, errors.New("limit must be an integer")
		}
		limit = parsed
	}
	if limit < 1 || limit > 100 {
		return 0, nil, errors.New("limit must be between 1 and 100")
	}
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		return limit, &cursor, nil
	}
	return limit, nil, nil
}

func toAgencyResponse(agency application.AgencyResult) agencyResponse {
	response := agencyResponse{ID: agency.ID, Name: agency.Name, Description: agency.Description, AgencyType: agency.AgencyType, Coalitions: make([]agencyCoalitionResponse, len(agency.Coalitions))}
	for i, coalition := range agency.Coalitions {
		response.Coalitions[i] = agencyCoalitionResponse{ID: coalition.CoalitionID, Name: coalition.CoalitionName}
	}
	return response
}
