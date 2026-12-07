package postgres

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)


type IncidentRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type incidentRow struct {
	ID                  uuid.UUID `gorm:"column:id;type:uuid;primaryKey"`
	Type                *int16    `gorm:"column:type"`
	Status              *int8     `gorm:"column:status"`
	Priority            *int8     `gorm:"column:priority"`
	Latitude            *float64  `gorm:"column:latitude"`
	Longitude           *float64  `gorm:"column:longitude"`
	Address             *string   `gorm:"column:address"`
	LocationDescription *string   `gorm:"column:location_description"`
	Description         *string   `gorm:"column:description"`
}

func NewIncidentRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *IncidentRepository {
	return &IncidentRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer}
}

func (r *IncidentRepository) CreateIncident(ctx context.Context, createIncidentDom *domain.CreateIncidentDom) (_ *domain.Incident, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.PostIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	incidentDom, domainErr := domain.CreateIncident(createIncidentDom)
	if domainErr != nil {
		r.logger.With("layer", "domain").WarnContext(ctx, "incident validation failed", "error", domainErr)
		return nil, domainErr
	}

	row := incidentToRow(incidentDom)
	if err = r.orm.WithContext(ctx).Create(&row).Error; err != nil {
		r.logger.ErrorContext(ctx, "incident insert failed", "error", err)
	}
	incidentDom = rowToIncident(row)
	return incidentDom, err
}

func (r *IncidentRepository) PatchIncident(ctx context.Context, patchIncidentDom *domain.PatchIncidentDom) (_ *domain.Incident, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.PatchIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	// using generic domain trace wrapper: bit verbose but should standardize domain tracing
	var patchedIncidentDom *domain.Incident
	err = r.orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var currentRow incidentRow
		// FOR UPDATE locks the row until the transaction ends: a second PATCH of the same
		// incident waits here, so the two changes cannot overwrite each other.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&currentRow, "id = ?", patchIncidentDom.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrIncidentNotFound
			}
			return err
		}

		currentIncidentDom := rowToIncident(currentRow)
		if domainErr := domain.ValidateIncident(currentIncidentDom); domainErr != nil {
			r.logger.With("layer", "domain").ErrorContext(ctx, "existing incident invalid", "incident_id", patchIncidentDom.ID, "error", domainErr)
		}
		var domainErr error
		patchedIncidentDom, domainErr = domain.PatchIncident(patchIncidentDom, currentIncidentDom)

		if domainErr != nil {
			r.logger.With("layer", "domain").ErrorContext(ctx, "incident not valid", "incident_id", patchIncidentDom.ID, "error", domainErr)
			return domainErr
		}
		updatedRow := incidentToRow(patchedIncidentDom)
		update := tx.Model(&incidentRow{}).Where("id = ?", currentRow.ID).Select("*").Updates(updatedRow)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return domain.ErrIncidentNotFound
		}
		return nil
	})
	return patchedIncidentDom, err
}

func (r *IncidentRepository) GetIncident(ctx context.Context, id domain.IncidentID) (incident *domain.Incident, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	var row incidentRow
	err = r.orm.WithContext(ctx).First(&row, "id = ?", uuid.UUID(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Return the domain's error, not GORM's: the layers above must not depend on GORM,
		// and the transport layer maps ErrNotFound to HTTP 404.
		r.logger.WarnContext(ctx, "incident not found", "incident_id", id)
		return nil, domain.ErrIncidentNotFound
	}
	if err != nil {
		r.logger.ErrorContext(ctx, "incident lookup failed", "incident_id", id, "error", err)
		return nil, err
	}
	incidentDom := rowToIncident(row)
	if err = domain.ValidateIncident(incidentDom); err != nil {
		r.logger.ErrorContext(ctx, "invalid incident", "incident_id", id, "error", err)
	}
	return incidentDom, err
}
func (r *IncidentRepository) ListIncidents(ctx context.Context, user ) (incident *domain.Incident, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	var row incidentRow
	err = r.orm.WithContext(ctx).First(&row, "id = ?", uuid.UUID(id)).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Return the domain's error, not GORM's: the layers above must not depend on GORM,
		// and the transport layer maps ErrNotFound to HTTP 404.
		r.logger.WarnContext(ctx, "incident not found", "incident_id", id)
		return nil, domain.ErrIncidentNotFound
	}
	if err != nil {
		r.logger.ErrorContext(ctx, "incident lookup failed", "incident_id", id, "error", err)
		return nil, err
	}
	incidentDom := rowToIncident(row)
	if err = domain.ValidateIncident(incidentDom); err != nil {
		r.logger.ErrorContext(ctx, "invalid incident", "incident_id", id, "error", err)
	}
	return incidentDom, err
}

// incidentRow is deliberately separate from domain.Incident so GORM remains a
// repository concern. A nil column value maps to an uninitialized domain field.

func (incidentRow) TableName() string {
	return "incidents"
}

func incidentToRow(incident *domain.Incident) incidentRow {
	return incidentRow{
		ID:                  uuid.UUID(incident.ID),
		Type:                domOptToColVal(incident.Type, func(value domain.IncidentType) int16 { return int16(value) }),
		Status:              domOptToColVal(incident.Status, func(value domain.IncidentStatus) int8 { return int8(value) }),
		Priority:            domOptToColVal(incident.Priority, func(value domain.IncidentPriority) int8 { return int8(value) }),
		Latitude:            domOptToColVal(incident.Location.Latitude, func(value float64) float64 { return value }),
		Longitude:           domOptToColVal(incident.Location.Longitude, func(value float64) float64 { return value }),
		Address:             domOptToColVal(incident.Location.Address, func(value string) string { return value }),
		LocationDescription: domOptToColVal(incident.Location.LocationDescription, func(value string) string { return value }),
		Description:         domOptToColVal(incident.Description, func(value string) string { return value }),
	}
}

func rowToIncident(row incidentRow) *domain.Incident {
	return &domain.Incident{
		ID:          domain.IncidentID(row.ID),
		Type:        colValToDomOpt(row.Type, func(value int16) domain.IncidentType { return domain.IncidentType(value) }),
		Status:      colValToDomOpt(row.Status, func(value int8) domain.IncidentStatus { return domain.IncidentStatus(value) }),
		Priority:    colValToDomOpt(row.Priority, func(value int8) domain.IncidentPriority { return domain.IncidentPriority(value) }),
		Description: colValToDomOpt(row.Description, func(value string) string { return value }),
		Location: domain.Location{
			Latitude:            colValToDomOpt(row.Latitude, func(value float64) float64 { return value }),
			Longitude:           colValToDomOpt(row.Longitude, func(value float64) float64 { return value }),
			Address:             colValToDomOpt(row.Address, func(value string) string { return value }),
			LocationDescription: colValToDomOpt(row.LocationDescription, func(value string) string { return value }),
		},
	}
}

// domOptToColVal maps an unset or zero-value domain option to SQL NULL.
func domOptToColVal[Domain, Column any](option domain.Option[Domain], convert func(Domain) Column) *Column {
	if !option.Set || option.Value == nil {
		return nil
	}
	value := convert(*option.Value)
	return &value
}

// colValToDomOpt maps SQL NULL to an unset domain option.
func colValToDomOpt[Column, Domain any](value *Column, convert func(Column) Domain) domain.Option[Domain] {
	if value == nil {
		return domain.Option[Domain]{}
	}
	converted := convert(*value)
	return domain.Option[Domain]{Value: &converted, Set: true}
}
