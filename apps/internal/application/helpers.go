package application

import (
	"context"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

// The generic errors are the domain's own values (not new errors.New calls), so errors.Is
// recognises an error returned by the domain as application.ErrInvalidEntry or ErrNotFound.
var ErrInvalidEntry = domain.ErrInvalidEntry
var ErrNotFound = domain.ErrNotFound
var ErrUnauthorized = support.ErrUnauthorized

func loadUser(ctx context.Context, store *postgres.Store, identity support.Identity) (*domain.User, error) {
	if identity.SubjectID == uuid.Nil {
		return nil, support.ErrUnauthorized
	}
	return store.GetUser(ctx, identity.SubjectID)
}
