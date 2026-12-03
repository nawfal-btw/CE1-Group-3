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
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
)

var ErrInvalidIncident = domain.ErrInvalidIncident
var ErrIncidentNotFound = domain.ErrIncidentNotFound
var ErrUnauthorized = errors.New("unauthorized")

type Identity struct {
	SubjectID uuid.UUID
	Roles     []string
}

type Option[T any] struct {
	Value *T
	Set   bool
}

// CreateIncidentCommand is what a client may send when creating an incident.
// Status is not included: a new incident starts without one.
type CreateIncidentCommand struct {
	Type        Option[int16]
	Priority    Option[int8]
	Location    Location
	Description Option[string]
}

// PatchIncidentCommand changes an existing incident. ID comes from the URL, not from the body.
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

type IncidentService struct {
	incidentRepository *repository.IncidentRepository
	logger             *slog.Logger
	tracer             trace.Tracer
	latency            metric.Float64Histogram
	changes            metric.Int64Counter
}

// NewIncidentService creates the service and its metric instruments.
// If meter is nil, metrics are recorded nowhere (useful until metrics export is set up).
func NewIncidentService(incidentRepository *repository.IncidentRepository, logger *slog.Logger, tracer trace.Tracer, meter metric.Meter) (*IncidentService, error) {
	if meter == nil {
		meter = noop.NewMeterProvider().Meter("incident-api")
	}
	latency, err := meter.Float64Histogram("incident_use_case_duration_seconds", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	changes, err := meter.Int64Counter("incident_change_total")
	if err != nil {
		return nil, err
	}
	return &IncidentService{
		incidentRepository: incidentRepository,
		logger:             logger.With("layer", "application"),
		tracer:             tracer,
		latency:            latency,
		changes:            changes,
	}, nil
}

func (s IncidentService) PostIncident(ctx context.Context, identity Identity, input CreateIncidentCommand) (result *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.PostIncident")
	defer func(start time.Time) {
		endSpan(span, err)
		s.recordLatency(ctx, "post_incident", start)
		s.recordChange(ctx, "post_incident", outcomeFromError(err))
	}(time.Now())

	logger := observability.AddPersistentAttributes(ctx, s.logger, "application")
	domainCtx, domainSpan := s.tracer.Start(ctx, "domain.PostIncident")
	incident, domainErr := domain.PostIncident(createCommandToPatch(input))
	endSpan(domainSpan, domainErr)
	if domainErr != nil {
		observability.AddPersistentAttributes(domainCtx, s.logger, "domain").WarnContext(domainCtx, "incident validation failed", "error", domainErr)
		return nil, domainErr
	}
	if err = s.incidentRepository.PostIncident(ctx, incident); err != nil {
		logger.ErrorContext(ctx, "incident storage failed", "incident_id", incident.ID, "error", err)
		return nil, err
	}
	logger.InfoContext(ctx, "incident posted", "incident_id", incident.ID)
	return fromDomainIncident(incident), nil
}

func (s IncidentService) PatchIncident(ctx context.Context, identity Identity, input PatchIncidentCommand) (result *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.PatchIncident")
	defer func(start time.Time) {
		endSpan(span, err)
		s.recordLatency(ctx, "patch_incident", start)
		s.recordChange(ctx, "patch_incident", outcomeFromError(err))
	}(time.Now())

	id := input.ID
	logger := observability.AddPersistentAttributes(ctx, s.logger, "application")
	incident, found, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(id))
	if err != nil {
		logger.WarnContext(ctx, "incident not available for patch", "incident_id", id, "error", err)
		return nil, err
	}
	if !found {
		logger.WarnContext(ctx, "incident not available for patch", "incident_id", id)
		return nil, ErrIncidentNotFound
	}
	domainCtx, domainSpan := s.tracer.Start(ctx, "domain.PatchIncident")
	incident, domainErr := domain.PatchIncident(patchCommandToPatch(input), incident)
	endSpan(domainSpan, domainErr)
	if domainErr != nil {
		observability.AddPersistentAttributes(domainCtx, s.logger, "domain").WarnContext(domainCtx, "incident validation failed", "incident_id", id, "error", domainErr)
		return nil, domainErr
	}
	if found, err = s.incidentRepository.PatchIncident(ctx, incident); err != nil {
		logger.ErrorContext(ctx, "incident update failed", "incident_id", id, "error", err)
		return nil, err
	}
	if !found {
		logger.WarnContext(ctx, "incident update did not find incident", "incident_id", id)
		return nil, ErrIncidentNotFound
	}
	logger.InfoContext(ctx, "incident patched", "incident_id", id)
	return fromDomainIncident(incident), nil
}

func (s IncidentService) GetIncident(ctx context.Context, identity Identity, id uuid.UUID) (result *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetIncident")
	defer func(start time.Time) {
		endSpan(span, err)
		s.recordLatency(ctx, "get_incident", start)
	}(time.Now())

	logger := observability.AddPersistentAttributes(ctx, s.logger, "application")
	incident, found, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(id))
	if err != nil {
		logger.WarnContext(ctx, "incident lookup failed", "incident_id", id, "error", err)
		return nil, err
	}
	if !found {
		logger.WarnContext(ctx, "incident not found", "incident_id", id)
		return nil, ErrIncidentNotFound
	}
	domainCtx, domainSpan := s.tracer.Start(ctx, "domain.GetIncident")
	incident, domainErr := domain.GetIncident(incident)
	endSpan(domainSpan, domainErr)
	if domainErr != nil {
		observability.AddPersistentAttributes(domainCtx, s.logger, "domain").ErrorContext(domainCtx, "stored incident failed validation", "incident_id", id, "error", domainErr)
		return nil, domainErr
	}
	return fromDomainIncident(incident), nil
}

func (s IncidentService) recordLatency(ctx context.Context, operation string, start time.Time) {
	s.latency.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attribute.String("operation", operation)))
}

func (s IncidentService) recordChange(ctx context.Context, operation, outcome string) {
	s.changes.Add(ctx, 1, metric.WithAttributes(attribute.String("operation", operation), attribute.String("outcome", outcome)))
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

func endSpan(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}

func createCommandToPatch(input CreateIncidentCommand) domain.IncidentPatch {
	return domain.IncidentPatch{
		Type:        toDomainOption(input.Type, func(value int16) domain.IncidentType { return domain.IncidentType(value) }),
		Priority:    toDomainOption(input.Priority, func(value int8) domain.IncidentPriority { return domain.IncidentPriority(value) }),
		Description: toDomainOption(input.Description, func(value string) string { return value }),
		Location:    toDomainLocation(input.Location),
	}
}

func patchCommandToPatch(input PatchIncidentCommand) domain.IncidentPatch {
	return domain.IncidentPatch{
		Type:        toDomainOption(input.Type, func(value int16) domain.IncidentType { return domain.IncidentType(value) }),
		Status:      toDomainOption(input.Status, func(value int8) domain.IncidentStatus { return domain.IncidentStatus(value) }),
		Priority:    toDomainOption(input.Priority, func(value int8) domain.IncidentPriority { return domain.IncidentPriority(value) }),
		Description: toDomainOption(input.Description, func(value string) string { return value }),
		Location:    toDomainLocation(input.Location),
	}
}

func toDomainLocation(location Location) domain.Location {
	return domain.Location{
		Latitude:            toDomainOption(location.Latitude, func(value float64) float64 { return value }),
		Longitude:           toDomainOption(location.Longitude, func(value float64) float64 { return value }),
		Address:             toDomainOption(location.Address, func(value string) string { return value }),
		LocationDescription: toDomainOption(location.LocationDescription, func(value string) string { return value }),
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
