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
	GetIncidentOptions(context.Context) (domain.IncidentOptions, error)
	GetUserAgencyID(context.Context, uuid.UUID) (uuid.UUID, error)
	CreateIncident(context.Context, *domain.CreateIncidentDom, domain.IncidentOptions) (*domain.Incident, error)
	PatchIncident(context.Context, *domain.PatchIncidentDom, domain.IncidentOptions) (*domain.Incident, error)
}

func (s IncidentService) GetIncidentOptions(ctx context.Context, _ support.Identity) (_ *IncidentOptionsResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetIncidentOptions")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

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

func NewIncidentService(incidentRepository IncidentRepository, logger *slog.Logger, tracer trace.Tracer, meter metric.Meter) *IncidentService {
	return &IncidentService{
		incidentRepository: incidentRepository,
		logger:             logger.With("layer", "application"),
		tracer:             tracer,
		metric:             meter}
}

func (s IncidentService) CreateIncident(ctx context.Context, identity support.Identity, createIncidentCmd CreateIncidentCommand) (_ *IncidentResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.CreateIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	if err = support.Authorize(identity, support.ActionCreateIncident); err != nil {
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

	ownerAgencyID, err := s.incidentRepository.GetUserAgencyID(ctx, createIncidentCmd.OwnerUserID)
	if err != nil {
		s.logger.WarnContext(ctx, "incident owner not found", "owner_user_id", createIncidentCmd.OwnerUserID, "error", err)
		return nil, err
	}
	createIncidentDom := toCreateIncidentDom(createIncidentCmd, identity.SubjectID, ownerAgencyID)

	incidentDom, err := s.incidentRepository.CreateIncident(ctx, &createIncidentDom, options)
	if err != nil {
		s.logger.ErrorContext(ctx, "incident storage failed", "error", err)
		return nil, err
	}
	incidentResponse := fromDomainIncident(incidentDom)
	return incidentResponse, nil

}

func (s IncidentService) PatchIncident(ctx context.Context, identity support.Identity, patchIncidentCmd PatchIncidentCommand) (_ *IncidentResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.PatchIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	if err = support.Authorize(identity, patchAction(patchIncidentCmd)); err != nil {
		s.logger.WarnContext(ctx, "incident patch denied", "incident_id", patchIncidentCmd.ID, "error", err)
		return nil, err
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
	return fromDomainIncident(incidentDom), nil
}

func (s IncidentService) GetIncident(ctx context.Context, identity support.Identity, id uuid.UUID) (result *IncidentResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.GetIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	incident, err := s.incidentRepository.GetIncident(ctx, domain.IncidentID(id))
	if err != nil {
		s.logger.WarnContext(ctx, "incident not found", "incident_id", id, "error", err)
	}
	return fromDomainIncident(incident), nil
}

func (s IncidentService) ListIncidents(ctx context.Context, identity support.Identity) (_ []IncidentResult, err error) {
	ctx, span := s.tracer.Start(ctx, "application.ListIncidents")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	incidents, err := s.incidentRepository.ListIncidents()
	if err != nil {
		s.logger.WarnContext(ctx, "incident error", "user_id", identity.SubjectID, "error", err)
	}
	incidentResponse := make([]IncidentResult, len(incidents))
	for i, n := range incidents {
		incidentResponse[i] = *fromDomainIncident(n)
	}
	return incidentResponse, err
}

// patchAction says which permission a patch needs: changing only the description is allowed to
// more roles (dispatcher and operator) than changing any other field (dispatcher only).
func patchAction(input PatchIncidentCommand) support.Action {
	location := input.Location
	if input.Type.Set || input.Priority.Set ||
		location.Latitude.Set || location.Longitude.Set || location.Address.Set || location.LocationDescription.Set {
		return support.ActionEditIncident
	}
	return support.ActionEditIncidentDescription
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
