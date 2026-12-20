// This file keeps the append-only change history (audit_events, FR-4.4). Every repository
// method that changes data calls recordAudit with the same database handle as the change,
// so the change and its history row are committed or rolled back together.
package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"gorm.io/gorm"
)

type AuditEvent struct {
	ID            int64           `json:"id"`
	EntityType    string          `json:"entityType"`
	EntityID      uuid.UUID       `json:"entityId"`
	ActorUserID   *uuid.UUID      `json:"actorUserId"`
	ActorName     *string         `json:"actorName"`
	Action        string          `json:"action"`
	Changes       json.RawMessage `json:"changes"`
	OccurredAtUTC time.Time       `json:"occurredAtUtc"`
}

// auditEntry says what changed. Incident and assignment events set IncidentID;
// resource, operator and agency events set AgencyID. Those two columns are what the
// history endpoints filter on.
type auditEntry struct {
	EntityType string
	EntityID   uuid.UUID
	IncidentID *uuid.UUID
	AgencyID   *uuid.UUID
	Action     string
	Changes    map[string]any
}

// change is one field of auditEntry.Changes: its value before and after.
func change(from, to any) map[string]any { return map[string]any{"from": from, "to": to} }

// recordAudit inserts one history row. The actor is the authenticated user of the request
// (from the context); it is left NULL when there is none.
func recordAudit(ctx context.Context, db *gorm.DB, entry auditEntry) error {
	changes, err := json.Marshal(entry.Changes)
	if err != nil || entry.Changes == nil {
		changes = []byte("{}")
	}
	var actor *uuid.UUID
	if id := support.IdentityFromContext(ctx).SubjectID; id != uuid.Nil {
		actor = &id
	}
	return db.Exec("INSERT INTO audit_events (entity_type, entity_id, incident_id, agency_id, actor_user_id, action, changes) VALUES (?, ?, ?, ?, ?, ?, ?)",
		entry.EntityType, entry.EntityID, entry.IncidentID, entry.AgencyID, actor, entry.Action, string(changes)).Error
}

// ListIncidentAuditEvents returns the history of one incident and of its assignments, oldest first.
func (s *Repo) ListIncidentAuditEvents(ctx context.Context, incidentID uuid.UUID) ([]*AuditEvent, error) {
	return s.listAuditEvents(ctx, "e.incident_id = ?", incidentID)
}

// ListAgencyAuditEvents returns the history of an agency's profile, resources and operators, oldest first.
func (s *Repo) ListAgencyAuditEvents(ctx context.Context, agencyID uuid.UUID) ([]*AuditEvent, error) {
	return s.listAuditEvents(ctx, "e.agency_id = ?", agencyID)
}

func (s *Repo) listAuditEvents(ctx context.Context, where string, id uuid.UUID) ([]*AuditEvent, error) {
	ctx, span := s.tracer.Start(ctx, "repository.list_audit_events")
	defer span.End()
	events := []*AuditEvent{}
	err := s.orm.WithContext(ctx).Table("audit_events AS e").
		Select("e.id, e.entity_type, e.entity_id, e.actor_user_id, u.name AS actor_name, e.action, e.changes, e.occurred_at_utc").
		Joins("LEFT JOIN users AS u ON u.id = e.actor_user_id").
		Where(where, id).Order("e.occurred_at_utc ASC, e.id ASC").Find(&events).Error
	return events, err
}
