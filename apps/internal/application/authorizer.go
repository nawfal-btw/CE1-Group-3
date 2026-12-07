package application

import (
	"context"
	"slices"

	"github.com/google/uuid"
)

// DispatcherAuthorizer grants only the two approved prototype operations.
// Authentication and device assurance are enforced separately.
type DispatcherAuthorizer struct{}

func (DispatcherAuthorizer) AuthorizePostIncident(_ context.Context, identity Identity) error {
	return dispatcherPermission(identity)
}

func (DispatcherAuthorizer) AuthorizeListIncidents(_ context.Context, identity Identity) error {
	return dispatcherPermission(identity)
}

func dispatcherPermission(identity Identity) error {
	if identity.SubjectID != uuid.Nil && slices.Contains(identity.Roles, "dispatcher") {
		return nil
	}
	return ErrUnauthorized
}

func (DispatcherAuthorizer) AuthorizePatchIncident(context.Context, Identity, uuid.UUID) error {
	return ErrUnauthorized
}

func (DispatcherAuthorizer) AuthorizeGetIncident(context.Context, Identity, uuid.UUID) error {
	return ErrUnauthorized
}

var _ IncidentAuthorizer = DispatcherAuthorizer{}
