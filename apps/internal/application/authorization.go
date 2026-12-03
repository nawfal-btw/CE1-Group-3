// This file decides who may do what. Every use case that changes data calls authorize (and,
// where the rule depends on data, an extra check such as requireOwnAgency) before doing anything.
//
// The checks live in the application layer, not in the router, because some rules need data
// from the database (e.g. which agency owns a resource), and because a service must be protected
// no matter who calls it.
package application

import (
	"fmt"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
)

// Action is one thing a user can ask the application to do.
type Action string

const (
	ActionCreateIncident          Action = "create incident"
	ActionEditIncidentDescription Action = "edit incident description"
	ActionEditIncident            Action = "edit incident fields other than the description"
	ActionChangeIncidentStatus    Action = "change incident status"
	ActionRequestAssignment       Action = "request a resource"
	ActionCancelAssignment        Action = "cancel an assignment"
	ActionRespondToAssignment     Action = "accept or reject an assignment"
	ActionCompleteAssignment      Action = "complete an assignment"
)

// permissions lists, for every action, the roles allowed to do it. Reading data (GET) is open
// to every authenticated user for now.
//
// Some actions have an extra rule on top of the role, checked where the data is available:
// accepting, rejecting and completing also require the resource to belong to the operator's
// agency (requireOwnAgency below, called from assignments.go).
var permissions = map[Action][]domain.Role{
	ActionCreateIncident:          {domain.RoleDispatcher},
	ActionEditIncidentDescription: {domain.RoleDispatcher, domain.RoleOperator},
	ActionEditIncident:            {domain.RoleDispatcher},
	ActionChangeIncidentStatus:    {domain.RoleDispatcher},
	ActionRequestAssignment:       {domain.RoleDispatcher},
	ActionCancelAssignment:        {domain.RoleDispatcher},
	ActionRespondToAssignment:     {domain.RoleOperator},
	ActionCompleteAssignment:      {domain.RoleOperator},
}

// authorize returns ErrUnauthorized (HTTP 403) unless the person has one of the roles the action needs.
func authorize(identity Identity, action Action) error {
	for _, role := range permissions[action] {
		if identity.HasRole(role) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s requires one of the roles %v", ErrUnauthorized, action, permissions[action])
}

// requireOwnAgency returns ErrUnauthorized unless the person works for the given agency.
func requireOwnAgency(identity Identity, agencyID uuid.UUID, action Action) error {
	if identity.AgencyID != agencyID {
		return fmt.Errorf("%w: %s is only allowed for resources of your own agency", ErrUnauthorized, action)
	}
	return nil
}
