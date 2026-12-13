// This file implements resource management use cases. It coordinates resource domain rules and
// persistence while keeping transport and SQL details at the application's outer boundaries.
package application

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type ResourceResult struct {
	ID                uuid.UUID
	AgencyID          uuid.UUID
	DisplayName       string
	CanonicalType     string
	Availability      string
	OperationalStatus string
	MannedByUserID    *uuid.UUID
	TailscaleNodeID   *string
	Attributes        json.RawMessage
	CreatedAtUTC      time.Time
	UpdatedAtUTC      time.Time
}

type ListResourcesCommand struct {
	AgencyID     *uuid.UUID
	Types        []string
	Availability *string
	IncidentID   *uuid.UUID
	Limit        int
	Cursor       *string
}

type ListResourcesResult struct {
	Resources  []ResourceResult
	NextCursor *string
}

type ResourceService struct {
	repository   ResourceRepository
	logger       *slog.Logger
	tracer       trace.Tracer
	transactions TransactionManager
}

type ResourceRepository interface {
	TerminalResource(context.Context, support.Identity) (*domain.Resource, bool, error)
	GetResource(context.Context, domain.ResourceID, domain.ResourceVisibilityScope) (*domain.Resource, error)
	ListResources(context.Context, domain.ListResourcesDom) ([]*domain.Resource, *domain.ResourceCursor, error)
	SetResourceManning(context.Context, domain.ResourceID, uuid.UUID) (*domain.Resource, error)
	ClearResourceManning(context.Context, domain.ResourceID, uuid.UUID) (*domain.Resource, error)
}

func (s ResourceService) ManResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *ResourceResult, err error) {
	user := identity
	if err := support.Authorize(user, support.ActionManResource); err != nil {
		return nil, err
	}
	var resource *domain.Resource
	err = s.transactions.WithinTransaction(support.WithConsoleOperation(ctx, support.ConsoleOperation{Identity: identity, ResourceID: id, Mode: "claim"}), func(tx context.Context) error {
		var e error
		resource, e = s.repository.SetResourceManning(tx, domain.ResourceID(id), user.SubjectID)
		return e
	})
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}

func (s ResourceService) UnmanResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *ResourceResult, err error) {
	user := identity
	if err := support.Authorize(user, support.ActionManResource); err != nil {
		return nil, err
	}
	var resource *domain.Resource
	err = s.transactions.WithinTransaction(support.WithConsoleOperation(ctx, support.ConsoleOperation{Identity: identity, ResourceID: id, Mode: "release"}), func(tx context.Context) error {
		var e error
		resource, e = s.repository.ClearResourceManning(tx, domain.ResourceID(id), user.SubjectID)
		return e
	})
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}

func NewResourceService(repository ResourceRepository, logger *slog.Logger, tracer trace.Tracer, transactions TransactionManager) *ResourceService {
	return &ResourceService{repository: repository, logger: logger.With("layer", "application"), tracer: tracer, transactions: transactions}
}

func (s ResourceService) Terminal(ctx context.Context, identity support.Identity) (*ResourceResult, bool, error) {
	if !identity.Browser || identity.Role != support.RoleResponder {
		return nil, false, support.ErrUnauthorized
	}
	resource, claimed, err := s.repository.TerminalResource(ctx, identity)
	if err != nil {
		return nil, false, err
	}
	return fromDomainResource(resource), claimed, nil
}

// ConsoleState is read under the business transaction's locks. Human/session
// eligibility and vehicle authority remain separate from device identity.
type ConsoleState struct {
	Resource                                                       *domain.Resource
	Identity                                                       support.Identity
	ClaimedResourceID                                              *uuid.UUID
	SessionValid, SessionLocked, PreviousControllerLive, Requested bool
	AcceptedBy                                                     *uuid.UUID
}

func ValidateConsole(operation support.ConsoleOperation, evidence support.DeviceEvidence, state ConsoleState) error {
	if !state.SessionValid {
		return ErrUnauthenticated
	}
	if state.SessionLocked {
		return ErrSessionLocked
	}
	if state.Identity.SubjectID != operation.Identity.SubjectID || state.Identity.Role != operation.Identity.Role || state.Identity.AgencyID != operation.Identity.AgencyID {
		return support.ErrUnauthorized
	}
	if operation.Mode == "dispatch" {
		return nil
	}
	r := state.Resource
	if state.Identity.Role != support.RoleResponder || r == nil || r.ArchivedAtUTC != nil || !r.IsOperational || r.AgencyID != state.Identity.AgencyID || r.TailscaleNodeID == nil || evidence.NodeID == "" || *r.TailscaleNodeID != evidence.NodeID {
		return support.ErrUnauthorized
	}
	if state.AcceptedBy != nil && *state.AcceptedBy != state.Identity.SubjectID {
		return support.ErrUnauthorized
	}
	if operation.Mode == "claim" {
		if r.MannedByUserID != nil && *r.MannedByUserID != state.Identity.SubjectID && (state.Requested || state.AcceptedBy != nil || state.PreviousControllerLive) {
			return support.ErrConsoleConflict
		}
		return nil
	}
	if r.MannedByUserID == nil || *r.MannedByUserID != state.Identity.SubjectID || state.ClaimedResourceID == nil || *state.ClaimedResourceID != uuid.UUID(r.ID) {
		return support.ErrUnauthorized
	}
	return nil
}

func (s ResourceService) GetOperationalResource(ctx context.Context, identity support.Identity, id uuid.UUID) (_ *ResourceResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetOperationalResource")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	user := identity
	if err := support.Authorize(user, support.ActionReadResources); err != nil {
		return nil, err
	}
	resource, err := s.repository.GetResource(ctx, domain.ResourceID(id), resourceVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	return fromDomainResource(resource), nil
}

func (s ResourceService) ListVisibleResources(ctx context.Context, identity support.Identity, input ListResourcesCommand) (_ *ListResourcesResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.ListVisibleResources")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	user := identity
	if err := support.Authorize(user, support.ActionReadResources); err != nil {
		return nil, err
	}
	filter, err := toListResourcesDom(user, input)
	if err != nil {
		return nil, err
	}
	resources, nextCursor, err := s.repository.ListResources(ctx, filter)
	if err != nil {
		return nil, err
	}
	result := &ListResourcesResult{Resources: make([]ResourceResult, len(resources))}
	for i, resource := range resources {
		result.Resources[i] = *fromDomainResource(resource)
	}
	if nextCursor != nil {
		cursor, err := encodeResourceCursor(*nextCursor)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

func toListResourcesDom(user support.Identity, input ListResourcesCommand) (domain.ListResourcesDom, error) {
	if input.Limit < 1 || input.Limit > 100 {
		return domain.ListResourcesDom{}, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.ListResourcesDom{Scope: resourceVisibilityScope(user), AgencyID: input.AgencyID, Types: input.Types, IncidentID: input.IncidentID, Limit: input.Limit}
	if input.Availability != nil {
		switch *input.Availability {
		case "available":
			available := true
			filter.Available = &available
		case "unavailable":
			available := false
			filter.Available = &available
		default:
			return domain.ListResourcesDom{}, fmt.Errorf("%w: invalid availability %q", ErrInvalidEntry, *input.Availability)
		}
	}
	if input.Cursor != nil {
		cursor, err := decodeResourceCursor(*input.Cursor)
		if err != nil {
			return domain.ListResourcesDom{}, err
		}
		filter.Cursor = &cursor
	}
	return filter, nil
}

func resourceVisibilityScope(user support.Identity) domain.ResourceVisibilityScope {
	return domain.ResourceVisibilityScope{AgencyID: user.AgencyID, IncludeCoalitions: true}
}

type resourceCursorPayload struct {
	CreatedAtUTC time.Time `json:"createdAtUtc"`
	ID           uuid.UUID `json:"id"`
}

func encodeResourceCursor(cursor domain.ResourceCursor) (string, error) {
	encoded, err := json.Marshal(resourceCursorPayload{CreatedAtUTC: cursor.CreatedAtUTC, ID: uuid.UUID(cursor.ID)})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeResourceCursor(value string) (domain.ResourceCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return domain.ResourceCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	var payload resourceCursorPayload
	if err = json.Unmarshal(decoded, &payload); err != nil || payload.ID == uuid.Nil || payload.CreatedAtUTC.IsZero() {
		return domain.ResourceCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	return domain.ResourceCursor{CreatedAtUTC: payload.CreatedAtUTC, ID: domain.ResourceID(payload.ID)}, nil
}

func fromDomainResource(resource *domain.Resource) *ResourceResult {
	attributes := resource.Attributes
	if len(attributes) == 0 {
		attributes = json.RawMessage("{}")
	}
	availability := "unavailable"
	if resource.IsAvailable {
		availability = "available"
	}
	operationalStatus := "nonoperational"
	if resource.IsOperational {
		operationalStatus = "operational"
	}
	return &ResourceResult{ID: uuid.UUID(resource.ID), AgencyID: resource.AgencyID, DisplayName: resource.DisplayName, CanonicalType: resource.CanonicalType, Availability: availability, OperationalStatus: operationalStatus, MannedByUserID: resource.MannedByUserID, TailscaleNodeID: resource.TailscaleNodeID, Attributes: attributes, CreatedAtUTC: resource.CreatedAtUTC, UpdatedAtUTC: resource.UpdatedAtUTC}
}
