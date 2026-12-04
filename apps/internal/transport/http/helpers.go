package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
)

type Option[T any] struct {
	Value *T
	Set   bool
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

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, application.ErrInvalidEntry) || errors.Is(err, domain.ErrInvalidIncident) {
		status = http.StatusBadRequest
	}
	if errors.Is(err, application.ErrUnauthorized) {
		status = http.StatusForbidden
	}
	if errors.Is(err, application.ErrNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeBadRequest(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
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
