package application

import (
	"errors"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
)

// The generic errors are the domain's own values (not new errors.New calls), so errors.Is
// recognises an error returned by the domain as application.ErrInvalidEntry or ErrNotFound.
var ErrInvalidEntry = domain.ErrInvalidEntry
var ErrNotFound = domain.ErrNotFound
var ErrUnauthorized = errors.New("unauthorized")

type Identity struct {
	SubjectID uuid.UUID
	Roles     []string
}
