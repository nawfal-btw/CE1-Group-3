package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

var errBadRequest = errors.New("bad request")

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

func writeError(w http.ResponseWriter, status int, err error) {
	msg := err.Error()
	if status >= http.StatusInternalServerError {
		msg = http.StatusText(status)
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

// mapError translates errors returned by lower layers to HTTP response status.
func mapError(err error) (int, error) {
	switch {
	case errors.Is(err, errBadRequest), errors.Is(err, application.ErrInvalidEntry):
		return http.StatusBadRequest, err
	case isInvalidValue(err):
		return http.StatusBadRequest, errors.New("invalid value")
	case errors.Is(err, application.ErrInvalidTransition):
		return http.StatusConflict, err
	case errors.Is(err, application.ErrNotFound):
		return http.StatusNotFound, err
	case errors.Is(err, support.ErrUnauthorized):
		return http.StatusForbidden, err
	default:
		return http.StatusInternalServerError, err
	}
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

func toDomainPatch[T any](field Option[T]) repository.Patch[T] {
	return repository.Patch[T]{Value: field.Value, Set: field.Set}
}

// pathUUID reads a {name} wildcard from the URL (see router.go) and parses it as a UUID.
// name must match the wildcard in router.go exactly, including case (e.g. "incidentId").
func pathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: invalid %s: must be a UUID", errBadRequest, name)
	}
	return id, nil
}

// isInvalidValue reports database errors caused by bad client values: a foreign key
// violation (23503, e.g. an unknown type code), an invalid enum value (22P02) or a CHECK
// violation (23514, e.g. an unknown agency type).
func isInvalidValue(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "22P02" || pgErr.Code == "23514")
}

// requireIncidentVisible allows a request about an incident only for users who take part in it
// (FR-2.2): its owner, its creator and its responders (see Repo.IncidentVisibleTo). Anyone else
// gets ErrNotFound (404), the same as for an unknown incident, so the API does not reveal
// whether an incident exists.
func requireIncidentVisible(ctx context.Context, repo *repository.Repo, incidentID uuid.UUID) error {
	visible, err := repo.IncidentVisibleTo(ctx, incidentID, support.IdentityFromContext(ctx).SubjectID)
	if err == nil && !visible {
		return repository.ErrNotFound
	}
	return err
}
