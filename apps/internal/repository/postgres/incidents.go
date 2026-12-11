package postgres

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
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
	ID                  uuid.UUID      `gorm:"column:id;type:uuid;primaryKey"`
	OwnerUserID         uuid.UUID      `gorm:"column:owner_user_id;type:uuid"`
	OwnerAgencyID       uuid.UUID      `gorm:"column:owner_agency_id;type:uuid"`
	CreatedByUserID     uuid.UUID      `gorm:"column:created_by_user_id;type:uuid"`
	Status              string         `gorm:"column:status"`
	IncidentType        string         `gorm:"column:incident_type"`
	Priority            string         `gorm:"column:priority"`
	Description         *string        `gorm:"column:description"`
	Latitude            *float64       `gorm:"column:latitude"`
	Longitude           *float64       `gorm:"column:longitude"`
	Address             *string        `gorm:"column:address"`
	ProximateLandmarks  pq.StringArray `gorm:"column:proximate_landmarks;type:text[]"`
	LocationDescription *string        `gorm:"column:location_description"`
	CreatedAtUTC        time.Time      `gorm:"column:created_at_utc;default:CURRENT_TIMESTAMP"`
	UpdatedAtUTC        time.Time      `gorm:"column:updated_at_utc;default:CURRENT_TIMESTAMP"`
	ResolvedAtUTC       *time.Time     `gorm:"column:resolved_at_utc"`
	CancelledAtUTC      *time.Time     `gorm:"column:cancelled_at_utc"`
	ClosedAtUTC         *time.Time     `gorm:"column:closed_at_utc"`
	Version             int64          `gorm:"column:version"`
}

type incidentOptionRow struct {
	IncidentType *string `gorm:"column:incident_type"`
	Priority     *string `gorm:"column:priority"`
}

func NewIncidentRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *IncidentRepository {
	return &IncidentRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer}
}

func (r *IncidentRepository) CreateIncident(ctx context.Context, createIncidentDom *domain.CreateIncidentDom, options domain.IncidentOptions) (_ *domain.Incident, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.PostIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	incidentDom, domainErr := domain.CreateIncident(createIncidentDom, options)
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

func (r *IncidentRepository) PatchIncident(ctx context.Context, patchIncidentDom *domain.PatchIncidentDom, options domain.IncidentOptions) (_ *domain.Incident, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.PatchIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	// using generic domain trace wrapper: bit verbose but should standardize domain tracing
	var patchedIncidentDom *domain.Incident
	err = dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
		if domainErr := domain.ValidateIncident(currentIncidentDom, options); domainErr != nil {
			r.logger.With("layer", "domain").ErrorContext(ctx, "existing incident invalid", "incident_id", patchIncidentDom.ID, "error", domainErr)
		}
		var domainErr error
		patchedIncidentDom, domainErr = domain.PatchIncident(patchIncidentDom, currentIncidentDom, options)

		if domainErr != nil {
			r.logger.With("layer", "domain").ErrorContext(ctx, "incident not valid", "incident_id", patchIncidentDom.ID, "error", domainErr)
			return domainErr
		}
		patchedIncidentDom.UpdatedAtUTC = time.Now().UTC()
		patchedIncidentDom.Version++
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

func (r *IncidentRepository) GetIncident(ctx context.Context, id domain.IncidentID, scope domain.IncidentVisibilityScope) (incident *domain.Incident, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	query, visible := r.incidentVisibilityQuery(ctx, scope)
	if !visible {
		return nil, domain.ErrIncidentNotFound
	}
	var row incidentRow
	err = query.Select("i.*").Where("i.id = ?", uuid.UUID(id)).Take(&row).Error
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
	return rowToIncident(row), nil
}

func (r *IncidentRepository) TransitionIncident(ctx context.Context, id domain.IncidentID, action domain.IncidentAction, actorUserID uuid.UUID) (_ *domain.Incident, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.TransitionIncident")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	var transitioned *domain.Incident
	err = dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var currentRow incidentRow
		if txErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&currentRow, "id = ?", uuid.UUID(id)).Error; txErr != nil {
			if errors.Is(txErr, gorm.ErrRecordNotFound) {
				return domain.ErrIncidentNotFound
			}
			return txErr
		}
		var transitionErr error
		transitioned, transitionErr = domain.TransitionIncident(rowToIncident(currentRow), action, time.Now().UTC())
		if transitionErr != nil {
			return transitionErr
		}
		if txErr := tx.Model(&incidentRow{}).Where("id = ?", currentRow.ID).Select("status", "updated_at_utc", "resolved_at_utc", "cancelled_at_utc", "closed_at_utc", "version").Updates(incidentToRow(transitioned)).Error; txErr != nil {
			return txErr
		}
		if action == domain.IncidentActionResolve || action == domain.IncidentActionCancel {
			if txErr := releaseActiveAssignments(tx, id, actorUserID); txErr != nil {
				return txErr
			}
		}
		return nil
	})
	return transitioned, err
}

// releaseActiveAssignments will cancel requested and accepted assignments once their vertical
// slice owns those records. It remains in this transaction so lifecycle release is atomic.
func releaseActiveAssignments(tx *gorm.DB, incidentID domain.IncidentID, actorUserID uuid.UUID) error {
	now := time.Now().UTC()
	var resourceIDs []uuid.UUID
	if err := tx.Table("assignments").Where("incident_id = ? AND status IN ?", uuid.UUID(incidentID), []string{"requested", "accepted"}).Pluck("resource_id", &resourceIDs).Error; err != nil {
		return err
	}
	if err := tx.Table("assignments").Where("incident_id = ? AND status IN ?", uuid.UUID(incidentID), []string{"requested", "accepted"}).Updates(map[string]any{"status": "freed", "freed_by_user_id": actorUserID, "freed_at_utc": now}).Error; err != nil {
		return err
	}
	if len(resourceIDs) == 0 {
		return nil
	}
	return tx.Table("resources").Where("id IN ?", resourceIDs).Update("is_available", true).Error
}

func (r *IncidentRepository) GetIncidentOptions(ctx context.Context) (options domain.IncidentOptions, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetIncidentOptions")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	var rows []incidentOptionRow
	if err = r.orm.WithContext(ctx).
		Order("incident_type ASC NULLS LAST").
		Order("priority ASC NULLS LAST").
		Find(&rows).Error; err != nil {
		r.logger.ErrorContext(ctx, "incident options lookup failed", "error", err)
		return domain.IncidentOptions{}, err
	}
	for _, row := range rows {
		if row.IncidentType != nil {
			options.Types = append(options.Types, domain.IncidentType(*row.IncidentType))
		}
		if row.Priority != nil {
			options.Priorities = append(options.Priorities, domain.IncidentPriority(*row.Priority))
		}
	}
	return options, nil
}

func (r *IncidentRepository) ListIncidents(ctx context.Context, filter domain.ListIncidentsDom) (incidents []*domain.Incident, nextCursor *domain.IncidentCursor, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.ListIncidents")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())

	query, visible := r.incidentVisibilityQuery(ctx, filter.Scope)
	if !visible {
		return []*domain.Incident{}, nil, nil
	}

	if len(filter.Statuses) > 0 {
		query = query.Where("i.status IN ?", filter.Statuses)
	}
	if filter.OwnerAgencyID != nil {
		query = query.Where("i.owner_agency_id = ?", *filter.OwnerAgencyID)
	}
	if len(filter.Priorities) > 0 {
		query = query.Where("i.priority IN ?", filter.Priorities)
	}
	if len(filter.Types) > 0 {
		query = query.Where("i.incident_type IN ?", filter.Types)
	}
	if filter.Cursor != nil {
		query = query.Where("(i.created_at_utc, i.id) < (?, ?)", filter.Cursor.CreatedAtUTC, uuid.UUID(filter.Cursor.ID))
	}

	var rows []incidentRow
	if err = query.Order("i.created_at_utc DESC, i.id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		nextCursor = &domain.IncidentCursor{CreatedAtUTC: last.CreatedAtUTC.UTC(), ID: domain.IncidentID(last.ID)}
	}
	incidents = make([]*domain.Incident, len(rows))
	for i, row := range rows {
		incidents[i] = rowToIncident(row)
	}
	return incidents, nextCursor, nil
}

func (r *IncidentRepository) incidentVisibilityQuery(ctx context.Context, scope domain.IncidentVisibilityScope) (*gorm.DB, bool) {
	query := dbFromContext(ctx, r.orm).WithContext(ctx).Table("incidents AS i")
	var visibility []string
	var visibilityArgs []any
	if scope.IncludeCoalitions {
		visibility = append(visibility, `i.owner_agency_id = ? OR EXISTS (
			SELECT 1 FROM agencies caller
			JOIN agencies owner ON owner.id = i.owner_agency_id
			WHERE caller.id = ? AND caller.coalition_ids && owner.coalition_ids
		)`)
		visibilityArgs = append(visibilityArgs, scope.AgencyID, scope.AgencyID)
	}
	if scope.IncludeInvolvement {
		visibility = append(visibility, `EXISTS (
			SELECT 1 FROM assignments a
			WHERE a.incident_id = i.id AND a.status = 'accepted' AND a.accepted_by_user_id = ?
		) OR EXISTS (
			SELECT 1 FROM assignment_crew_members cm
			JOIN assignments a ON a.id = cm.assignment_id
			WHERE a.incident_id = i.id AND a.status = 'accepted'
			AND cm.user_id = ? AND cm.left_at_utc IS NULL
		)`)
		visibilityArgs = append(visibilityArgs, scope.UserID, scope.UserID)
	}
	if len(visibility) == 0 {
		return query, false
	}
	query = query.Where("("+strings.Join(visibility, ") OR (")+")", visibilityArgs...)
	return query, true
}

// incidentRow is deliberately separate from domain.Incident so GORM remains a
// repository concern. A nil column value maps to an uninitialized domain field.

func (incidentRow) TableName() string {
	return "incidents"
}

func (incidentOptionRow) TableName() string {
	return "incident_options"
}

func incidentToRow(incident *domain.Incident) incidentRow {
	return incidentRow{
		ID:                  uuid.UUID(incident.ID),
		OwnerUserID:         incident.OwnerUserID,
		OwnerAgencyID:       incident.OwnerAgencyID,
		CreatedByUserID:     incident.CreatedByUserID,
		Status:              string(incident.Status),
		IncidentType:        string(incident.Type),
		Priority:            string(incident.Priority),
		Description:         domOptToColVal(incident.Description, func(value string) string { return value }),
		Latitude:            domOptToColVal(incident.Location.Latitude, func(value float64) float64 { return value }),
		Longitude:           domOptToColVal(incident.Location.Longitude, func(value float64) float64 { return value }),
		Address:             domOptToColVal(incident.Location.Address, func(value string) string { return value }),
		ProximateLandmarks:  domOptToStringArray(incident.ProximateLandmarks),
		LocationDescription: domOptToColVal(incident.Location.LocationDescription, func(value string) string { return value }),
		CreatedAtUTC:        incident.CreatedAtUTC,
		UpdatedAtUTC:        incident.UpdatedAtUTC,
		ResolvedAtUTC:       incident.ResolvedAtUTC,
		CancelledAtUTC:      incident.CancelledAtUTC,
		ClosedAtUTC:         incident.ClosedAtUTC,
		Version:             incident.Version,
	}
}

func rowToIncident(row incidentRow) *domain.Incident {
	return &domain.Incident{
		ID:                 domain.IncidentID(row.ID),
		OwnerUserID:        row.OwnerUserID,
		OwnerAgencyID:      row.OwnerAgencyID,
		CreatedByUserID:    row.CreatedByUserID,
		Status:             domain.IncidentStatus(row.Status),
		Type:               domain.IncidentType(row.IncidentType),
		Priority:           domain.IncidentPriority(row.Priority),
		Description:        colValToDomOpt(row.Description, func(value string) string { return value }),
		ProximateLandmarks: stringArrayToDomOpt(row.ProximateLandmarks),
		Location: domain.Location{
			Latitude:            colValToDomOpt(row.Latitude, func(value float64) float64 { return value }),
			Longitude:           colValToDomOpt(row.Longitude, func(value float64) float64 { return value }),
			Address:             colValToDomOpt(row.Address, func(value string) string { return value }),
			LocationDescription: colValToDomOpt(row.LocationDescription, func(value string) string { return value }),
		},
		CreatedAtUTC:   row.CreatedAtUTC,
		UpdatedAtUTC:   row.UpdatedAtUTC,
		ResolvedAtUTC:  row.ResolvedAtUTC,
		CancelledAtUTC: row.CancelledAtUTC,
		ClosedAtUTC:    row.ClosedAtUTC,
		Version:        row.Version,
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

func domOptToStringArray(option domain.Option[[]string]) pq.StringArray {
	if !option.Set || option.Value == nil {
		return nil
	}
	return pq.StringArray(*option.Value)
}

func stringArrayToDomOpt(value pq.StringArray) domain.Option[[]string] {
	if value == nil {
		return domain.Option[[]string]{}
	}
	copied := []string(value)
	return domain.Option[[]string]{Value: &copied, Set: true}
}
