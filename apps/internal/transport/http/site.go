package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type SiteAdminHandler struct {
	siteService *application.SiteService
	logger      *slog.Logger
	tracer      trace.Tracer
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

func NewSiteAdminHandler(service *application.SiteService, logger *slog.Logger, tracer trace.Tracer) *SiteAdminHandler {
	return &SiteAdminHandler{
		siteService: service,
		logger: logger.With(
			"layer", "transport",
			"scope", "site-admin",
		),
		tracer: tracer,
	}
}

func (h SiteAdminHandler) getAgencyProfile(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
	agency, err := h.siteService.GetAgencyProfile(r.Context(), identity)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAgencyResponse(*agency))
}
func (h SiteAdminHandler) patchAgencyProfile(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
	request, err := decodeJSON[patchAgencyRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.PatchAgencyCommand{
		Name:        toAppOpt(request.Name),
		Description: toAppOpt(request.Description),
		AgencyType:  toAppOpt(request.AgencyType),
	}
	agency, err := h.siteService.PatchAgencyProfile(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toAgencyResponse(*agency))
}

func (h SiteAdminHandler) listResources(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
	limit, cursor, archived, err := siteListQuery(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.ListSiteResourcesCommand{
		IncludeArchived: archived,
		Limit:           limit,
		Cursor:          cursor,
	}
	result, err := h.siteService.ListResources(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	resources := make([]resourceResponse, len(result.Resources))
	for i := range result.Resources {
		resources[i] = toResourceResponse(&result.Resources[i])
	}
	writeJSON(w, http.StatusOK, resourceListResponse{Resources: resources, NextCursor: result.NextCursor})
}
func (h SiteAdminHandler) createResource(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
		DisplayName:   toAppOpt(request.Name),
		CanonicalType: toAppOpt(request.Type),
		IsOperational: toAppOpt(request.IsOperational),
		Attributes:    toAppOpt(request.Attributes),
	}
	resource, err := h.siteService.PatchResource(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) setResourceOperationalStatus(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
	limit, cursor, archived, err := siteListQuery(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	command := application.ListSiteOperatorsCommand{
		IncludeArchived: archived,
		Limit:           limit,
		Cursor:          cursor,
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
	writeJSON(w, http.StatusOK, operatorListResponse{Operators: operators, NextCursor: result.NextCursor})
}
func (h SiteAdminHandler) createOperator(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	writeJSON(w, http.StatusCreated, toOperatorResponse(*operator))
}
func (h SiteAdminHandler) getOperator(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	writeJSON(w, http.StatusOK, toOperatorResponse(*operator))
}
func (h SiteAdminHandler) patchOperator(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
		Name: toAppOpt(request.Name),
	}
	operator, err := h.siteService.PatchOperator(r.Context(), identity, command)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(*operator))
}
func (h SiteAdminHandler) archiveOperator(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	writeJSON(w, http.StatusOK, toOperatorResponse(*operator))
}
func (h SiteAdminHandler) restoreOperator(w http.ResponseWriter, r *http.Request) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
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
	writeJSON(w, http.StatusOK, toOperatorResponse(*operator))
}
func siteIdentity(w http.ResponseWriter, r *http.Request) (support.Identity, bool) {
	identity, ok := support.IdentityFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "authenticated identity missing from request context"})
	}
	return identity, ok
}
func siteListQuery(r *http.Request) (int, *string, bool, error) {
	limit, cursor, err := agencyPagination(r)
	if err != nil {
		return 0, nil, false, err
	}
	raw := r.URL.Query().Get("includeArchived")
	if raw == "" {
		return limit, cursor, false, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return 0, nil, false, errors.New("includeArchived must be a boolean")
	}
	return limit, cursor, value, nil
}
