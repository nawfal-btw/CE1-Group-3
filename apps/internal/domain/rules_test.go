package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestIsValidType(t *testing.T) {
	if !IsValidType(1) {
		t.Error("type 1 is in the catalogue, expected valid")
	}
	if IsValidType(999) {
		t.Error("type 999 is not in the catalogue, expected invalid")
	}
}

func TestIsValidPriority(t *testing.T) {
	if !IsValidPriority(1) {
		t.Error("priority 1 is in the catalogue, expected valid")
	}
	if IsValidPriority(0) {
		t.Error("priority 0 is not in the catalogue, expected invalid")
	}
}

func TestPostIncidentRejectsUnknownType(t *testing.T) {
	unknown := IncidentType(999)
	_, err := CreateIncident(&CreateIncidentDom{Type: Option[IncidentType]{Value: &unknown, Set: true}})
	if err == nil {
		t.Fatal("expected an error for an unknown incident type")
	}
}

func TestValidateIncidentNilDoesNotPanic(t *testing.T) {
	err := ValidateIncident(nil)
	if !errors.Is(err, ErrInvalidEntry) {
		t.Errorf("err = %v, want an ErrInvalidEntry", err)
	}
}

// Every problem is reported at once, and the result is still recognised as an invalid entry
// (which the transport layer turns into HTTP 400).
func TestValidateIncidentReportsAllProblems(t *testing.T) {
	badType := IncidentType(999)
	badPriority := IncidentPriority(99)
	incident := &Incident{
		ID:       IncidentID(uuid.New()),
		Type:     Option[IncidentType]{Value: &badType, Set: true},
		Priority: Option[IncidentPriority]{Value: &badPriority, Set: true},
	}
	err := ValidateIncident(incident)
	if !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("err = %v, want an ErrInvalidEntry", err)
	}
	for _, want := range []string{"unknown incident type 999", "unknown incident priority 99"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}
