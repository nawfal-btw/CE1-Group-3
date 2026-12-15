package application

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

type Option[T any] struct {
	Value *T
	Set   bool
}

type CreateIncidentCommand struct {
	OwnerUserID        uuid.UUID
	Type               string
	Priority           string
	Description        Option[string]
	Location           Location
	ProximateLandmarks Option[[]string]
}
type PatchIncidentCommand struct {
	ID                 uuid.UUID
	Type               Option[string]
	Priority           Option[string]
	Location           Location
	Description        Option[string]
	ProximateLandmarks Option[[]string]
}

type ResolveIncidentCommand struct {
	ID uuid.UUID
}

type CancelIncidentCommand struct {
	ID uuid.UUID
}

type CloseIncidentCommand struct {
	ID uuid.UUID
}

type IncidentResult struct {
	ID                 uuid.UUID
	OwnerUserID        uuid.UUID
	OwnerAgencyID      uuid.UUID
	CreatedByUserID    uuid.UUID
	Status             string
	Type               string
	Priority           string
	Description        Option[string]
	Location           Location
	ProximateLandmarks []string
	CreatedAtUTC       time.Time
	UpdatedAtUTC       time.Time
	ResolvedAtUTC      *time.Time
	CancelledAtUTC     *time.Time
	ClosedAtUTC        *time.Time
	Version            int64
}

type IncidentOptionsResult struct {
	Types      []string
	Priorities []string
}

type ListIncidentsCommand struct {
	Statuses      []string
	OwnerAgencyID *uuid.UUID
	Priorities    []string
	Types         []string
	Limit         int
	Cursor        *string
}

type ListIncidentsResult struct {
	Incidents  []IncidentResult
	NextCursor *string
}

type Location struct {
	Latitude            Option[float64]
	Longitude           Option[float64]
	Address             Option[string]
	LocationDescription Option[string]
}

type incidentSubscriber struct {
	ch       chan IncidentResult
	userID   uuid.UUID
	agencyID uuid.UUID
	role     support.Role
}

type IncidentService struct {
	mu                 sync.RWMutex
	subscribers        map[chan IncidentResult]*incidentSubscriber
	incidentRepository IncidentRepository
	userRepository     UserRepository
	logger             *slog.Logger
	tracer             trace.Tracer
}

type IncidentRepository interface {
	GetIncident(context.Context, domain.IncidentID, domain.IncidentVisibilityScope) (*domain.Incident, error)
	ListIncidents(context.Context, domain.ListIncidentsDom) ([]*domain.Incident, *domain.IncidentCursor, error)
	GetIncidentOptions(context.Context) (domain.IncidentOptions, error)
	CreateIncident(context.Context, *domain.CreateIncidentDom, domain.IncidentOptions) (*domain.Incident, error)
	PatchIncident(context.Context, *domain.PatchIncidentDom, domain.IncidentOptions) (*domain.Incident, error)
	TransitionIncident(context.Context, domain.IncidentID, domain.IncidentAction, uuid.UUID) (*domain.Incident, error)
}

func (s IncidentService) GetIncidentOptions(ctx context.Context, identity support.Identity) (_ *IncidentOptionsResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetIncidentOptions")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	if identity.SubjectID == uuid.Nil {
		return nil, support.ErrUnauthorized
	}

	options, err := s.incidentRepository.GetIncidentOptions(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident options lookup failed", "error", err)
		return nil, err
	}
	result := &IncidentOptionsResult{
		Types:      make([]string, len(options.Types)),
		Priorities: make([]string, len(options.Priorities)),
	}
	for i, incidentType := range options.Types {
		result.Types[i] = string(incidentType)
	}
	for i, priority := range options.Priorities {
		result.Priorities[i] = string(priority)
	}
	return result, nil
}

func NewIncidentService(incidentRepository IncidentRepository, userRepository UserRepository, logger *slog.Logger, tracer trace.Tracer) *IncidentService {
	return &IncidentService{
		incidentRepository: incidentRepository,
		userRepository:     userRepository,
		subscribers:        make(map[chan IncidentResult]*incidentSubscriber),
		logger:             logger.With("layer", "application"),
		tracer:             tracer}
}

func (s *IncidentService) CreateIncident(ctx context.Context, identity support.Identity, createIncidentCmd CreateIncidentCommand) (_ *IncidentResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.CreateIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionCreateIncident); err != nil {
		s.logger.WarnContext(ctx, "incident creation denied", "error", err)
		return nil, err
	}
	options, err := s.incidentRepository.GetIncidentOptions(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident options lookup failed", "error", err)
		return nil, err
	}
	if err = domain.ValidateIncidentValues(
		domain.IncidentType(createIncidentCmd.Type),
		domain.IncidentPriority(createIncidentCmd.Priority),
		options,
	); err != nil {
		return nil, err
	}

	owner, err := loadUser(ctx, s.userRepository, support.Identity{SubjectID: createIncidentCmd.OwnerUserID})
	if err != nil {
		s.logger.WarnContext(ctx, "incident owner not found", "owner_user_id", createIncidentCmd.OwnerUserID, "error", err)
		return nil, err
	}
	if support.Role(owner.Role) != support.RoleDispatcher {
		return nil, fmt.Errorf("%w: incident owner must be a dispatcher", ErrInvalidEntry)
	}
	sharedCoalition, err := s.userRepository.AgenciesShareCoalition(ctx, user.AgencyID, owner.AgencyID)
	if err != nil {
		return nil, err
	}
	if !sharedCoalition {
		return nil, domain.ErrNotFound
	}
	createIncidentDom := toCreateIncidentDom(createIncidentCmd, identity.SubjectID, owner.AgencyID)

	incidentDom, err := s.incidentRepository.CreateIncident(ctx, &createIncidentDom, options)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident storage failed", "error", err)
		return nil, err
	}
	incidentResponse := fromDomainIncident(incidentDom)
	s.publish(*incidentResponse)
	return incidentResponse, nil

}

func (s *IncidentService) PatchIncident(ctx context.Context, identity support.Identity, patchIncidentCmd PatchIncidentCommand) (_ *IncidentResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.PatchIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), patchAction(patchIncidentCmd)); err != nil {
		s.logger.WarnContext(ctx, "incident patch denied", "incident_id", patchIncidentCmd.ID, "error", err)
		return nil, err
	}
	incident, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(patchIncidentCmd.ID), incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if incident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	options, err := s.incidentRepository.GetIncidentOptions(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident options lookup failed", "error", err)
		return nil, err
	}
	if patchIncidentCmd.Type.Set {
		if patchIncidentCmd.Type.Value == nil {
			return nil, domain.ValidateIncidentTypeValue("", options.Types)
		}
		if err = domain.ValidateIncidentTypeValue(domain.IncidentType(*patchIncidentCmd.Type.Value), options.Types); err != nil {
			return nil, err
		}
	}
	if patchIncidentCmd.Priority.Set {
		if patchIncidentCmd.Priority.Value == nil {
			return nil, domain.ValidateIncidentPriorityValue("", options.Priorities)
		}
		if err = domain.ValidateIncidentPriorityValue(domain.IncidentPriority(*patchIncidentCmd.Priority.Value), options.Priorities); err != nil {
			return nil, err
		}
	}

	patchIncidentDom := toPatchIncidentDom(patchIncidentCmd)
	incidentDom, err := s.incidentRepository.PatchIncident(ctx, &patchIncidentDom, options)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident not found", "incident_id", patchIncidentCmd.ID, "error", err)
		return nil, err
	}
	result := fromDomainIncident(incidentDom)
	s.publish(*result)
	return result, nil
}

func (s IncidentService) GetIncident(ctx context.Context, identity support.Identity, id uuid.UUID) (result *IncidentResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadIncidents); err != nil {
		return nil, err
	}
	incident, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(id), incidentVisibilityScope(user))
	if err != nil {
		s.logger.WarnContext(ctx, "incident not found", "incident_id", id, "error", err)
		return nil, err
	}
	return fromDomainIncident(incident), nil
}

func (s *IncidentService) ResolveIncident(ctx context.Context, identity support.Identity, command ResolveIncidentCommand) (*IncidentResult, error) {
	return s.transitionIncident(ctx, identity, command.ID, support.ActionResolveIncident, domain.IncidentActionResolve)
}

func (s *IncidentService) CancelIncident(ctx context.Context, identity support.Identity, command CancelIncidentCommand) (*IncidentResult, error) {
	return s.transitionIncident(ctx, identity, command.ID, support.ActionCancelIncident, domain.IncidentActionCancel)
}

func (s *IncidentService) CloseIncident(ctx context.Context, identity support.Identity, command CloseIncidentCommand) (*IncidentResult, error) {
	return s.transitionIncident(ctx, identity, command.ID, support.ActionCloseIncident, domain.IncidentActionClose)
}

func (s *IncidentService) transitionIncident(ctx context.Context, identity support.Identity, id uuid.UUID, authorizationAction support.Action, transitionAction domain.IncidentAction) (_ *IncidentResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.TransitionIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), authorizationAction); err != nil {
		return nil, err
	}
	incident, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(id), incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if incident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	transitioned, err := s.incidentRepository.TransitionIncident(ctx, domain.IncidentID(id), transitionAction, identity.SubjectID)
	if err != nil {
		return nil, err
	}
	result := fromDomainIncident(transitioned)
	s.publish(*result)
	return result, nil
}

func (s IncidentService) ListIncidents(ctx context.Context, identity support.Identity, input ListIncidentsCommand) (_ *ListIncidentsResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.ListIncidents")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadIncidents); err != nil {
		return nil, err
	}
	filter, err := s.toListIncidentsDom(ctx, user, input)
	if err != nil {
		return nil, err
	}
	incidents, nextCursor, err := s.incidentRepository.ListIncidents(ctx, filter)
	if err != nil {
		s.logger.WarnContext(ctx, "incident error", "user_id", identity.SubjectID, "error", err)
		return nil, err
	}
	result := &ListIncidentsResult{Incidents: make([]IncidentResult, len(incidents))}
	for i, n := range incidents {
		result.Incidents[i] = *fromDomainIncident(n)
	}
	if nextCursor != nil {
		cursor, err := encodeIncidentCursor(*nextCursor)
		if err != nil {
			return nil, err
		}
		result.NextCursor = &cursor
	}
	return result, nil
}

func (s IncidentService) toListIncidentsDom(ctx context.Context, user *domain.User, input ListIncidentsCommand) (domain.ListIncidentsDom, error) {
	if input.Limit < 1 || input.Limit > 100 {
		return domain.ListIncidentsDom{}, fmt.Errorf("%w: limit must be between 1 and 100", ErrInvalidEntry)
	}
	filter := domain.ListIncidentsDom{OwnerAgencyID: input.OwnerAgencyID, Limit: input.Limit}
	filter.Scope = incidentVisibilityScope(user)
	for _, status := range input.Statuses {
		parsed := domain.IncidentStatus(status)
		if parsed != domain.IncidentStatusOpen && parsed != domain.IncidentStatusInProgress && parsed != domain.IncidentStatusResolved && parsed != domain.IncidentStatusCancelled && parsed != domain.IncidentStatusClosed {
			return domain.ListIncidentsDom{}, fmt.Errorf("%w: invalid incident status %q", ErrInvalidEntry, status)
		}
		filter.Statuses = append(filter.Statuses, parsed)
	}
	if len(input.Priorities) > 0 || len(input.Types) > 0 {
		options, err := s.incidentRepository.GetIncidentOptions(ctx)
		if err != nil {
			return domain.ListIncidentsDom{}, err
		}
		for _, priority := range input.Priorities {
			value := domain.IncidentPriority(priority)
			if err := domain.ValidateIncidentPriorityValue(value, options.Priorities); err != nil {
				return domain.ListIncidentsDom{}, err
			}
			filter.Priorities = append(filter.Priorities, value)
		}
		for _, incidentType := range input.Types {
			value := domain.IncidentType(incidentType)
			if err := domain.ValidateIncidentTypeValue(value, options.Types); err != nil {
				return domain.ListIncidentsDom{}, err
			}
			filter.Types = append(filter.Types, value)
		}
	}
	if input.Cursor != nil {
		cursor, err := decodeIncidentCursor(*input.Cursor)
		if err != nil {
			return domain.ListIncidentsDom{}, err
		}
		filter.Cursor = &cursor
	}
	return filter, nil
}

func incidentVisibilityScope(user *domain.User) domain.IncidentVisibilityScope {
	switch support.Role(user.Role) {
	case support.RoleDispatcher, support.RoleCallTaker:
		return domain.IncidentVisibilityScope{AgencyID: user.AgencyID, IncludeCoalitions: true}
	case support.RoleResponder:
		return domain.IncidentVisibilityScope{UserID: user.ID, IncludeInvolvement: true}
	default:
		return domain.IncidentVisibilityScope{}
	}
}

type incidentCursorPayload struct {
	CreatedAtUTC time.Time `json:"createdAtUtc"`
	ID           uuid.UUID `json:"id"`
}

func encodeIncidentCursor(cursor domain.IncidentCursor) (string, error) {
	encoded, err := json.Marshal(incidentCursorPayload{CreatedAtUTC: cursor.CreatedAtUTC, ID: uuid.UUID(cursor.ID)})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeIncidentCursor(value string) (domain.IncidentCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return domain.IncidentCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	var payload incidentCursorPayload
	if err = json.Unmarshal(decoded, &payload); err != nil || payload.ID == uuid.Nil || payload.CreatedAtUTC.IsZero() {
		return domain.IncidentCursor{}, fmt.Errorf("%w: invalid cursor", ErrInvalidEntry)
	}
	return domain.IncidentCursor{CreatedAtUTC: payload.CreatedAtUTC, ID: domain.IncidentID(payload.ID)}, nil
}

// patchAction distinguishes description-only edits from other edits for future policy expansion.
// The current policy permits both actions only to dispatchers.
func patchAction(input PatchIncidentCommand) support.Action {
	location := input.Location
	if input.Type.Set || input.Priority.Set ||
		location.Latitude.Set || location.Longitude.Set || location.Address.Set || location.LocationDescription.Set {
		return support.ActionEditIncident
	}
	return support.ActionEditIncidentDescription
}

func toPatchIncidentDom(input PatchIncidentCommand) domain.PatchIncidentDom {
	return domain.PatchIncidentDom{
		ID:          input.ID, // the repository looks the incident up by this ID
		Type:        toDomainOption(input.Type, func(value string) domain.IncidentType { return domain.IncidentType(value) }),
		Priority:    toDomainOption(input.Priority, func(value string) domain.IncidentPriority { return domain.IncidentPriority(value) }),
		Description: toDomainOption(input.Description, func(value string) string { return value }),
		ProximateLandmarks: toDomainOption(input.ProximateLandmarks, func(value []string) []string {
			return value
		}),
		Location: domain.Location{
			Latitude:            toDomainOption(input.Location.Latitude, func(value float64) float64 { return value }),
			Longitude:           toDomainOption(input.Location.Longitude, func(value float64) float64 { return value }),
			Address:             toDomainOption(input.Location.Address, func(value string) string { return value }),
			LocationDescription: toDomainOption(input.Location.LocationDescription, func(value string) string { return value }),
		},
	}
}
func toCreateIncidentDom(input CreateIncidentCommand, createdByUserID, ownerAgencyID uuid.UUID) domain.CreateIncidentDom {
	return domain.CreateIncidentDom{
		OwnerUserID:        input.OwnerUserID,
		OwnerAgencyID:      ownerAgencyID,
		CreatedByUserID:    createdByUserID,
		Type:               domain.IncidentType(input.Type),
		Priority:           domain.IncidentPriority(input.Priority),
		Description:        toDomainOption(input.Description, func(value string) string { return value }),
		ProximateLandmarks: toDomainOption(input.ProximateLandmarks, func(value []string) []string { return value }),
		Location: domain.Location{
			Latitude:            toDomainOption(input.Location.Latitude, func(value float64) float64 { return value }),
			Longitude:           toDomainOption(input.Location.Longitude, func(value float64) float64 { return value }),
			Address:             toDomainOption(input.Location.Address, func(value string) string { return value }),
			LocationDescription: toDomainOption(input.Location.LocationDescription, func(value string) string { return value }),
		},
	}
}

func toDomainOption[Input, Output any](option Option[Input], convert func(Input) Output) domain.Option[Output] {
	result := domain.Option[Output]{Set: option.Set}
	if option.Value != nil {
		value := convert(*option.Value)
		result.Value = &value
	}
	return result
}

func fromDomainIncident(incident *domain.Incident) *IncidentResult {
	return &IncidentResult{
		ID:              uuid.UUID(incident.ID),
		OwnerUserID:     incident.OwnerUserID,
		OwnerAgencyID:   incident.OwnerAgencyID,
		CreatedByUserID: incident.CreatedByUserID,
		Status:          string(incident.Status),
		Type:            string(incident.Type),
		Priority:        string(incident.Priority),
		Description:     fromDomainOption(incident.Description, func(value string) string { return value }),
		ProximateLandmarks: func() []string {
			if incident.ProximateLandmarks.Value == nil {
				return nil
			}
			return *incident.ProximateLandmarks.Value
		}(),
		CreatedAtUTC:   incident.CreatedAtUTC,
		UpdatedAtUTC:   incident.UpdatedAtUTC,
		ResolvedAtUTC:  incident.ResolvedAtUTC,
		CancelledAtUTC: incident.CancelledAtUTC,
		ClosedAtUTC:    incident.ClosedAtUTC,
		Version:        incident.Version,
		Location: Location{
			Latitude:            fromDomainOption(incident.Location.Latitude, func(value float64) float64 { return value }),
			Longitude:           fromDomainOption(incident.Location.Longitude, func(value float64) float64 { return value }),
			Address:             fromDomainOption(incident.Location.Address, func(value string) string { return value }),
			LocationDescription: fromDomainOption(incident.Location.LocationDescription, func(value string) string { return value }),
		},
	}
}

func fromDomainOption[Domain, Output any](option domain.Option[Domain], convert func(Domain) Output) Option[Output] {
	result := Option[Output]{Set: option.Set}
	if option.Value != nil {
		value := convert(*option.Value)
		result.Value = &value
	}
	return result
}

func (s *IncidentService) SubscribeIncident(ctx context.Context, identity support.Identity) (<-chan IncidentResult, func(), error) {
	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, nil, err
	}

	ch := make(chan IncidentResult, 16)
	sub := &incidentSubscriber{
		ch:       ch,
		userID:   user.ID,
		agencyID: user.AgencyID,
		role:     support.Role(user.Role),
	}

	s.mu.Lock()
	s.subscribers[ch] = sub
	s.mu.Unlock()

	unsubscribe := func() {
		s.mu.Lock()
		delete(s.subscribers, ch)
		s.mu.Unlock()
		// Do not close(ch): publish may still race a send; stream exits via request context.
	}

	return ch, unsubscribe, nil
}

func incidentVisibleToSubscriber(result IncidentResult, sub *incidentSubscriber) bool {
	switch sub.role {
	case support.RoleDispatcher, support.RoleCallTaker:
		return result.OwnerAgencyID == sub.agencyID
	case support.RoleResponder:
		return result.OwnerUserID == sub.userID
	default:
		return false
	}
}

func (s *IncidentService) publish(result IncidentResult) {
	s.mu.RLock()
	subs := make([]*incidentSubscriber, 0, len(s.subscribers))
	for _, sub := range s.subscribers {
		if incidentVisibleToSubscriber(result, sub) {
			subs = append(subs, sub)
		}
	}
	s.mu.RUnlock()

	for _, sub := range subs {
		select {
		case sub.ch <- result:
		default:
			// Slow subscriber: skip so writes are not blocked.
		}
	}
}
