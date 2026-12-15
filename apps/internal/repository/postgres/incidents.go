package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Location struct {
	Latitude            *float64 `json:"latitude"`
	Longitude           *float64 `json:"longitude"`
	Address             *string  `json:"address"`
	LocationDescription *string  `json:"locationDescription"`
}

type PatchLocation struct {
	Latitude, Longitude          Patch[float64]
	Address, LocationDescription Patch[string]
}

type Incident struct {
	ID              uuid.UUID  `json:"id"`
	OwnerUserID     uuid.UUID  `json:"ownerUserId"`
	OwnerAgencyID   uuid.UUID  `json:"ownerAgencyId"`
	CreatedByUserID uuid.UUID  `json:"createdByUserId"`
	Status          string     `json:"status"`
	Type            string     `json:"type"`
	Priority        string     `json:"priority"`
	Description     *string    `json:"description"`
	Location        Location   `json:"location"`
	CreatedAtUTC    time.Time  `json:"createdAtUtc"`
	UpdatedAtUTC    time.Time  `json:"updatedAtUtc"`
	ResolvedAtUTC   *time.Time `json:"resolvedAtUtc"`
	CancelledAtUTC  *time.Time `json:"cancelledAtUtc"`
	ClosedAtUTC     *time.Time `json:"closedAtUtc"`
	Version         int64      `json:"version"`
}

type CreateIncident struct {
	OwnerUserID, OwnerAgencyID, CreatedByUserID uuid.UUID
	Type, Priority                              string
	Location                                    Location
	Description                                 *string
}

type PatchIncident struct {
	ID             uuid.UUID
	Type, Priority Patch[string]
	Location       PatchLocation
	Description    Patch[string]
}

type IncidentOptions struct{ Types, Priorities []string }

type IncidentVisibilityScope struct {
	AgencyID, UserID   uuid.UUID
	IncludeInvolvement bool
}

type ListIncidentsFilter struct {
	Scope             IncidentVisibilityScope
	Statuses          []string
	OwnerAgencyID     *uuid.UUID
	Priorities, Types []string
}

type incidentRow struct {
	ID                  uuid.UUID  `gorm:"column:id;type:uuid;primaryKey"`
	OwnerUserID         uuid.UUID  `gorm:"column:owner_user_id;type:uuid"`
	OwnerAgencyID       uuid.UUID  `gorm:"column:owner_agency_id;type:uuid"`
	CreatedByUserID     uuid.UUID  `gorm:"column:created_by_user_id;type:uuid"`
	Status              string     `gorm:"column:status"`
	IncidentType        string     `gorm:"column:incident_type"`
	Priority            string     `gorm:"column:priority"`
	Description         *string    `gorm:"column:description"`
	Latitude            *float64   `gorm:"column:latitude"`
	Longitude           *float64   `gorm:"column:longitude"`
	Address             *string    `gorm:"column:address"`
	LocationDescription *string    `gorm:"column:location_description"`
	CreatedAtUTC        time.Time  `gorm:"column:created_at_utc;default:CURRENT_TIMESTAMP"`
	UpdatedAtUTC        time.Time  `gorm:"column:updated_at_utc;default:CURRENT_TIMESTAMP"`
	ResolvedAtUTC       *time.Time `gorm:"column:resolved_at_utc"`
	CancelledAtUTC      *time.Time `gorm:"column:cancelled_at_utc"`
	ClosedAtUTC         *time.Time `gorm:"column:closed_at_utc"`
	Version             int64      `gorm:"column:version"`
}

type incidentOptionRow struct {
	IncidentType *string `gorm:"column:incident_type"`
	Priority     *string `gorm:"column:priority"`
}

func (s *Repo) CreateIncident(ctx context.Context, createIncidentDom *CreateIncident, options IncidentOptions) (_ *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.post_incident")
	defer span.End()

	if createIncidentDom.OwnerUserID == uuid.Nil || createIncidentDom.OwnerAgencyID == uuid.Nil || createIncidentDom.CreatedByUserID == uuid.Nil || createIncidentDom.Type == "" || createIncidentDom.Priority == "" {
		return nil, ErrInvalid
	}
	incidentDom := &Incident{ID: uuid.New(), OwnerUserID: createIncidentDom.OwnerUserID, OwnerAgencyID: createIncidentDom.OwnerAgencyID, CreatedByUserID: createIncidentDom.CreatedByUserID, Status: "open", Type: createIncidentDom.Type, Priority: createIncidentDom.Priority, Description: createIncidentDom.Description, Location: createIncidentDom.Location, Version: 1}

	row := incidentToRow(incidentDom)
	if err = s.orm.WithContext(ctx).Create(&row).Error; err != nil {
		s.logger.ErrorContext(ctx, "incident insert failed", "error", err)
	}
	incidentDom = rowToIncident(row)
	return incidentDom, err
}

func (s *Repo) PatchIncident(ctx context.Context, patch *PatchIncident, options IncidentOptions) (*Incident, error) {
	var result *Incident
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row incidentRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", patch.ID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		updates := map[string]any{"updated_at_utc": time.Now().UTC(), "version": row.Version + 1}
		if patch.Type.Set {
			updates["incident_type"] = patchColumnValue(patch.Type)
		}
		if patch.Priority.Set {
			updates["priority"] = patchColumnValue(patch.Priority)
		}
		if patch.Description.Set {
			updates["description"] = patchColumnValue(patch.Description)
		}
		if patch.Location.Latitude.Set {
			updates["latitude"] = patchColumnValue(patch.Location.Latitude)
		}
		if patch.Location.Longitude.Set {
			updates["longitude"] = patchColumnValue(patch.Location.Longitude)
		}
		if patch.Location.Address.Set {
			updates["address"] = patchColumnValue(patch.Location.Address)
		}
		if patch.Location.LocationDescription.Set {
			updates["location_description"] = patchColumnValue(patch.Location.LocationDescription)
		}
		if err := tx.Model(&incidentRow{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
			return err
		}
		result = rowToIncident(row)
		result.UpdatedAtUTC = updates["updated_at_utc"].(time.Time)
		result.Version++
		if patch.Type.Set && patch.Type.Value != nil {
			result.Type = *patch.Type.Value
		}
		if patch.Priority.Set && patch.Priority.Value != nil {
			result.Priority = *patch.Priority.Value
		}
		if patch.Description.Set {
			result.Description = patch.Description.Value
		}
		return nil
	})
	return result, err
}

func (s *Repo) GetIncident(ctx context.Context, id uuid.UUID, scope IncidentVisibilityScope) (incident *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_incident")
	defer span.End()

	query, visible := s.incidentVisibilityQuery(ctx, scope)
	if !visible {
		return nil, ErrNotFound
	}
	var row incidentRow
	err = query.Select("i.*").Where("i.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Return the domain's error, not GORM's: the layers above must not depend on GORM,
		// and the transport layer maps ErrNotFound to HTTP 404.
		s.logger.WarnContext(ctx, "incident not found", "incident_id", id)
		return nil, ErrNotFound
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "incident lookup failed", "incident_id", id, "error", err)
		return nil, err
	}
	return rowToIncident(row), nil
}

func (s *Repo) LockIncident(ctx context.Context, id uuid.UUID) (*Incident, error) {
	var row incidentRow
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToIncident(row), nil
}

func (s *Repo) SaveIncidentTransition(ctx context.Context, incident *Incident, actorUserID uuid.UUID, releaseAssignments bool) error {
	db := dbFromContext(ctx, s.orm).WithContext(ctx)
	if err := db.Model(&incidentRow{}).Where("id = ?", incident.ID).Select("status", "updated_at_utc", "resolved_at_utc", "cancelled_at_utc", "closed_at_utc", "version").Updates(incidentToRow(incident)).Error; err != nil {
		return err
	}
	if releaseAssignments {
		return releaseActiveAssignments(db, incident.ID, actorUserID)
	}
	return nil
}

// releaseActiveAssignments will cancel requested and accepted assignments once their vertical
// slice owns those records. It remains in this transaction so lifecycle release is atomic.
func releaseActiveAssignments(tx *gorm.DB, incidentID uuid.UUID, actorUserID uuid.UUID) error {
	now := time.Now().UTC()
	var resourceIDs []uuid.UUID
	if err := tx.Table("assignments").Where("incident_id = ? AND status IN ?", uuid.UUID(incidentID), []string{"requested", "accepted"}).Pluck("resource_id", &resourceIDs).Error; err != nil {
		return err
	}
	// Match responder mutations: incident first, then ordered resources, assignments.
	var resources []resourceRow
	if len(resourceIDs) > 0 {
		if err := tx.Where("id IN ?", resourceIDs).Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&resources).Error; err != nil {
			return err
		}
	}
	var assignments []assignmentRow
	if err := tx.Where("incident_id = ? AND status IN ?", incidentID, []string{"requested", "accepted"}).Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&assignments).Error; err != nil {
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

func (s *Repo) GetIncidentOptions(ctx context.Context) (options IncidentOptions, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_incident_options")
	defer span.End()

	var rows []incidentOptionRow
	if err = s.orm.WithContext(ctx).
		Order("incident_type ASC NULLS LAST").
		Order("priority ASC NULLS LAST").
		Find(&rows).Error; err != nil {
		s.logger.ErrorContext(ctx, "incident options lookup failed", "error", err)
		return IncidentOptions{}, err
	}
	for _, row := range rows {
		if row.IncidentType != nil {
			options.Types = append(options.Types, string(*row.IncidentType))
		}
		if row.Priority != nil {
			options.Priorities = append(options.Priorities, string(*row.Priority))
		}
	}
	return options, nil
}

func (s *Repo) ListIncidents(ctx context.Context, filter ListIncidentsFilter) (incidents []*Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.list_incidents")
	defer span.End()

	query, visible := s.incidentVisibilityQuery(ctx, filter.Scope)
	if !visible {
		return []*Incident{}, nil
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
	var rows []incidentRow
	if err = query.Order("i.created_at_utc DESC, i.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	incidents = make([]*Incident, len(rows))
	for i, row := range rows {
		incidents[i] = rowToIncident(row)
	}
	return incidents, nil
}

func (s *Repo) incidentVisibilityQuery(ctx context.Context, scope IncidentVisibilityScope) (*gorm.DB, bool) {
	query := dbFromContext(ctx, s.orm).WithContext(ctx).Table("incidents AS i")
	var visibility []string
	var visibilityArgs []any
	if scope.AgencyID != uuid.Nil {
		visibility = append(visibility, "i.owner_agency_id = ?")
		visibilityArgs = append(visibilityArgs, scope.AgencyID)
	}
	if scope.IncludeInvolvement {
		visibility = append(visibility, `EXISTS (
			SELECT 1 FROM assignments a
			WHERE a.incident_id = i.id AND a.status = 'accepted' AND a.accepted_by_user_id = ?
		)`)
		visibilityArgs = append(visibilityArgs, scope.UserID)
	}
	if len(visibility) == 0 {
		return query, false
	}
	query = query.Where("("+strings.Join(visibility, ") OR (")+")", visibilityArgs...)
	return query, true
}

// incidentRow is deliberately separate from Incident so GORM remains a
// repository concern. A nil column value maps to an uninitialized domain field.

func (incidentRow) TableName() string {
	return "incidents"
}

func (incidentOptionRow) TableName() string {
	return "incident_options"
}

func incidentToRow(incident *Incident) incidentRow {
	return incidentRow{
		ID:                  uuid.UUID(incident.ID),
		OwnerUserID:         incident.OwnerUserID,
		OwnerAgencyID:       incident.OwnerAgencyID,
		CreatedByUserID:     incident.CreatedByUserID,
		Status:              string(incident.Status),
		IncidentType:        string(incident.Type),
		Priority:            string(incident.Priority),
		Description:         incident.Description,
		Latitude:            incident.Location.Latitude,
		Longitude:           incident.Location.Longitude,
		Address:             incident.Location.Address,
		LocationDescription: incident.Location.LocationDescription,
		CreatedAtUTC:        incident.CreatedAtUTC,
		UpdatedAtUTC:        incident.UpdatedAtUTC,
		ResolvedAtUTC:       incident.ResolvedAtUTC,
		CancelledAtUTC:      incident.CancelledAtUTC,
		ClosedAtUTC:         incident.ClosedAtUTC,
		Version:             incident.Version,
	}
}

func rowToIncident(row incidentRow) *Incident {
	return &Incident{
		ID:              uuid.UUID(row.ID),
		OwnerUserID:     row.OwnerUserID,
		OwnerAgencyID:   row.OwnerAgencyID,
		CreatedByUserID: row.CreatedByUserID,
		Status:          row.Status,
		Type:            string(row.IncidentType),
		Priority:        string(row.Priority),
		Description:     row.Description,
		Location: Location{
			Latitude:            row.Latitude,
			Longitude:           row.Longitude,
			Address:             row.Address,
			LocationDescription: row.LocationDescription,
		},
		CreatedAtUTC:   row.CreatedAtUTC,
		UpdatedAtUTC:   row.UpdatedAtUTC,
		ResolvedAtUTC:  row.ResolvedAtUTC,
		CancelledAtUTC: row.CancelledAtUTC,
		ClosedAtUTC:    row.ClosedAtUTC,
		Version:        row.Version,
	}
}

func patchColumnValue[T any](patch Patch[T]) any {
	if patch.Value == nil {
		return nil
	}
	return *patch.Value
}
