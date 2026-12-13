package http

import (
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
)

// OperatorHandler exposes only the call-taker dispatcher directory. Site-admin
// operator CRUD is intentionally served by SiteAdminHandler instead.
type OperatorHandler struct{ operatorService *application.OperatorService }

type dispatcherDirectoryResponse struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	AgencyID   uuid.UUID `json:"agencyId"`
	AgencyName string    `json:"agencyName"`
}
type dispatcherDirectoryListResponse struct {
	Dispatchers []dispatcherDirectoryResponse `json:"dispatchers"`
}

func NewOperatorHandler(service *application.OperatorService) *OperatorHandler {
	return &OperatorHandler{operatorService: service}
}

func (h OperatorHandler) listDispatcherDirectory(w http.ResponseWriter, r *http.Request) {
	result, err := h.operatorService.ListDispatcherDirectory(r.Context(), endpointIdentity(r))
	if err != nil {
		writeError(w, err)
		return
	}
	response := make([]dispatcherDirectoryResponse, len(result.Dispatchers))
	for i, dispatcher := range result.Dispatchers {
		response[i] = dispatcherDirectoryResponse{ID: dispatcher.ID, Name: dispatcher.Name, AgencyID: dispatcher.AgencyID, AgencyName: dispatcher.AgencyName}
	}
	writeJSON(w, http.StatusOK, dispatcherDirectoryListResponse{Dispatchers: response})
}
