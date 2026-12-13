package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"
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
	TailscaleNodeID *string         `json:"tailscaleNodeId"`
	Name            string          `json:"displayName"`
	Type            string          `json:"canonicalType"`
	IsOperational   bool            `json:"isOperational"`
	Attributes      json.RawMessage `json:"attributes"`
}
type patchResourceRequest struct {
	TailscaleNodeID Option[string]          `json:"tailscaleNodeId"`
	Name            Option[string]          `json:"displayName"`
	Type            Option[string]          `json:"canonicalType"`
	IsOperational   Option[bool]            `json:"isOperational"`
	Attributes      Option[json.RawMessage] `json:"attributes"`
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
	Email     string `json:"email"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Username  string `json:"username"`
	Role      string `json:"role"`
}
type patchOperatorRequest struct {
	Name Option[string] `json:"name"`
}

func NewSiteAdminHandler(service *application.SiteService, logger *slog.Logger, tracer trace.Tracer) *SiteAdminHandler {
	return &SiteAdminHandler{siteService: service, logger: logger.With("layer", "transport", "scope", "site-admin"), tracer: tracer}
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
	agency, err := h.siteService.PatchAgencyProfile(r.Context(), identity, application.PatchAgencyCommand{Name: toAppOpt(request.Name), Description: toAppOpt(request.Description), AgencyType: toAppOpt(request.AgencyType)})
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
	result, err := h.siteService.ListResources(r.Context(), identity, application.ListSiteResourcesCommand{IncludeArchived: archived, Limit: limit, Cursor: cursor})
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
	resource, err := h.siteService.CreateResource(r.Context(), identity, application.CreateResourceCommand{DisplayName: request.Name, CanonicalType: request.Type, IsOperational: request.IsOperational, Attributes: request.Attributes, TailscaleNodeID: request.TailscaleNodeID})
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
	resource, err := h.siteService.PatchResource(r.Context(), identity, application.PatchResourceCommand{ID: id, DisplayName: toAppOpt(request.Name), CanonicalType: toAppOpt(request.Type), IsOperational: toAppOpt(request.IsOperational), Attributes: toAppOpt(request.Attributes), TailscaleNodeID: toAppOpt(request.TailscaleNodeID)})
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
	resource, err := h.siteService.SetResourceOperationalStatus(r.Context(), identity, application.SetResourceOperationalStatusCommand{ID: id, IsOperational: request.IsOperational})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) archiveResource(w http.ResponseWriter, r *http.Request) {
	h.resourceArchiveOperation(w, r, h.siteService.ArchiveResource)
}
func (h SiteAdminHandler) restoreResource(w http.ResponseWriter, r *http.Request) {
	h.resourceArchiveOperation(w, r, h.siteService.RestoreResource)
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
	result, err := h.siteService.ListOperators(r.Context(), identity, application.ListSiteOperatorsCommand{IncludeArchived: archived, Limit: limit, Cursor: cursor})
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
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
	request, err := decodeJSON[createOperatorRequest](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	operator, err := h.siteService.CreateOperator(r.Context(), identity, application.CreateOperatorCommand{Username: request.Username, Role: request.Role, Email: request.Email, FirstName: request.FirstName, LastName: request.LastName})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		operatorResponse
		Username        string `json:"username"`
		InitialPassword string `json:"initialPassword"`
		EnrollmentPath  string `json:"enrollmentPath"`
	}{toOperatorResponse(operator.OperatorResult), operator.Username, operator.InitialPassword, "/auth/enroll"})
}

func (h SiteAdminHandler) passkeys(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
	id, err := pathUUID(r, "operatorId")
	if err != nil {
		authError(w, http.StatusBadRequest)
		return
	}
	result, err := h.siteService.Passkeys(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
func (h SiteAdminHandler) passkeyOperation(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		identity, ok := siteIdentity(w, r)
		if !ok {
			return
		}
		id, err := pathUUID(r, "operatorId")
		if err != nil {
			authError(w, http.StatusBadRequest)
			return
		}
		password, err := h.siteService.ManagePasskeys(r.Context(), identity, id, action, r.PathValue("credentialId"))
		if err != nil {
			writeError(w, err)
			return
		}
		if action == "reset" {
			writeJSON(w, http.StatusOK, map[string]string{"initialPassword": password})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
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
	operator, err := h.siteService.PatchOperator(r.Context(), identity, application.PatchOperatorCommand{ID: id, Name: toAppOpt(request.Name)})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(*operator))
}
func (h SiteAdminHandler) archiveOperator(w http.ResponseWriter, r *http.Request) {
	h.operatorArchiveOperation(w, r, h.siteService.ArchiveOperator)
}
func (h SiteAdminHandler) restoreOperator(w http.ResponseWriter, r *http.Request) {
	h.operatorArchiveOperation(w, r, h.siteService.RestoreOperator)
}

func (h SiteAdminHandler) resourceArchiveOperation(w http.ResponseWriter, r *http.Request, operation func(context.Context, support.Identity, uuid.UUID) (*application.ResourceResult, error)) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := operation(r.Context(), identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) operatorArchiveOperation(w http.ResponseWriter, r *http.Request, operation func(context.Context, support.Identity, uuid.UUID) (*application.OperatorResult, error)) {
	identity, ok := siteIdentity(w, r)
	if !ok {
		return
	}
	id, err := pathUUID(r, "operatorId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	operator, err := operation(r.Context(), identity, id)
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
