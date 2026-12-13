// This file implements resource persistence with PostgreSQL and GORM. It owns query execution
// and mapping, while resource availability rules remain in the domain and application layers.
package postgres

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/application"
	domain "github.com/nawfal-btw/CE1-Group-3/apps/internal/domain"
	"github.com/nawfal-btw/CE1-Group-3/apps/internal/support"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ResourceRepository struct {
	orm    *gorm.DB
	logger *slog.Logger
	tracer trace.Tracer
}

type resourceRow struct {
	ID              uuid.UUID       `gorm:"column:id"`
	AgencyID        uuid.UUID       `gorm:"column:agency_id"`
	DisplayName     string          `gorm:"column:display_name"`
	CanonicalType   string          `gorm:"column:canonical_type"`
	IsAvailable     bool            `gorm:"column:is_available"`
	IsOperational   bool            `gorm:"column:is_operational"`
	MannedByUserID  *uuid.UUID      `gorm:"column:manned_by_user_id"`
	TailscaleNodeID *string         `gorm:"column:tailscale_node_id"`
	Attributes      json.RawMessage `gorm:"column:attributes"`
	CreatedAtUTC    time.Time       `gorm:"column:created_at_utc;default:CURRENT_TIMESTAMP"`
	UpdatedAtUTC    time.Time       `gorm:"column:updated_at_utc;default:CURRENT_TIMESTAMP"`
	ArchivedAtUTC   *time.Time      `gorm:"column:archived_at_utc"`
}

func NewResourceRepository(orm *gorm.DB, logger *slog.Logger, tracer trace.Tracer) *ResourceRepository {
	return &ResourceRepository{
		orm:    orm,
		logger: logger.With("layer", "repository"),
		tracer: tracer,
	}
}

func (r *ResourceRepository) GetResource(ctx context.Context, id domain.ResourceID, scope domain.ResourceVisibilityScope) (_ *domain.Resource, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.GetResource")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	query, visible := r.resourceVisibilityQuery(ctx, scope)
	if !visible {
		return nil, domain.ErrResourceNotFound
	}
	var row resourceRow
	err = query.Select("r.*").Where("r.id = ?", uuid.UUID(id)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, domain.ErrResourceNotFound
	}
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *ResourceRepository) ListResources(ctx context.Context, filter domain.ListResourcesDom) (resources []*domain.Resource, nextCursor *domain.ResourceCursor, err error) {
	ctx, span := r.tracer.Start(ctx, "repository.ListResources")
	defer func(start time.Time) { support.EndSpan(span, err) }(time.Now())
	query, visible := r.resourceVisibilityQuery(ctx, filter.Scope)
	if !visible {
		return []*domain.Resource{}, nil, nil
	}
	if filter.AgencyID != nil {
		query = query.Where("r.agency_id = ?", *filter.AgencyID)
	}
	if len(filter.Types) > 0 {
		query = query.Where("r.canonical_type IN ?", filter.Types)
	}
	if filter.Available != nil {
		query = query.Where("r.is_available = ?", *filter.Available)
	}
	if filter.IncidentID != nil {
		assignmentResources := r.orm.WithContext(ctx).Table("assignments").
			Select("resource_id").
			Where("incident_id = ?", *filter.IncidentID)
		query = query.Where("r.id IN (?)", assignmentResources)
	}
	if filter.Cursor != nil {
		query = query.Where("(r.created_at_utc, r.id) < (?, ?)", filter.Cursor.CreatedAtUTC, uuid.UUID(filter.Cursor.ID))
	}
	var rows []resourceRow
	if err = query.Order("r.created_at_utc DESC, r.id DESC").Limit(filter.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) > filter.Limit {
		rows = rows[:filter.Limit]
		last := rows[len(rows)-1]
		nextCursor = &domain.ResourceCursor{CreatedAtUTC: last.CreatedAtUTC.UTC(), ID: domain.ResourceID(last.ID)}
	}
	resources = make([]*domain.Resource, len(rows))
	for i, row := range rows {
		resources[i] = rowToResource(row)
	}
	return resources, nextCursor, nil
}

func (r *ResourceRepository) SetResourceManning(ctx context.Context, id domain.ResourceID, userID uuid.UUID) (*domain.Resource, error) {
	if ctx.Value(consoleAuthorizedKey{}) != true {
		return nil, support.ErrUnauthorized
	}
	var row resourceRow
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&row, "id = ?", uuid.UUID(id)).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrResourceNotFound
			}
			return err
		}
		if row.MannedByUserID != nil && *row.MannedByUserID != userID {
			if err := tx.Table("auth.sessions").Where("claimed_resource_id = ?", uuid.UUID(id)).Update("claimed_resource_id", nil).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(map[string]any{"manned_by_user_id": userID, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
			return err
		}
		row.MannedByUserID = &userID
		result := tx.Table("auth.sessions").Where("token_hash = ? AND user_id = ?", support.DeviceEvidenceFromContext(ctx).SessionHash, userID).Update("claimed_resource_id", uuid.UUID(id))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return application.ErrUnauthenticated
		}
		return nil
	})
	if err != nil {
		if terminalAssociationConflict(err) {
			return nil, support.ErrConsoleConflict
		}
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *ResourceRepository) ClearResourceManning(ctx context.Context, id domain.ResourceID, userID uuid.UUID) (*domain.Resource, error) {
	if ctx.Value(consoleAuthorizedKey{}) != true {
		return nil, support.ErrUnauthorized
	}
	var row resourceRow
	err := dbFromContext(ctx, r.orm).WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND manned_by_user_id = ?", uuid.UUID(id), userID).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrResourceNotFound
			}
			return err
		}
		if _, err := domain.ClearResourceManning(rowToResource(row), userID); err != nil {
			return err
		}
		if err := tx.Model(&resourceRow{}).Where("id = ?", uuid.UUID(id)).Updates(map[string]any{"manned_by_user_id": nil, "updated_at_utc": time.Now().UTC()}).Error; err != nil {
			return err
		}
		row.MannedByUserID = nil
		if err := tx.Table("auth.sessions").Where("claimed_resource_id = ?", uuid.UUID(id)).Update("claimed_resource_id", nil).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rowToResource(row), nil
}

func (r *ResourceRepository) resourceVisibilityQuery(ctx context.Context, scope domain.ResourceVisibilityScope) (*gorm.DB, bool) {
	query := dbFromContext(ctx, r.orm).WithContext(ctx).Table("resources AS r").Where("r.archived_at_utc IS NULL")
	if scope.AgencyID == uuid.Nil {
		return query, false
	}
	if !scope.IncludeCoalitions {
		return query.Where("r.agency_id = ?", scope.AgencyID), true
	}
	query = query.Joins("JOIN agencies AS resource_agency ON resource_agency.id = r.agency_id").
		Joins("JOIN agencies AS caller_agency ON caller_agency.id = ?", scope.AgencyID)
	return query.Where("r.agency_id = ? OR caller_agency.coalition_ids && resource_agency.coalition_ids", scope.AgencyID), true
}

func rowToResource(row resourceRow) *domain.Resource {
	return &domain.Resource{ID: domain.ResourceID(row.ID), AgencyID: row.AgencyID, DisplayName: row.DisplayName, CanonicalType: row.CanonicalType, IsAvailable: row.IsAvailable, IsOperational: row.IsOperational, MannedByUserID: row.MannedByUserID, TailscaleNodeID: row.TailscaleNodeID, Attributes: row.Attributes, CreatedAtUTC: row.CreatedAtUTC, UpdatedAtUTC: row.UpdatedAtUTC, ArchivedAtUTC: row.ArchivedAtUTC}
}

func (r *ResourceRepository) TerminalResource(ctx context.Context, identity support.Identity) (*domain.Resource, bool, error) {
	evidence := support.DeviceEvidenceFromContext(ctx)
	if evidence.NodeID == "" || len(evidence.SessionHash) != 32 {
		return nil, false, support.ErrUnauthorized
	}
	var row resourceRow
	db := dbFromContext(ctx, r.orm).WithContext(ctx)
	if err := db.Where("tailscale_node_id = ? AND agency_id = ? AND archived_at_utc IS NULL AND is_operational", evidence.NodeID, identity.AgencyID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, domain.ErrResourceNotFound
		}
		return nil, false, err
	}
	var claimed bool
	err := db.Raw(`SELECT EXISTS(SELECT 1 FROM auth.sessions WHERE token_hash=? AND user_id=? AND claimed_resource_id=? AND expires_at_utc>clock_timestamp() AND last_activity_at_utc>clock_timestamp()-interval '30 minutes')`, evidence.SessionHash, identity.SubjectID, row.ID).Scan(&claimed).Error
	claimed = claimed && row.MannedByUserID != nil && *row.MannedByUserID == identity.SubjectID
	return rowToResource(row), claimed, err
}

type consoleAuthorizedKey struct{}

// Lock relationships once, in the existing business transaction. No provider work
// occurs here. The application evaluates the locked facts, not middleware snapshots.
func lockConsoleOperation(ctx context.Context, tx *gorm.DB, operation support.ConsoleOperation) error {
	evidence := support.DeviceEvidenceFromContext(ctx)
	if len(evidence.SessionHash) != 32 || !operation.Identity.Browser {
		return application.ErrUnauthenticated
	}
	var discovered assignmentRow
	if operation.AssignmentID != uuid.Nil {
		if err := tx.First(&discovered, "id = ?", operation.AssignmentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrAssignmentNotFound
			}
			return err
		}
		operation.ResourceID, operation.IncidentID = discovered.ResourceID, discovered.IncidentID
	}
	var resource resourceRow
	if err := tx.First(&resource, "id = ?", operation.ResourceID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.ErrResourceNotFound
		}
		return err
	}
	previous := resource.MannedByUserID
	ids := []uuid.UUID{operation.Identity.SubjectID}
	if previous != nil {
		ids = append(ids, *previous)
	}
	if operation.CrewUserID != uuid.Nil {
		ids = append(ids, operation.CrewUserID)
	}
	var users []struct {
		ID, AgencyID        uuid.UUID
		Role                string
		ArchivedAtUTC       *time.Time
		BrowserLoginBlocked bool
	}
	if err := tx.Table("users").Where("id IN ?", ids).Order("id").Clauses(clause.Locking{Strength: "SHARE"}).Find(&users).Error; err != nil {
		return err
	}
	var current support.Identity
	previousEligible := false
	for _, u := range users {
		eligible := u.ArchivedAtUTC == nil && !u.BrowserLoginBlocked
		if u.ID == operation.Identity.SubjectID && eligible {
			current = support.Identity{SubjectID: u.ID, AgencyID: u.AgencyID, Role: support.Role(u.Role), Browser: true}
		}
		if previous != nil && u.ID == *previous {
			previousEligible = eligible && u.Role == string(support.RoleResponder) && u.AgencyID == resource.AgencyID
		}
	}
	if operation.IncidentID != uuid.Nil {
		var incident incidentRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&incident, "id = ?", operation.IncidentID).Error; err != nil {
			return err
		}
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&resource, "id = ?", operation.ResourceID).Error; err != nil {
		return err
	}
	if (previous == nil) != (resource.MannedByUserID == nil) || previous != nil && *previous != *resource.MannedByUserID {
		return support.ErrConsoleConflict
	}
	var sessions []struct {
		TokenHash                                          []byte
		UserID                                             uuid.UUID
		ClaimedResourceID                                  *uuid.UUID
		ExpiresAtUTC, TokenExpiresAtUTC, LastActivityAtUTC time.Time
	}
	if err := tx.Table("auth.sessions").Where("claimed_resource_id = ? OR token_hash = ?", resource.ID, evidence.SessionHash).Order("token_hash").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&sessions).Error; err != nil {
		return err
	}
	var assignments []assignmentRow
	if err := tx.Where("resource_id = ? AND (status IN ? OR id = ?)", resource.ID, []string{"requested", "accepted"}, operation.AssignmentID).Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&assignments).Error; err != nil {
		return err
	}
	var now time.Time
	if err := tx.Raw("SELECT clock_timestamp()").Scan(&now).Error; err != nil {
		return err
	}
	state := application.ConsoleState{Resource: rowToResource(resource), Identity: current}
	for _, session := range sessions {
		live := session.ExpiresAtUTC.After(now) && session.LastActivityAtUTC.Add(application.InactivityLimit).After(now)
		if bytes.Equal(session.TokenHash, evidence.SessionHash) {
			state.SessionValid = current.SubjectID != uuid.Nil && session.UserID == current.SubjectID && session.ExpiresAtUTC.After(now) && session.TokenExpiresAtUTC.After(now)
			state.SessionLocked = !session.LastActivityAtUTC.Add(application.InactivityLimit).After(now)
			state.ClaimedResourceID = session.ClaimedResourceID
		}
		if previous != nil && session.UserID == *previous && session.ClaimedResourceID != nil && *session.ClaimedResourceID == resource.ID && previousEligible && live {
			state.PreviousControllerLive = true
		}
	}
	found := operation.AssignmentID == uuid.Nil
	for _, assignment := range assignments {
		if assignment.Status == "requested" {
			state.Requested = true
		}
		if assignment.Status == "accepted" {
			state.AcceptedBy = assignment.AcceptedByUserID
		}
		if assignment.ID == operation.AssignmentID {
			found = true
			if assignment.ResourceID != discovered.ResourceID || assignment.IncidentID != discovered.IncidentID {
				return support.ErrConsoleConflict
			}
		}
	}
	if !found {
		return domain.ErrAssignmentNotFound
	}
	return application.ValidateConsole(operation, evidence, state)
}

func (resourceRow) TableName() string {
	return "resources"
}
