package application

import (
	"context"

	"github.com/google/uuid"
)

// PlaceholderAuthorizer is retained legacy scaffolding, not used by the API.
// Its historical methods are permissive; new listing is denied. The real
// application uses DispatcherAuthorizer instead.
type PlaceholderAuthorizer struct{}

func (PlaceholderAuthorizer) AuthorizePostIncident(context.Context, Identity) error {
	return nil
}

func (PlaceholderAuthorizer) AuthorizePatchIncident(context.Context, Identity, uuid.UUID) error {
	return nil
}

func (PlaceholderAuthorizer) AuthorizeGetIncident(context.Context, Identity, uuid.UUID) error {
	return nil
}

func (PlaceholderAuthorizer) AuthorizeListIncidents(context.Context, Identity) error {
	return ErrUnauthorized
}

// Compile-time check: the build fails if PlaceholderAuthorizer stops matching IncidentAuthorizer.
var _ IncidentAuthorizer = PlaceholderAuthorizer{}
