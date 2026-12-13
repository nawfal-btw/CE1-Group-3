package application

import (
	"context"
	"fmt"
	"log/slog"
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
	OwnerUserID uuid.UUID
	Type        string
	Priority    string
	Description Option[string]
	Location    Location
}
type PatchIncidentCommand struct {
	ID          uuid.UUID
	Type        Option[string]
	Priority    Option[string]
	Location    Location
	Description Option[string]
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

type ListIncidentsCommand struct {
	Statuses      []string
	OwnerAgencyID *uuid.UUID
	Priorities    []string
	Types         []string
}

type ListIncidentsResult struct {
	Incidents []*domain.Incident
}

type Location struct {
	Latitude            Option[float64]
	Longitude           Option[float64]
	Address             Option[string]
	LocationDescription Option[string]
}

type IncidentService struct {
	incidentRepository IncidentRepository
	userRepository     UserRepository
	logger             *slog.Logger
	tracer             trace.Tracer
}
type IncidentRepository interface {
	GetIncident(context.Context, domain.IncidentID, domain.IncidentVisibilityScope) (*domain.Incident, error)
	ListIncidents(context.Context, domain.ListIncidentsDom) ([]*domain.Incident, error)
	GetIncidentOptions(context.Context) (domain.IncidentOptions, error)
	CreateIncident(context.Context, *domain.CreateIncidentDom, domain.IncidentOptions) (*domain.Incident, error)
	PatchIncident(context.Context, *domain.PatchIncidentDom, domain.IncidentOptions) (*domain.Incident, error)
	TransitionIncident(context.Context, domain.IncidentID, domain.IncidentAction, uuid.UUID) (*domain.Incident, error)
}

func (s IncidentService) GetIncidentOptions(ctx context.Context, identity support.Identity) (_ domain.IncidentOptions, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetIncidentOptions")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	if identity.SubjectID == uuid.Nil {
		return domain.IncidentOptions{}, support.ErrUnauthorized
	}

	options, err := s.incidentRepository.GetIncidentOptions(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident options lookup failed", "error", err)
		return domain.IncidentOptions{}, err
	}
	return options, nil
}

func NewIncidentService(incidentRepository IncidentRepository, userRepository UserRepository, logger *slog.Logger, tracer trace.Tracer) *IncidentService {
	return &IncidentService{
		incidentRepository: incidentRepository,
		userRepository:     userRepository,
		logger:             logger.With("layer", "application"),
		tracer:             tracer}
}

func (s IncidentService) CreateIncident(ctx context.Context, identity support.Identity, createIncidentCmd CreateIncidentCommand) (_ *domain.Incident, err error) {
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
	return incidentDom, nil

}

func (s IncidentService) PatchIncident(ctx context.Context, identity support.Identity, patchIncidentCmd PatchIncidentCommand) (_ *domain.Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.PatchIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.userRepository, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionEditIncident); err != nil {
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
	return incidentDom, nil
}

func (s IncidentService) GetIncident(ctx context.Context, identity support.Identity, id uuid.UUID) (result *domain.Incident, err error) {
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
	return incident, nil
}

func (s IncidentService) ResolveIncident(ctx context.Context, identity support.Identity, command ResolveIncidentCommand) (*domain.Incident, error) {
	return s.transitionIncident(ctx, identity, command.ID, support.ActionResolveIncident, domain.IncidentActionResolve)
}

func (s IncidentService) CancelIncident(ctx context.Context, identity support.Identity, command CancelIncidentCommand) (*domain.Incident, error) {
	return s.transitionIncident(ctx, identity, command.ID, support.ActionCancelIncident, domain.IncidentActionCancel)
}

func (s IncidentService) CloseIncident(ctx context.Context, identity support.Identity, command CloseIncidentCommand) (*domain.Incident, error) {
	return s.transitionIncident(ctx, identity, command.ID, support.ActionCloseIncident, domain.IncidentActionClose)
}

func (s IncidentService) transitionIncident(ctx context.Context, identity support.Identity, id uuid.UUID, authorizationAction support.Action, transitionAction domain.IncidentAction) (_ *domain.Incident, err error) {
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
	return transitioned, nil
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
	incidents, err := s.incidentRepository.ListIncidents(ctx, filter)
	if err != nil {
		s.logger.WarnContext(ctx, "incident error", "user_id", identity.SubjectID, "error", err)
		return nil, err
	}
	return &ListIncidentsResult{Incidents: incidents}, nil
}

func (s IncidentService) toListIncidentsDom(ctx context.Context, user *domain.User, input ListIncidentsCommand) (domain.ListIncidentsDom, error) {
	filter := domain.ListIncidentsDom{OwnerAgencyID: input.OwnerAgencyID}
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

func toPatchIncidentDom(input PatchIncidentCommand) domain.PatchIncidentDom {
	return domain.PatchIncidentDom{
		ID:          input.ID, // the repository looks the incident up by this ID
		Type:        toDomainOption(input.Type, func(value string) domain.IncidentType { return domain.IncidentType(value) }),
		Priority:    toDomainOption(input.Priority, func(value string) domain.IncidentPriority { return domain.IncidentPriority(value) }),
		Description: toDomainOption(input.Description, func(value string) string { return value }),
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
		OwnerUserID:     input.OwnerUserID,
		OwnerAgencyID:   ownerAgencyID,
		CreatedByUserID: createdByUserID,
		Type:            domain.IncidentType(input.Type),
		Priority:        domain.IncidentPriority(input.Priority),
		Description:     toDomainOption(input.Description, func(value string) string { return value }),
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
