package repository

import (
	"context"
	"errors"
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

// IncidentTypeOption is one node of the incident_types catalogue (levels 1-3).
type IncidentTypeOption struct {
	Code            string  `json:"code"`
	Name            string  `json:"name"`
	Level           int     `json:"level"`
	ParentCode      *string `json:"parentCode"`
	DefaultPriority *string `json:"defaultPriority"` // only level 3
	EidoCommonCode  *string `json:"eidoCommonCode"`  // only level 3
}

type IncidentOptions struct {
	Types      []IncidentTypeOption `json:"types"`
	Priorities []string             `json:"priorities"` // incident_priority order: low -> critical
}

// LeafType returns the active level-3 type with this code: the only types an incident can have.
func (o IncidentOptions) LeafType(code string) (IncidentTypeOption, bool) {
	for _, t := range o.Types {
		if t.Code == code && t.Level == 3 {
			return t, true
		}
	}
	return IncidentTypeOption{}, false
}

type ListIncidentsFilter struct {
	OwnerUserID      *uuid.UUID
	AcceptedByUserID *uuid.UUID
	CreatedByUserID  *uuid.UUID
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

func (s *Repo) CreateIncident(ctx context.Context, createIncidentDom *CreateIncident, options IncidentOptions) (_ *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.post_incident")
	defer span.End()

	if createIncidentDom.OwnerUserID == uuid.Nil || createIncidentDom.OwnerAgencyID == uuid.Nil || createIncidentDom.CreatedByUserID == uuid.Nil || createIncidentDom.Type == "" || createIncidentDom.Priority == "" {
		return nil, ErrInvalid
	}
	incidentDom := &Incident{ID: uuid.New(), OwnerUserID: createIncidentDom.OwnerUserID, OwnerAgencyID: createIncidentDom.OwnerAgencyID, CreatedByUserID: createIncidentDom.CreatedByUserID, Status: "open", Type: createIncidentDom.Type, Priority: createIncidentDom.Priority, Description: createIncidentDom.Description, Location: createIncidentDom.Location, Version: 1}

	row := incidentToRow(incidentDom)
	err = s.WithinTransaction(ctx, func(ctx context.Context) error {
		db := dbFromContext(ctx, s.orm).WithContext(ctx)
		if err := db.Create(&row).Error; err != nil {
			return err
		}
		return recordAudit(ctx, db, auditEntry{EntityType: "incident", EntityID: row.ID, IncidentID: &row.ID, Action: "created", Changes: map[string]any{
			"status": change(nil, row.Status), "incident_type": change(nil, row.IncidentType), "priority": change(nil, row.Priority), "owner_user_id": change(nil, row.OwnerUserID)}})
	})
	if err != nil {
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
		before := map[string]any{"incident_type": row.IncidentType, "priority": row.Priority, "description": row.Description, "latitude": row.Latitude,
			"longitude": row.Longitude, "address": row.Address, "location_description": row.LocationDescription}
		changes := map[string]any{}
		for column, value := range updates {
			if old, tracked := before[column]; tracked {
				changes[column] = change(old, value)
			}
		}
		if err := recordAudit(ctx, tx, auditEntry{EntityType: "incident", EntityID: row.ID, IncidentID: &row.ID, Action: "edited", Changes: changes}); err != nil {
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

func (s *Repo) GetIncident(ctx context.Context, id uuid.UUID) (incident *Incident, err error) {
	ctx, span := s.tracer.Start(ctx, "repository.get_incident")
	defer span.End()

	var row incidentRow
	err = dbFromContext(ctx, s.orm).WithContext(ctx).Table("incidents AS i").Select("i.*").Where("i.id = ?", uuid.UUID(id)).Take(&row).Error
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
	var before []string
	if err := db.Table("incidents").Where("id = ?", incident.ID).Pluck("status", &before).Error; err != nil {
		return err
	}
	if err := db.Model(&incidentRow{}).Where("id = ?", incident.ID).Select("status", "updated_at_utc", "resolved_at_utc", "cancelled_at_utc", "closed_at_utc", "version").Updates(incidentToRow(incident)).Error; err != nil {
		return err
	}
	if len(before) == 1 && before[0] != incident.Status {
		if err := recordAudit(ctx, db, auditEntry{EntityType: "incident", EntityID: incident.ID, IncidentID: &incident.ID, Action: incident.Status, Changes: map[string]any{"status": change(before[0], incident.Status)}}); err != nil {
			return err
		}
	}
	if releaseAssignments {
		return releaseActiveAssignments(ctx, db, incident.ID, actorUserID)
	}
	return nil
}

// releaseActiveAssignments will cancel requested and accepted assignments once their vertical
// slice owns those records. It remains in this transaction so lifecycle release is atomic.
func releaseActiveAssignments(ctx context.Context, tx *gorm.DB, incidentID uuid.UUID, actorUserID uuid.UUID) error {
	now := time.Now().UTC()
	var active []assignmentRow
	if err := tx.Table("assignments").Select("id, resource_id, status").Where("incident_id = ? AND status IN ?", uuid.UUID(incidentID), []string{"requested", "accepted"}).Find(&active).Error; err != nil {
		return err
	}
	resourceIDs := make([]uuid.UUID, len(active))
	for i, assignment := range active {
		resourceIDs[i] = assignment.ResourceID
		if err := recordAudit(ctx, tx, auditEntry{EntityType: "assignment", EntityID: assignment.ID, IncidentID: &incidentID, Action: "freed", Changes: map[string]any{"status": change(assignment.Status, "freed")}}); err != nil {
			return err
		}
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

	db := s.orm.WithContext(ctx)
	if err = db.Raw("SELECT code, name, level, parent_code, default_priority::text AS default_priority, eido_common_code FROM incident_types WHERE is_active ORDER BY level, sort_order").Scan(&options.Types).Error; err == nil {
		err = db.Raw("SELECT unnest(enum_range(NULL::incident_priority))::text").Scan(&options.Priorities).Error
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "incident options lookup failed", "error", err)
		return IncidentOptions{}, err
	}
	return options, nil
}

func (s *Repo) ListIncidents(ctx context.Context, filter ListIncidentsFilter) ([]*Incident, error) {
	ctx, span := s.tracer.Start(ctx, "repository.list_incidents")
	defer span.End()

	query := dbFromContext(ctx, s.orm).WithContext(ctx).Table("incidents AS i")
	if filter.OwnerUserID != nil {
		query = query.Where("i.owner_user_id = ?", *filter.OwnerUserID)
	}
	if filter.CreatedByUserID != nil {
		query = query.Where("i.created_by_user_id = ?", *filter.CreatedByUserID)
	}
	if filter.AcceptedByUserID != nil {
		query = query.Where(`EXISTS (
			SELECT 1 FROM assignments a
			WHERE a.incident_id = i.id AND a.accepted_by_user_id = ?
		)`, *filter.AcceptedByUserID)
	}
	var rows []incidentRow
	if err := query.Order("i.created_at_utc DESC, i.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	incidents := make([]*Incident, len(rows))
	for i, row := range rows {
		incidents[i] = rowToIncident(row)
	}
	return incidents, nil
}

// IncidentVisibleTo reports whether the user takes part in the incident, with the same rules
// as the incident lists: its owner (/owned), its creator (/created), or a responder who accepted
// one of its assignments or mans a resource requested for it (/assigned and the request queue).
func (s *Repo) IncidentVisibleTo(ctx context.Context, incidentID, userID uuid.UUID) (bool, error) {
	var count int64
	err := dbFromContext(ctx, s.orm).WithContext(ctx).Table("incidents AS i").Where("i.id = ?", incidentID).
		Where(`i.owner_user_id = ? OR i.created_by_user_id = ? OR EXISTS (
			SELECT 1 FROM assignments a JOIN resources r ON r.id = a.resource_id
			WHERE a.incident_id = i.id AND (a.accepted_by_user_id = ? OR r.manned_by_user_id = ?)
		)`, userID, userID, userID, userID).Count(&count).Error
	return count > 0, err
}

func (incidentRow) TableName() string {
	return "incidents"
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
