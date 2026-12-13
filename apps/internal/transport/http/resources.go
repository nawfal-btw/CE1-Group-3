// This file translates resource HTTP requests and responses. Its scope is protocol handling;
// resource validation and persistence remain in the application and repository packages.
package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
)

type ResourceHandler struct {
	resourceService *application.ResourceService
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
	ID                uuid.UUID `json:"id"`
	AgencyID          uuid.UUID `json:"agencyId"`
	AgencyName        string    `json:"agencyName"`
	DisplayName       string    `json:"displayName"`
	CanonicalType     string    `json:"canonicalType"`
	Availability      string    `json:"availability"`
	OperationalStatus string    `json:"operationalStatus"`
	IsManned          bool      `json:"isManned"`
}

type resourceCatalogueListResponse struct {
	Resources []resourceCatalogueResponse `json:"resources"`
}

func NewResourceHandler(resourceService *application.ResourceService) *ResourceHandler {
	return &ResourceHandler{resourceService: resourceService}
}

func (h ResourceHandler) getResourceCatalogue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := endpointIdentity(r)
	id, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := h.resourceService.GetResourceCatalogue(ctx, identity, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceCatalogueResponse(resource))
}

func (h ResourceHandler) listResourceCatalogue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	identity := endpointIdentity(r)
	resources, err := h.resourceService.ListResourceCatalogue(ctx, identity)
	if err != nil {
		writeError(w, err)
		return
	}
	response := make([]resourceCatalogueResponse, len(resources.Resources))
	for i, resource := range resources.Resources {
		response[i] = toResourceCatalogueResponse(resource)
	}
	writeJSON(w, http.StatusOK, resourceCatalogueListResponse{Resources: response})
}

func (h ResourceHandler) manResource(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	identity := endpointIdentity(r)
	resourceID, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := h.resourceService.ManResource(ctx, identity, resourceID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}

func (h ResourceHandler) unmanResource(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	identity := endpointIdentity(r)
	resourceID, err := pathUUID(r, "resourceId")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resource, err := h.resourceService.UnmanResource(ctx, identity, resourceID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toResourceResponse(resource))
}

func toResourceResponse(resource *domain.Resource) resourceResponse {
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

func toResourceCatalogueResponse(resource *domain.ResourceCatalogueEntry) resourceCatalogueResponse {
	availability := "unavailable"
	if resource.IsAvailable {
		availability = "available"
	}
	operationalStatus := "nonoperational"
	if resource.IsOperational {
		operationalStatus = "operational"
	}
	return resourceCatalogueResponse{ID: uuid.UUID(resource.ID), AgencyID: resource.AgencyID, AgencyName: resource.AgencyName, DisplayName: resource.DisplayName, CanonicalType: resource.CanonicalType, Availability: availability, OperationalStatus: operationalStatus, IsManned: resource.IsManned}
}
