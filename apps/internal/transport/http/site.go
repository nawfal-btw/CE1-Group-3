package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type SiteAdminHandler struct {
	repo        *repository.Repo
	provisioner support.OperatorProvisioner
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

func toOperatorResponse(operator *repository.Operator) operatorResponse {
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

func NewSiteAdminHandler(repo *repository.Repo, provisioner support.OperatorProvisioner) *SiteAdminHandler {
	return &SiteAdminHandler{repo: repo, provisioner: provisioner}
}

func (h SiteAdminHandler) getAgencyProfile(w http.ResponseWriter, r *http.Request) {
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	agency, err := h.repo.GetSiteAgency(r.Context(), user.AgencyID)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, agency)
}

// getAgencyHistory returns the change history of the site administrator's own agency:
// profile, resources (including manning) and operators.
func (h SiteAdminHandler) getAgencyHistory(w http.ResponseWriter, r *http.Request) {
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	events, err := h.repo.ListAgencyAuditEvents(r.Context(), user.AgencyID)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, auditEventsResponse{Events: events})
}
func (h SiteAdminHandler) patchAgencyProfile(w http.ResponseWriter, r *http.Request) {
	request, err := decodeJSON[patchAgencyRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	agency, err := h.repo.PatchSiteAgency(r.Context(), user.AgencyID, toDomainPatch(request.Name), toDomainPatch(request.Description), toDomainPatch(request.AgencyType))
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, agency)
}

func (h SiteAdminHandler) listResources(w http.ResponseWriter, r *http.Request) {
	archived, err := siteListQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	resources, err := h.repo.ListSiteResources(r.Context(), user.AgencyID, archived)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	response := make([]resourceResponse, len(resources))
	for i := range resources {
		response[i] = toResourceResponse(resources[i])
	}
	writeJSON(w, http.StatusOK, resourceListResponse{Resources: response})
}
func (h SiteAdminHandler) createResource(w http.ResponseWriter, r *http.Request) {
	request, err := decodeJSON[createResourceRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	resource, err := h.repo.CreateSiteResource(r.Context(), user.AgencyID, request.Name, request.Type, request.IsOperational, request.Attributes)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, toResourceResponse(resource))
}
func (h SiteAdminHandler) getResource(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	resource, err := h.repo.GetSiteResource(r.Context(), uuid.UUID(id), user.AgencyID)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) patchResource(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	request, err := decodeJSON[patchResourceRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	resource, err := h.repo.PatchSiteResource(r.Context(), uuid.UUID(id), user.AgencyID, toDomainPatch(request.Name), toDomainPatch(request.Type), toDomainPatch(request.IsOperational), toDomainPatch(request.Attributes))
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) setResourceOperationalStatus(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	request, err := decodeJSON[setResourceOperationalStatusRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	resource, err := h.repo.PatchSiteResource(r.Context(), uuid.UUID(id), user.AgencyID, repository.Patch[string]{}, repository.Patch[string]{}, repository.Patch[bool]{Value: &request.IsOperational, Set: true}, repository.Patch[json.RawMessage]{})
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}
func (h SiteAdminHandler) archiveResource(w http.ResponseWriter, r *http.Request) {
	h.setResourceArchived(w, r, true)
}
func (h SiteAdminHandler) restoreResource(w http.ResponseWriter, r *http.Request) {
	h.setResourceArchived(w, r, false)
}
func (h SiteAdminHandler) setResourceArchived(w http.ResponseWriter, r *http.Request, archived bool) {
	resourceID, err := pathUUID(r, "resourceId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	resource, err := h.repo.SetSiteResourceArchived(r.Context(), uuid.UUID(resourceID), user.AgencyID, archived)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}

func (h SiteAdminHandler) listOperators(w http.ResponseWriter, r *http.Request) {
	archived, err := siteListQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	operators, err := h.repo.ListSiteOperators(r.Context(), user.AgencyID, archived)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	response := make([]operatorResponse, len(operators))
	for i := range operators {
		response[i] = toOperatorResponse(operators[i])
	}
	writeJSON(w, http.StatusOK, operatorListResponse{Operators: response})
}
func (h SiteAdminHandler) createOperator(w http.ResponseWriter, r *http.Request) {
	request, err := decodeJSON[createOperatorRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	if request.Role != "dispatcher" && request.Role != "responder" && request.Role != "call_taker" && request.Role != "site_administrator" {
		writeError(w, http.StatusBadRequest, errors.New("unknown operator role"))
		return
	}
	id, err := h.provisioner.ProvisionOperator(r.Context(), support.OperatorAccount{Username: request.Username, PIN: request.PIN, Name: request.Name})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	operator, err := h.repo.CreateSiteOperator(r.Context(), id, user.AgencyID, request.Name, request.Role)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusCreated, toOperatorResponse(operator))
}
func (h SiteAdminHandler) getOperator(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "operatorId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	operator, err := h.repo.GetSiteOperator(r.Context(), id, user.AgencyID)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(operator))
}
func (h SiteAdminHandler) patchOperator(w http.ResponseWriter, r *http.Request) {
	id, err := pathUUID(r, "operatorId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	request, err := decodeJSON[patchOperatorRequest](r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	operator, err := h.repo.PatchSiteOperator(r.Context(), id, user.AgencyID, toDomainPatch(request.Name))
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(operator))
}
func (h SiteAdminHandler) archiveOperator(w http.ResponseWriter, r *http.Request) {
	h.setOperatorArchived(w, r, true)
}
func (h SiteAdminHandler) restoreOperator(w http.ResponseWriter, r *http.Request) {
	h.setOperatorArchived(w, r, false)
}
func (h SiteAdminHandler) setOperatorArchived(w http.ResponseWriter, r *http.Request, archived bool) {
	operatorID, err := pathUUID(r, "operatorId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.siteAdmin(r)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	operator, err := h.repo.SetSiteOperatorArchived(r.Context(), operatorID, user.AgencyID, archived)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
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

func (h SiteAdminHandler) siteAdmin(r *http.Request) (*repository.User, error) {
	user, err := h.repo.GetUser(r.Context(), support.IdentityFromContext(r.Context()).SubjectID)
	if err != nil {
		return nil, err
	}
	if support.Role(user.Role) != support.RoleSiteAdministrator {
		return nil, support.ErrUnauthorized
	}
	return user, nil
}
