package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/observability"
	repository "github.com/nawfal-btw/CE1-Group-3/apps/internal/repository/postgres"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

type Option[T any] struct {
	Value *T
	Set   bool
}

type CreateIncidentCommand struct {
	Type        Option[int16]
	Priority    Option[int8]
	Location    Location
	Description Option[string]
}
type PatchIncidentCommand struct {
	ID          uuid.UUID
	Type        Option[int16]
	Status      Option[int8]
	Priority    Option[int8]
	Location    Location
	Description Option[string]
}

type Incident struct {
	ID          uuid.UUID
	Type        Option[int16]
	Status      Option[int8]
	Priority    Option[int8]
	Location    Location
	Description Option[string]
}

type Location struct {
	Latitude            Option[float64]
	Longitude           Option[float64]
	Address             Option[string]
	LocationDescription Option[string]
}

type IncidentRepository interface {
	PostIncident(context.Context, *domain.Incident) error
	PatchIncident(context.Context, *domain.Incident) (bool, error)
	GetIncident(context.Context, domain.IncidentID) (*domain.Incident, bool, error)
}

type IncidentService struct {
	incidentRepository *repository.IncidentRepository
	logger             *slog.Logger
	tracer             trace.Tracer
	metric             metric.Meter
}

func NewIncidentService(incidentRepository *repository.IncidentRepository, logger *slog.Logger, tracer trace.Tracer, meter metric.Meter) *IncidentService {
	return &IncidentService{
		incidentRepository: incidentRepository,
		logger:             logger.With("layer", "application"),
		tracer:             tracer,
		metric:             meter}
}

func (s IncidentService) PostIncident(ctx context.Context, identity Identity, input CreateIncidentCommand) (result *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.PostIncident")
	defer func(start time.Time) { observability.EndSpan(span, err) }(time.Now())

	if err = authorize(identity, ActionCreateIncident); err != nil {
		s.logger.WarnContext(ctx, "incident creation denied", "error", err)
		return nil, err
	}
	createIncidentDom := toCreateIncidentDom(input)
	incident, err := domain.PostIncident(createIncidentDom)
	if err != nil {
		s.logger.WarnContext(ctx, "incident validation failed", "error", err)
		return nil, err
	}
	if err = s.incidentRepository.PostIncident(ctx, incident); err != nil {
		s.logger.ErrorContext(ctx, "incident storage failed", "incident_id", incident.ID, "error", err)
		return nil, err
	}
	s.logger.InfoContext(ctx, "incident posted", "incident_id", incident.ID)
	return fromDomainIncident(incident), nil
}

func (s IncidentService) PatchIncident(ctx context.Context, identity Identity, input PatchIncidentCommand) (result *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.PatchIncident")
	defer func(start time.Time) { observability.EndSpan(span, err) }(time.Now())

	logger := observability.AddPersistentAttributes(ctx, s.logger, "application")
	if err = authorize(identity, patchAction(input)); err != nil {
		logger.WarnContext(ctx, "incident patch denied", "incident_id", input.ID, "error", err)
		return nil, err
	}
	incident, found, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(input.ID))
	if err != nil {
		logger.WarnContext(ctx, "incident not available for patch", "incident_id", input.ID, "error", err)
		return nil, err
	}
	if !found {
		logger.WarnContext(ctx, "incident not available for patch", "incident_id", input.ID)
		return nil, ErrNotFound
	}
	patchIncidentDom := toPatchIncidentDom(input)
	incident, err = domain.PatchIncident(patchIncidentDom, incident)
	if err != nil {
		return nil, err
	}
	if found, err = s.incidentRepository.PatchIncident(ctx, incident); err != nil {
		logger.ErrorContext(ctx, "incident update failed", "incident_id", incident.ID, "error", err)
		return nil, err
	}
	if !found {
		logger.WarnContext(ctx, "incident update did not find incident", "incident_id", incident.ID)
		return nil, ErrNotFound
	}
	logger.InfoContext(ctx, "incident patched", "incident_id", incident.ID)
	return fromDomainIncident(incident), nil
}

func (s IncidentService) GetIncident(ctx context.Context, identity Identity, id uuid.UUID) (result *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetIncident")
	defer func(start time.Time) { observability.EndSpan(span, err) }(time.Now())

	logger := observability.AddPersistentAttributes(ctx, s.logger, "application")
	incident, found, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(id))
	if err != nil {
		logger.WarnContext(ctx, "incident not found", "incident_id", id, "error", err)
		return nil, err
	}
	if !found {
		logger.WarnContext(ctx, "incident not found", "incident_id", id)
		return nil, ErrNotFound
	}
	domainCtx, domainSpan := s.tracer.Start(ctx, "domain.GetIncident")
	incident, domainErr := domain.GetIncident(incident)

	observability.EndSpan(domainSpan, domainErr)
	if domainErr != nil {
		observability.AddPersistentAttributes(domainCtx, s.logger, "domain").ErrorContext(domainCtx, "stored incident failed validation", "incident_id", id, "error", domainErr)
		return nil, domainErr
	}
	return fromDomainIncident(incident), nil
}

// patchAction says which permission a patch needs: changing only the description is allowed to
// more roles (dispatcher and operator) than changing any other field (dispatcher only).
func patchAction(input PatchIncidentCommand) Action {
	location := input.Location
	if input.Type.Set || input.Status.Set || input.Priority.Set ||
		location.Latitude.Set || location.Longitude.Set || location.Address.Set || location.LocationDescription.Set {
		return ActionEditIncident
	}
	return ActionEditIncidentDescription
}

func outcomeFromError(err error) string {
	if err == nil {
		return "success"
	}
	if errors.Is(err, ErrUnauthorized) {
		return "denied"
	}
	return "failed"
}

func toPatchIncidentDom(input PatchIncidentCommand) domain.PatchIncidentDom {
	return domain.PatchIncidentDom{
		Type:        toDomainOption(input.Type, func(value int16) domain.IncidentType { return domain.IncidentType(value) }),
		Priority:    toDomainOption(input.Priority, func(value int8) domain.IncidentPriority { return domain.IncidentPriority(value) }),
		Description: toDomainOption(input.Description, func(value string) string { return value }),
		Location: domain.Location{
			Latitude:            toDomainOption(input.Location.Latitude, func(value float64) float64 { return value }),
			Longitude:           toDomainOption(input.Location.Longitude, func(value float64) float64 { return value }),
			Address:             toDomainOption(input.Location.Address, func(value string) string { return value }),
			LocationDescription: toDomainOption(input.Location.LocationDescription, func(value string) string { return value }),
		},
	}
}
func toCreateIncidentDom(input CreateIncidentCommand) domain.CreateIncidentDom {
	return domain.CreateIncidentDom{
		Type:        toDomainOption(input.Type, func(value int16) domain.IncidentType { return domain.IncidentType(value) }),
		Priority:    toDomainOption(input.Priority, func(value int8) domain.IncidentPriority { return domain.IncidentPriority(value) }),
		Description: toDomainOption(input.Description, func(value string) string { return value }),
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

func fromDomainIncident(incident *domain.Incident) *Incident {
	return &Incident{
		ID:          uuid.UUID(incident.ID),
		Type:        fromDomainOption(incident.Type, func(value domain.IncidentType) int16 { return int16(value) }),
		Status:      fromDomainOption(incident.Status, func(value domain.IncidentStatus) int8 { return int8(value) }),
		Priority:    fromDomainOption(incident.Priority, func(value domain.IncidentPriority) int8 { return int8(value) }),
		Description: fromDomainOption(incident.Description, func(value string) string { return value }),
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
