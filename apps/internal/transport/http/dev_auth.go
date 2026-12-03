package http

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
)

// devUserHeader is the request header the web app sets after "Log in as Dispatcher/Operator".
const devUserHeader = "X-Dev-User"

// devUsers are the people a developer can log in as. Their IDs match the users in db/seed.sql
// (where their agency is stored); the roles here stand in for the roles the identity provider
// (Keycloak) will send once real authentication is connected.
var devUsers = map[uuid.UUID][]string{
	uuid.MustParse("d0000000-0000-0000-0000-000000000001"): {string(domain.RoleDispatcher)}, // Dana Dispatcher
	uuid.MustParse("e0000000-0000-0000-0000-000000000001"): {string(domain.RoleOperator)},   // Oliver Operator
}

var errNotAuthenticated = errors.New("authentication required")

// devAuthenticate is a DEVELOPMENT-ONLY authenticator: it trusts the X-Dev-User header, which
// anyone can set. It returns the same Identity as the real authenticator on the
// feature/authentication branch (SubjectID + Roles), so replacing it only changes this call
// in authMiddleware.
//
// TODO(auth team): replace with the Keycloak session authenticator before any deployment.
func devAuthenticate(r *http.Request) (application.Identity, error) {
	id, err := uuid.Parse(r.Header.Get(devUserHeader))
	if err != nil {
		return application.Identity{}, errNotAuthenticated
	}
	roles, ok := devUsers[id]
	if !ok {
		return application.Identity{}, errNotAuthenticated
	}
	return application.Identity{SubjectID: id, Roles: roles}, nil
}
