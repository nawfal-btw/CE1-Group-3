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

// Identity is the authenticated person making the request.
// SubjectID and Roles come from authentication (the identity provider);
// AgencyID is added from the users table, because the identity provider does not know it.
type Identity struct {
	SubjectID uuid.UUID
	Roles     []string
	AgencyID  uuid.UUID
}

// HasRole reports whether the person has the given role.
func (i Identity) HasRole(role domain.Role) bool {
	for _, r := range i.Roles {
		if r == string(role) {
			return true
		}
	}
	return false
}
