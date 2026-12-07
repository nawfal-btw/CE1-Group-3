package application

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
)

func TestDispatcherAuthorizer(t *testing.T) {
	policy := DispatcherAuthorizer{}
	for _, tc := range []struct {
		name     string
		identity Identity
		allow    bool
	}{
		{"dispatcher", Identity{SubjectID: uuid.New(), Roles: []string{"dispatcher"}}, true},
		{"dispatcher with other role", Identity{SubjectID: uuid.New(), Roles: []string{"operator", "dispatcher"}}, true},
		{"operator", Identity{SubjectID: uuid.New(), Roles: []string{"operator"}}, false},
		{"administrator", Identity{SubjectID: uuid.New(), Roles: []string{"administrator"}}, false},
		{"responder", Identity{SubjectID: uuid.New(), Roles: []string{"responder"}}, false},
		{"empty roles", Identity{SubjectID: uuid.New()}, false},
		{"missing identity", Identity{Roles: []string{"dispatcher"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, err := range []error{policy.AuthorizePostIncident(context.Background(), tc.identity), policy.AuthorizeListIncidents(context.Background(), tc.identity)} {
				if tc.allow && err != nil || !tc.allow && !errors.Is(err, ErrUnauthorized) {
					t.Fatal("incorrect create/list permission")
				}
			}
			if !errors.Is(policy.AuthorizeGetIncident(context.Background(), tc.identity, uuid.New()), ErrUnauthorized) || !errors.Is(policy.AuthorizePatchIncident(context.Background(), tc.identity, uuid.New()), ErrUnauthorized) {
				t.Fatal("unapproved operation permitted")
			}
		})
	}
}
