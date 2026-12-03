// This file defines the people who use the application and the roles they can have.
package domain

import (
	"fmt"

	"github.com/google/uuid"
)

// Role is what a person may do in the application. Roles are assigned in the identity provider
// (Keycloak realm roles); the strings must match the role names there exactly.
type Role string

const (
	RoleDispatcher    Role = "dispatcher"    // creates incidents, requests and cancels resources
	RoleOperator      Role = "operator"      // answers requests for their own agency's resources
	RoleResponder     Role = "responder"     // not used yet: its responsibilities are still being decided
	RoleAdministrator Role = "administrator" // manages agencies, resources and users
)

// ErrUserNotFound is returned when an authenticated person has no row in the users table.
var ErrUserNotFound = fmt.Errorf("user %w", ErrNotFound)

// User is a person who works with the application. Roles are not stored on the user:
// they arrive with each authenticated request.
type User struct {
	ID         uuid.UUID
	AgencyID   uuid.UUID
	AgencyName string
	Name       string
}
