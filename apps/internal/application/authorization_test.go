package application

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
)

// TestPermissions checks the rules agreed in the group, for every action and both roles.
func TestPermissions(t *testing.T) {
	dispatcher := Identity{SubjectID: uuid.New(), Roles: []string{string(domain.RoleDispatcher)}}
	operator := Identity{SubjectID: uuid.New(), Roles: []string{string(domain.RoleOperator)}}
	nobody := Identity{SubjectID: uuid.New()}

	cases := []struct {
		action            Action
		dispatcherAllowed bool
		operatorAllowed   bool
	}{
		{ActionCreateIncident, true, false},
		{ActionChangeIncidentStatus, true, false},
		{ActionEditIncident, true, false},
		{ActionEditIncidentDescription, true, true},
		{ActionRequestAssignment, true, false},
		{ActionCancelAssignment, true, false},
		{ActionRespondToAssignment, false, true},
		{ActionCompleteAssignment, false, true},
	}
	for _, c := range cases {
		t.Run(string(c.action), func(t *testing.T) {
			check := func(who string, identity Identity, wantAllowed bool) {
				err := authorize(identity, c.action)
				if wantAllowed && err != nil {
					t.Errorf("%s should be allowed, got %v", who, err)
				}
				if !wantAllowed && !errors.Is(err, ErrUnauthorized) {
					t.Errorf("%s should get ErrUnauthorized, got %v", who, err)
				}
			}
			check("dispatcher", dispatcher, c.dispatcherAllowed)
			check("operator", operator, c.operatorAllowed)
			check("user without roles", nobody, false)
		})
	}
}

func TestRequireOwnAgency(t *testing.T) {
	agency := uuid.New()
	operator := Identity{SubjectID: uuid.New(), Roles: []string{string(domain.RoleOperator)}, AgencyID: agency}

	if err := requireOwnAgency(operator, agency, ActionRespondToAssignment); err != nil {
		t.Errorf("own agency should be allowed, got %v", err)
	}
	if err := requireOwnAgency(operator, uuid.New(), ActionRespondToAssignment); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("another agency should get ErrUnauthorized, got %v", err)
	}
}

// An operator may send a patch that only changes the description, but nothing else.
func TestPatchAction(t *testing.T) {
	text := "new description"
	priority := int8(1)
	onlyDescription := PatchIncidentCommand{Description: Option[string]{Value: &text, Set: true}}
	withPriority := PatchIncidentCommand{Description: Option[string]{Value: &text, Set: true}, Priority: Option[int8]{Value: &priority, Set: true}}

	if got := patchAction(onlyDescription); got != ActionEditIncidentDescription {
		t.Errorf("description only: got %q", got)
	}
	if got := patchAction(withPriority); got != ActionEditIncident {
		t.Errorf("description and priority: got %q", got)
	}
}
