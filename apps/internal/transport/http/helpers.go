package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

// Option records whether a JSON property was present. A JSON null value is
// represented by Set=true and Value=nil.
type Option[T any] struct {
	Value *T
	Set   bool
}

// paginationRequest contains the collection controls shared by every list endpoint.
// The handler is responsible for decoding the query string and enforcing its bounds.
type paginationRequest struct {
	Limit  *int    `json:"limit"`
	Cursor *string `json:"cursor"`
}

func (field *Option[T]) UnmarshalJSON(data []byte) error {
	field.Set = true
	if string(data) == "null" {
		field.Value = nil
		return nil
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	field.Value = &value
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeJSON[T any](r *http.Request) (T, error) {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request T
	if err := decoder.Decode(&request); err != nil {
		return request, err
	}
	return request, nil
}

func toAppOpt[T any](field Option[T]) application.Option[T] {
	return application.Option[T]{Value: field.Value, Set: field.Set}
}

// pathUUID reads a {name} wildcard from the URL (see router.go) and parses it as a UUID.
// name must match the wildcard in router.go exactly, including case (e.g. "incidentID").
func pathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid %s: must be a UUID", name)
	}
	return id, nil
}

// writeError turns an error from the application layer into an HTTP status and a JSON body
// {"error": "..."}. Entity-specific errors wrap the generic ones (e.g. ErrIncidentNotFound wraps
// ErrNotFound), so checking the generic errors here works for every entity.
// Errors that are not recognised are our fault (500): their details are logged, not sent.
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, application.ErrSessionLocked):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "session_locked"})
	case errors.Is(err, application.ErrUnauthenticated):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
	case errors.Is(err, support.ErrDeviceUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "terminal verification unavailable"})
	case errors.Is(err, support.ErrConsoleConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "vehicle console unavailable"})
	case errors.Is(err, application.ErrAuthUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication unavailable"})
	case errors.Is(err, application.ErrAuthBusy):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "employee security operation in progress"})
	case errors.Is(err, application.ErrInvalidEntry):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()}) // 400: the data broke a rule
	case errors.Is(err, application.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()}) // 404: it does not exist
	case errors.Is(err, application.ErrUnauthorized):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()}) // 403: not allowed for this user
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": http.StatusText(http.StatusInternalServerError)})
	}
}
