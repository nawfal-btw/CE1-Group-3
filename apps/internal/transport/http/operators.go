package http

import (
	"net/http"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

// OperatorHandler exposes only the call-taker dispatcher directory. Site-admin
// operator CRUD is intentionally served by SiteAdminHandler instead.
type OperatorHandler struct{ repo *postgres.Repo }

type dispatcherDirectoryListResponse struct {
	Dispatchers []*postgres.DispatcherDirectoryEntry `json:"dispatchers"`
}

func NewOperatorHandler(repo *postgres.Repo) *OperatorHandler {
	return &OperatorHandler{repo: repo}
}

func (h OperatorHandler) listDispatcherDirectory(w http.ResponseWriter, r *http.Request) {
	user, err := h.repo.GetUser(r.Context(), support.IdentityFromContext(r.Context()).SubjectID)
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadDispatcherDirectory); err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	dispatchers, err := h.repo.ListDispatcherDirectory(r.Context())
	if err != nil {
		status, err := mapError(err)
		writeError(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, dispatcherDirectoryListResponse{Dispatchers: dispatchers})
}
