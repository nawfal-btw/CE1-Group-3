package http

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
)

// Option records whether a JSON property was present. A JSON null value is
// represented by Set=true and Value=nil.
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
// name must match the wildcard exactly, including case: "incidentId", not "incidentID".
func pathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid %s: must be a UUID", name)
	}
	return id, nil
}
