package http

import (
	"net/http"

	"github.com/google/uuid"
	application "github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
)

// placeholderDispatcherID is the fixed user ID given to every request.
var placeholderDispatcherID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

// placeholderAuthenticate is a temporary authenticator used until login is implemented.
// It does not check the request at all: every caller is treated as the same test dispatcher,
// stored in the request context with WithIdentity so authMiddleware and the handlers find it.
//
// TODO(auth team): replace with a real authenticator (e.g. reading a token or client
// certificate from the request) that only calls WithIdentity when the credentials are valid.
func placeholderAuthenticate(r *http.Request) *http.Request {
	return WithIdentity(r, application.Identity{
		SubjectID: placeholderDispatcherID,
		Roles:     []string{"dispatcher"},
	})
}
