package application

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/repository"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
)

var (
	ErrInvalidEntry      = repository.ErrInvalid
	ErrNotFound          = repository.ErrNotFound
	ErrInvalidTransition = errors.New("invalid workflow transition")
)

func loadUser(ctx context.Context, repo *repository.Repo, identity support.Identity) (*repository.User, error) {
	if identity.SubjectID == uuid.Nil {
		return nil, support.ErrUnauthorized
	}
	return repo.GetUser(ctx, identity.SubjectID)
}
