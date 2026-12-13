package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
)

type SiteAdminHandler struct {
	siteService *application.SiteService
}
type agencyResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	AgencyType  string    `json:"agencyType"`
}
type operatorResponse struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	AgencyID     uuid.UUID `json:"agencyId"`
	Availability string    `json:"availability"`
}
type operatorListResponse struct {
	Operators []operatorResponse `json:"operators"`
}

func toAgencyResponse(agency *domain.Agency) agencyResponse {
	return agencyResponse{ID: agency.ID, Name: agency.Name, Description: agency.Description, AgencyType: agency.AgencyType}
}
func toOperatorResponse(operator *domain.Operator) operatorResponse {
	availability := "unavailable"
	if operator.IsAvailable {
		availability = "available"
	}
	return operatorResponse{ID: operator.ID, Name: operator.Name, Role: operator.Role, AgencyID: operator.AgencyID, Availability: availability}
}

type createResourceRequest struct {
	Name          string          `json:"displayName"`
	Type          string          `json:"canonicalType"`
	IsOperational bool            `json:"isOperational"`
	Attributes    json.RawMessage `json:"attributes"`
}
type patchResourceRequest struct {
	Name          Option[string]          `json:"displayName"`
	Type          Option[string]          `json:"canonicalType"`
	IsOperational Option[bool]            `json:"isOperational"`
	Attributes    Option[json.RawMessage] `json:"attributes"`
}
type setResourceOperationalStatusRequest struct {
	IsOperational bool `json:"isOperational"`
}
type patchAgencyRequest struct {
	Name        Option[string] `json:"name"`
	Description Option[string] `json:"description"`
	AgencyType  Option[string] `json:"agencyType"`
}
type createOperatorRequest struct {
	Username string `json:"username"`
	PIN      string `json:"pin"`
	Name     string `json:"name"`
	Role     string `json:"role"`
}
type patchOperatorRequest struct {
	Name Option[string] `json:"name"`
}

func NewSiteAdminHandler(service *application.SiteService) *SiteAdminHandler {
	return &SiteAdminHandler{siteService: service}
}

func (h SiteAdminHandler) getAgencyProfile(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	agency, err := h.siteService.GetAgencyProfile(r.Context(), identity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAgencyResponse(agency))
}
func (h SiteAdminHandler) patchAgencyProfile(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	request, err := decodeJSON[patchAgencyRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.PatchAgencyCommand{
		Name:        toDomainPatch(request.Name),
		Description: toDomainPatch(request.Description),
		AgencyType:  toDomainPatch(request.AgencyType),
	}
	agency, err := h.siteService.PatchAgencyProfile(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAgencyResponse(agency))
}

func (h SiteAdminHandler) listResources(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	archived, err := siteListQuery(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.ListSiteResourcesCommand{
		IncludeArchived: archived,
	}
	result, err := h.siteService.ListResources(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	resources := make([]resourceResponse, len(result.Resources))
	for i := range result.Resources {
		resources[i] = toResourceResponse(result.Resources[i])
	}
	writeJSON(w, http.StatusOK, resourceListResponse{Resources: resources})
}
func (h SiteAdminHandler) createResource(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	request, err := decodeJSON[createResourceRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.CreateResourceCommand{
		DisplayName:   request.Name,
		CanonicalType: request.Type,
		IsOperational: request.IsOperational,
		Attributes:    request.Attributes,
	}
	resource, err := h.siteService.CreateResource(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toResourceResponse(resource))
}
func (h SiteAdminHandler) getResource(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := h.siteService.GetResource(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) patchResource(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	request, err := decodeJSON[patchResourceRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.PatchResourceCommand{
		ID:            id,
		DisplayName:   toDomainPatch(request.Name),
		CanonicalType: toDomainPatch(request.Type),
		IsOperational: toDomainPatch(request.IsOperational),
		Attributes:    toDomainPatch(request.Attributes),
	}
	resource, err := h.siteService.PatchResource(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) setResourceOperationalStatus(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	request, err := decodeJSON[setResourceOperationalStatusRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.SetResourceOperationalStatusCommand{
		ID:            id,
		IsOperational: request.IsOperational,
	}
	resource, err := h.siteService.SetResourceOperationalStatus(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) archiveResource(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	resourceID, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := h.siteService.ArchiveResource(r.Context(), identity, resourceID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) restoreResource(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	resourceID, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := h.siteService.RestoreResource(r.Context(), identity, resourceID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}

func (h SiteAdminHandler) listOperators(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	archived, err := siteListQuery(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.ListSiteOperatorsCommand{
		IncludeArchived: archived,
	}
	result, err := h.siteService.ListOperators(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	operators := make([]operatorResponse, len(result.Operators))
	for i := range result.Operators {
		operators[i] = toOperatorResponse(result.Operators[i])
	}
	writeJSON(w, http.StatusOK, operatorListResponse{Operators: operators})
}
func (h SiteAdminHandler) createOperator(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	request, err := decodeJSON[createOperatorRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.CreateOperatorCommand{
		Username: request.Username,
		PIN:      request.PIN,
		Name:     request.Name,
		Role:     request.Role,
	}
	operator, err := h.siteService.CreateOperator(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toOperatorResponse(operator))
}
func (h SiteAdminHandler) getOperator(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "operatorId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	operator, err := h.siteService.GetOperator(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(operator))
}
func (h SiteAdminHandler) patchOperator(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "operatorId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	request, err := decodeJSON[patchOperatorRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.PatchOperatorCommand{
		ID:   id,
		Name: toDomainPatch(request.Name),
	}
	operator, err := h.siteService.PatchOperator(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(operator))
}
func (h SiteAdminHandler) archiveOperator(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	operatorID, err := pathUUID(r, "operatorId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	operator, err := h.siteService.ArchiveOperator(r.Context(), identity, operatorID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(operator))
}
func (h SiteAdminHandler) restoreOperator(w http.ResponseWriter, r *http.Request) {
	identity := endpointIdentity(r)
	operatorID, err := pathUUID(r, "operatorId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	operator, err := h.siteService.RestoreOperator(r.Context(), identity, operatorID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(operator))
}
func siteListQuery(r *http.Request) (bool, error) {
	raw := r.URL.Query().Get("includeArchived")
	if raw == "" {
		return false, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, errors.New("includeArchived must be a boolean")
	}
	return value, nil
}
