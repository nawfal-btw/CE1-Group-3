package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	testDispatcher = uuid.MustParse("00000000-0000-0000-0000-0000000000d1")
	testResponder  = uuid.MustParse("00000000-0000-0000-0000-0000000000e1")
	testRequestAt  = time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	testLater      = testRequestAt.Add(5 * time.Minute)
)

func newTestAssignment(t *testing.T) Assignment {
	t.Helper()
	a, err := RequestAssignment(IncidentID(uuid.New()), uuid.New(), nil, testDispatcher, testRequestAt)
	if err != nil {
		t.Fatalf("RequestAssignment: %v", err)
	}
	return *a
}

func TestRequestAssignmentStartsRequested(t *testing.T) {
	a := newTestAssignment(t)
	if a.Status != AssignmentRequested {
		t.Errorf("status = %q, want %q", a.Status, AssignmentRequested)
	}
	if uuid.UUID(a.ID) == uuid.Nil {
		t.Error("expected a generated ID")
	}
	if !a.RequestedAt.Equal(testRequestAt) || a.RequestedBy != testDispatcher {
		t.Error("expected request time and dispatcher to be recorded")
	}
	if a.RespondedBy != nil || a.RespondedAt != nil || a.EndedAt != nil {
		t.Error("a new assignment must not have a response or an end time")
	}
}

func TestRequestAssignmentRequiresIDs(t *testing.T) {
	cases := map[string]struct {
		incident    IncidentID
		resource    uuid.UUID
		requestedBy uuid.UUID
	}{
		"missing incident":   {IncidentID(uuid.Nil), uuid.New(), testDispatcher},
		"missing resource":   {IncidentID(uuid.New()), uuid.Nil, testDispatcher},
		"missing dispatcher": {IncidentID(uuid.New()), uuid.New(), uuid.Nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := RequestAssignment(c.incident, c.resource, nil, c.requestedBy, testRequestAt)
			if !errors.Is(err, ErrInvalidAssignment) {
				t.Errorf("err = %v, want ErrInvalidAssignment", err)
			}
		})
	}
}

// TestTransitions tries every action from every status. Only the arrows in the lifecycle
// diagram (see allowedTransitions) may succeed; everything else must fail with ErrAssignmentConflict.
func TestTransitions(t *testing.T) {
	actions := map[string]func(Assignment) (Assignment, error){
		"accept":   func(a Assignment) (Assignment, error) { return a.Accept(testResponder, nil, testLater) },
		"reject":   func(a Assignment) (Assignment, error) { return a.Reject(testResponder, testLater) },
		"cancel":   func(a Assignment) (Assignment, error) { return a.Cancel(testLater) },
		"complete": func(a Assignment) (Assignment, error) { return a.Complete(testLater) },
	}
	allowed := map[AssignmentStatus]map[string]AssignmentStatus{
		AssignmentRequested: {"accept": AssignmentAccepted, "reject": AssignmentRejected, "cancel": AssignmentCancelled},
		AssignmentAccepted:  {"complete": AssignmentCompleted, "cancel": AssignmentCancelled},
	}
	statuses := []AssignmentStatus{AssignmentRequested, AssignmentAccepted, AssignmentRejected, AssignmentCancelled, AssignmentCompleted}

	for _, from := range statuses {
		for name, action := range actions {
			t.Run(string(from)+"/"+name, func(t *testing.T) {
				start := newTestAssignment(t)
				start.Status = from
				got, err := action(start)

				want, ok := allowed[from][name]
				if !ok {
					if !errors.Is(err, ErrAssignmentConflict) {
						t.Fatalf("err = %v, want ErrAssignmentConflict", err)
					}
					if got.Status != from {
						t.Errorf("status changed to %q after a refused action", got.Status)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got.Status != want {
					t.Errorf("status = %q, want %q", got.Status, want)
				}
				// A resource is free exactly when the assignment has ended.
				if got.Status.IsActive() == (got.EndedAt != nil) {
					t.Errorf("status %q with EndedAt=%v: active assignments must not have an end time, ended ones must", got.Status, got.EndedAt)
				}
				if start.Status != from {
					t.Error("the original assignment must not be modified")
				}
			})
		}
	}
}

func TestAcceptRecordsResponderAndETA(t *testing.T) {
	eta := testLater.Add(10 * time.Minute)
	got, err := newTestAssignment(t).Accept(testResponder, &eta, testLater)
	if err != nil {
		t.Fatal(err)
	}
	if got.RespondedBy == nil || *got.RespondedBy != testResponder {
		t.Error("expected responder to be recorded")
	}
	if got.RespondedAt == nil || !got.RespondedAt.Equal(testLater) {
		t.Error("expected response time to be recorded")
	}
	if got.ETA == nil || !got.ETA.Equal(eta) {
		t.Error("expected ETA to be recorded")
	}
}

func TestAcceptRejectsETABeforeRequest(t *testing.T) {
	eta := testRequestAt.Add(-time.Minute)
	_, err := newTestAssignment(t).Accept(testResponder, &eta, testLater)
	if !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("err = %v, want ErrInvalidAssignment", err)
	}
}

func TestRespondRequiresResponder(t *testing.T) {
	if _, err := newTestAssignment(t).Accept(uuid.Nil, nil, testLater); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("accept: err = %v, want ErrInvalidAssignment", err)
	}
	if _, err := newTestAssignment(t).Reject(uuid.Nil, testLater); !errors.Is(err, ErrInvalidAssignment) {
		t.Errorf("reject: err = %v, want ErrInvalidAssignment", err)
	}
}
