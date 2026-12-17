package application

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

var (
	ErrInvalidEntry      = postgres.ErrInvalid
	ErrNotFound          = postgres.ErrNotFound
	ErrInvalidTransition = errors.New("invalid workflow transition")
)

func loadUser(ctx context.Context, repo *postgres.Repo, identity support.Identity) (*postgres.User, error) {
	if identity.SubjectID == uuid.Nil {
		return nil, support.ErrUnauthorized
	}
	return repo.GetUser(ctx, identity.SubjectID)
}
