package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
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
	Description Option[string]
	Location    Location
}
type PatchIncidentCommand struct {
	ID          uuid.UUID
	Type        Option[int16]
	Priority    Option[int8]
	Location    Location
	Description Option[string]
}

type IncidentResponse struct {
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
	incidentRepository IncidentRepository
	logger             *slog.Logger
	tracer             trace.Tracer
	metric             metric.Meter
}
type IncidentRepository interface {
	GetIncident(context.Context, domain.IncidentID) (*domain.Incident, error)
	CreateIncident(context.Context, *domain.CreateIncidentDom) (*domain.Incident, error)
	PatchIncident(context.Context, *domain.PatchIncidentDom) (*domain.Incident, error)
}

func NewIncidentService(incidentRepository IncidentRepository, logger *slog.Logger, tracer trace.Tracer, meter metric.Meter) *IncidentService {
	return &IncidentService{
		incidentRepository: incidentRepository,
		logger:             logger.With("layer", "application"),
		tracer:             tracer,
		metric:             meter}
}

func (s IncidentService) CreateIncident(ctx context.Context, identity Identity, createIncidentCmd CreateIncidentCommand) (_ *IncidentResponse, err error) {
	ctx, span := s.tracer.Start(ctx, "application.CreateIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	if err = authorize(identity, ActionCreateIncident); err != nil {
		s.logger.WarnContext(ctx, "incident creation denied", "error", err)
		return nil, err
	}

	createIncidentDom := toCreateIncidentDom(createIncidentCmd)

	incidentDom, err := s.incidentRepository.CreateIncident(ctx, &createIncidentDom)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident storage failed", "error", err)
		return nil, err
	}
	incidentResponse := fromDomainIncident(incidentDom)
	return incidentResponse, nil

}

func (s IncidentService) PatchIncident(ctx context.Context, identity Identity, patchIncidentCmd PatchIncidentCommand) (_ *IncidentResponse, err error) {
	ctx, span := s.tracer.Start(ctx, "application.PatchIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	if err = authorize(identity, patchAction(patchIncidentCmd)); err != nil {
		s.logger.WarnContext(ctx, "incident patch denied", "incident_id", patchIncidentCmd.ID, "error", err)
		return nil, err
	}

	patchIncidentDom := toPatchIncidentDom(patchIncidentCmd)
	incidentDom, err := s.incidentRepository.PatchIncident(ctx, &patchIncidentDom)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident not found", "incident_id", patchIncidentCmd.ID, "error", err)
		return nil, err
	}
	return fromDomainIncident(incidentDom), nil
}

func (s IncidentService) GetIncident(ctx context.Context, identity Identity, id uuid.UUID) (result *IncidentResponse, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	incident, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(id))
	if err != nil {
		s.logger.WarnContext(ctx, "incident not found", "incident_id", id, "error", err)
	}
	return fromDomainIncident(incident), nil
}

func (s IncidentService) ListIncidents(ctx context.Context, identity Identity) (_ []IncidentResponse, err error) {
	ctx, span := s.tracer.Start(ctx, "application.ListIncidents")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	incidents, err := s.incidentRepository.ListIncidents()
	if err != nil {
		s.logger.WarnContext(ctx, "incident error", "user_id", identity.SubjectID, "error", err)
	}
	incidentResponse := make([]IncidentResponse, len(incidents))
	for i, n := range incidents {
		incidentResponse[i] = *fromDomainIncident(n)
	}
	return incidentResponse, err
}

// patchAction says which permission a patch needs: changing only the description is allowed to
// more roles (dispatcher and operator) than changing any other field (dispatcher only).
func patchAction(input PatchIncidentCommand) Action {
	location := input.Location
	if input.Type.Set || input.Priority.Set ||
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
		ID:          input.ID, // the repository looks the incident up by this ID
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

func fromDomainIncident(incident *domain.Incident) *IncidentResponse {
	return &IncidentResponse{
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
