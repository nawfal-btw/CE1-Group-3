package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
)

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

type IncidentService struct {
	store  *postgres.Store
	logger *slog.Logger
	tracer trace.Tracer
}

func (s IncidentService) GetIncidentOptions(ctx context.Context, identity support.Identity) (_ domain.IncidentOptions, err error) {
	ctx, span := s.tracer.Start(ctx, "application.get_incident_options")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	if identity.SubjectID == uuid.Nil {
		return domain.IncidentOptions{}, support.ErrUnauthorized
	}

	options, err := s.store.GetIncidentOptions(ctx)
	if err != nil {
		support.Logger(ctx, s.logger).ErrorContext(ctx, "incident options lookup failed", "error", err)
		return domain.IncidentOptions{}, err
	}
	return options, nil
}

func NewIncidentService(store *postgres.Store, logger *slog.Logger, tracer trace.Tracer) *IncidentService {
	return &IncidentService{store: store, logger: logger.With("layer", "application", "component", "application"), tracer: tracer}
}

func (s IncidentService) CreateIncident(ctx context.Context, identity support.Identity, createIncidentDom domain.CreateIncidentDom) (_ *domain.Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.create_incident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionCreateIncident); err != nil {
		support.Logger(ctx, s.logger).WarnContext(ctx, "incident creation denied", "error", err)
		return nil, err
	}
	options, err := s.store.GetIncidentOptions(ctx)
	if err != nil {
		support.Logger(ctx, s.logger).ErrorContext(ctx, "incident options lookup failed", "error", err)
		return nil, err
	}
	if err = domain.ValidateIncidentValues(
		createIncidentDom.Type,
		createIncidentDom.Priority,
		options,
	); err != nil {
		return nil, err
	}

	owner, err := s.store.GetDispatcherDirectoryEntry(ctx, createIncidentDom.OwnerUserID, domain.DispatcherDirectoryPolicy{})
	if err != nil {
		support.Logger(ctx, s.logger).WarnContext(ctx, "incident owner not found", "owner_user_id", createIncidentDom.OwnerUserID, "error", err)
		return nil, err
	}
	createIncidentDom.CreatedByUserID = identity.SubjectID
	createIncidentDom.OwnerAgencyID = owner.AgencyID
	incidentDom, err := s.store.CreateIncident(ctx, &createIncidentDom, options)
	if err != nil {
		support.Logger(ctx, s.logger).ErrorContext(ctx, "incident storage failed", "error", err)
		return nil, err
	}
	return incidentDom, nil

}

func (s IncidentService) PatchIncident(ctx context.Context, identity support.Identity, patchIncidentDom domain.PatchIncidentDom) (_ *domain.Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.patch_incident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionEditIncident); err != nil {
		support.Logger(ctx, s.logger).WarnContext(ctx, "incident patch denied", "incident_id", patchIncidentDom.ID, "error", err)
		return nil, err
	}
	incident, err := s.store.GetIncident(ctx, domain.IncidentID(patchIncidentDom.ID), incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if incident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	options, err := s.store.GetIncidentOptions(ctx)
	if err != nil {
		support.Logger(ctx, s.logger).ErrorContext(ctx, "incident options lookup failed", "error", err)
		return nil, err
	}
	if patchIncidentDom.Type.Set {
		if patchIncidentDom.Type.Value == nil {
			return nil, domain.ValidateIncidentTypeValue("", options.Types)
		}
		if err = domain.ValidateIncidentTypeValue(*patchIncidentDom.Type.Value, options.Types); err != nil {
			return nil, err
		}
	}
	if patchIncidentDom.Priority.Set {
		if patchIncidentDom.Priority.Value == nil {
			return nil, domain.ValidateIncidentPriorityValue("", options.Priorities)
		}
		if err = domain.ValidateIncidentPriorityValue(*patchIncidentDom.Priority.Value, options.Priorities); err != nil {
			return nil, err
		}
	}

	incidentDom, err := s.store.PatchIncident(ctx, &patchIncidentDom, options)
	if err != nil {
		support.Logger(ctx, s.logger).ErrorContext(ctx, "incident not found", "incident_id", patchIncidentDom.ID, "error", err)
		return nil, err
	}
	return incidentDom, nil
}

func (s IncidentService) GetIncident(ctx context.Context, identity support.Identity, id uuid.UUID) (result *domain.Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.get_incident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), support.ActionReadIncidents); err != nil {
		return nil, err
	}
	incident, err := s.store.GetIncident(ctx, domain.IncidentID(id), incidentVisibilityScope(user))
	if err != nil {
		support.Logger(ctx, s.logger).WarnContext(ctx, "incident not found", "incident_id", id, "error", err)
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
	ctx, span := s.tracer.Start(ctx, "application.transition_incident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	user, err := loadUser(ctx, s.store, identity)
	if err != nil {
		return nil, err
	}
	if err = support.Authorize(support.Role(user.Role), authorizationAction); err != nil {
		return nil, err
	}
	incident, err := s.store.GetIncident(ctx, domain.IncidentID(id), incidentVisibilityScope(user))
	if err != nil {
		return nil, err
	}
	if incident.OwnerUserID != user.ID {
		return nil, support.ErrUnauthorized
	}
	transitioned, err := s.store.TransitionIncident(ctx, domain.IncidentID(id), transitionAction, identity.SubjectID)
	if err != nil {
		return nil, err
	}
	return transitioned, nil
}

func (s IncidentService) ListIncidents(ctx context.Context, identity support.Identity, input ListIncidentsCommand) (_ *ListIncidentsResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.list_incidents")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	user, err := loadUser(ctx, s.store, identity)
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
	incidents, err := s.store.ListIncidents(ctx, filter)
	if err != nil {
		support.Logger(ctx, s.logger).WarnContext(ctx, "incident error", "user_id", identity.SubjectID, "error", err)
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
		options, err := s.store.GetIncidentOptions(ctx)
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
		return domain.IncidentVisibilityScope{AgencyID: user.AgencyID}
	case support.RoleResponder:
		return domain.IncidentVisibilityScope{UserID: user.ID, IncludeInvolvement: true}
	default:
		return domain.IncidentVisibilityScope{}
	}
}
