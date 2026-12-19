// This file translates resource HTTP requests and responses. Its scope is protocol handling;
// resource validation and persistence remain in the application and repository packages.
package http

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

type ResourceHandler struct {
	repo *repository.Repo
}

type resourceResponse struct {
	ID                uuid.UUID       `json:"id"`
	AgencyID          uuid.UUID       `json:"agencyId"`
	DisplayName       string          `json:"displayName"`
	CanonicalType     string          `json:"canonicalType"`
	Availability      string          `json:"availability"`
	OperationalStatus string          `json:"operationalStatus"`
	MannedByUserID    *uuid.UUID      `json:"mannedByUserId"`
	Attributes        json.RawMessage `json:"attributes"`
	CreatedAtUTC      time.Time       `json:"createdAtUtc"`
	UpdatedAtUTC      time.Time       `json:"updatedAtUtc"`
}

type resourceListResponse struct {
	Resources []resourceResponse `json:"resources"`
}

// resourceCatalogueResponse is the dispatcher's intentionally limited
// all-agency resource catalogue projection.
type resourceCatalogueResponse struct {
	ID                uuid.UUID                    `json:"id"`
	AgencyID          uuid.UUID                    `json:"agencyId"`
	AgencyName        string                       `json:"agencyName"`
	DisplayName       string                       `json:"displayName"`
	CanonicalType     string                       `json:"canonicalType"`
	Availability      string                       `json:"availability"`
	OperationalStatus string                       `json:"operationalStatus"`
	IsManned          bool                         `json:"isManned"`
	Location          *repository.ResourceLocation `json:"location"`
}

type resourceCatalogueListResponse struct {
	Resources []resourceCatalogueResponse `json:"resources"`
}

func NewResourceHandler(repo *repository.Repo) *ResourceHandler {
	return &ResourceHandler{repo: repo}
}

// getResourceOptions returns the resource type catalogue. Same access as /opt/incident:
// any authenticated user.
func (h ResourceHandler) getResourceOptions(w http.ResponseWriter, r *http.Request) {
	if support.IdentityFromContext(r.Context()).SubjectID == uuid.Nil {
		writeError(w, http.StatusForbidden, support.ErrUnauthorized)
		return
	}
	types, err := h.repo.GetResourceTypes(r.Context())
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"types": types})
}

func (h ResourceHandler) getResourceCatalogue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(r.Context())
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := h.authorize(ctx, identity, support.ActionReadResourceCatalogue); err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	resource, err := h.repo.GetResourceCatalogue(ctx, uuid.UUID(id))
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceCatalogueResponse(resource))
}

// getMannedResource returns the vehicle the caller is manning, or 404 when it mans none.
func (h ResourceHandler) getMannedResource(w http.ResponseWriter, r *http.Request) {
	resource, err := h.repo.MannedResource(r.Context(), support.IdentityFromContext(r.Context()).SubjectID)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceCatalogueResponse(resource))
}

func (h ResourceHandler) listResourceCatalogue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := support.IdentityFromContext(r.Context())
	if _, err := h.authorize(ctx, identity, support.ActionReadResourceCatalogue); err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	var agencyID *uuid.UUID
	if value := r.URL.Query().Get("agencyId"); value != "" {
		parsed, err := uuid.Parse(value)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%w: agencyId must be a UUID", errBadRequest))
			return
		}
		agencyID = &parsed
	}
	resources, err := h.repo.ListResourceCatalogue(ctx, agencyID, queryValues(r.URL.Query()["type"]))
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	response := make([]resourceCatalogueResponse, len(resources))
	for i, resource := range resources {
		response[i] = toResourceCatalogueResponse(resource)
	}
	writeJSON(w, http.StatusOK, resourceCatalogueListResponse{Resources: response})
}

func (h ResourceHandler) manResource(w http.ResponseWriter, r *http.Request) {
	h.setManning(w, r, true)
}

func (h ResourceHandler) unmanResource(w http.ResponseWriter, r *http.Request) {
	h.setManning(w, r, false)
}
func (h ResourceHandler) setManning(w http.ResponseWriter, r *http.Request, man bool) {
	resourceID, err := pathUUID(r, "resourceId")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	user, err := h.authorize(r.Context(), support.IdentityFromContext(r.Context()), support.ActionManResource)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	var resource *repository.Resource
	if man {
		resource, err = h.repo.SetResourceManning(r.Context(), uuid.UUID(resourceID), user.AgencyID, user.ID, support.TerminalSecret(r.Context()))
	} else {
		resource, err = h.repo.ClearResourceManning(r.Context(), uuid.UUID(resourceID), user.AgencyID, user.ID, support.TerminalSecret(r.Context()))
	}
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}

func (h ResourceHandler) authorize(ctx context.Context, identity support.Identity, action support.Action) (*repository.User, error) {
	user, err := h.repo.GetUser(ctx, identity.SubjectID)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), action); err != nil {
		return nil, err
	}
	return user, nil
}

func toResourceResponse(resource *repository.Resource) resourceResponse {
	attributes := resource.Attributes
	if len(attributes) == 0 {
		attributes = json.RawMessage("{}")
	}
	availability := "unavailable"
	if resource.IsAvailable {
		availability = "available"
	}
	operationalStatus := "nonoperational"
	if resource.IsOperational {
		operationalStatus = "operational"
	}
	return resourceResponse{
		ID:                uuid.UUID(resource.ID),
		AgencyID:          resource.AgencyID,
		DisplayName:       resource.DisplayName,
		CanonicalType:     resource.CanonicalType,
		Availability:      availability,
		OperationalStatus: operationalStatus,
		MannedByUserID:    resource.MannedByUserID,
		Attributes:        attributes,
		CreatedAtUTC:      resource.CreatedAtUTC,
		UpdatedAtUTC:      resource.UpdatedAtUTC,
	}
}

func toResourceCatalogueResponse(resource *repository.ResourceCatalogueEntry) resourceCatalogueResponse {
	availability := "unavailable"
	if resource.IsAvailable {
		availability = "available"
	}
	operationalStatus := "nonoperational"
	if resource.IsOperational {
		operationalStatus = "operational"
	}
	return resourceCatalogueResponse{ID: uuid.UUID(resource.ID), AgencyID: resource.AgencyID, AgencyName: resource.AgencyName, DisplayName: resource.DisplayName, CanonicalType: resource.CanonicalType, Availability: availability, OperationalStatus: operationalStatus, IsManned: resource.IsManned, Location: resource.Location}
}
